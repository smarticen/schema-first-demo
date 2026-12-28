package biz

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

func (data *State) IssueAction(ctx context.Context, email, purpose, digest string) (bool, error) {
	result, err := data.Execute(ctx, gen.QueryStmtIssueAction, purpose, digest, email)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}
func (data *State) FinishAction(ctx context.Context, purpose, digest, hash string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		var email string
		err := data.One(ctx, gen.QueryStmtFinishAction, digest, purpose).Scan(&email)
		if errors.Is(err, sql.ErrNoRows) {
			return kerrors.BadRequest("EXPIRED", "链接已使用或过期，请重新申请")
		}
		if err != nil {
			return err
		}
		if err = data.Write(ctx, gen.QueryStmtFinishAction2, hash, email); err != nil {
			return err
		}
		if err = data.Write(ctx, gen.QueryStmtFinishAction3, email); err != nil {
			return err
		}
		return data.Write(ctx, gen.QueryStmtFinishAction4, email)
	})
}
func (data *State) welcome(ctx context.Context, email string) error {
	space := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := data.Write(ctx, gen.QueryStmtWelcome, space, "guide-"+space, "自然观察手册", now, now); err != nil {
		return err
	}
	if err := data.Write(ctx, gen.QueryStmtWelcome2, space, email); err != nil {
		return err
	}
	return data.starterPages(ctx, space, now)
}
func (data *State) starterPages(ctx context.Context, space, now string) error {
	for key, title := range map[string]string{"sky": "天空观察", "plants": "植物物候", "birds": "鸟类观察", "water": "溪流与湿地", "notes": "野外笔记"} {
		if err := data.Write(ctx, gen.QueryStmtStarterPages, uuid.NewString(), space, key, title, `[{"key":"owner","label":"观察者","value_type":"string"}]`, `[{"key":"intro","title":"现场观察","rule":"summary"},{"key":"steps","title":"记录与比较","rule":"procedure"}]`, now, now); err != nil {
			return err
		}
	}
	if err := data.Write(ctx, gen.QueryStmtStarterPages2, space, space); err != nil {
		return err
	}
	var entries []fieldEntry
	if err := json.Unmarshal(handbook, &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		if err := data.insertEntry(ctx, space, now, entry); err != nil {
			return err
		}
	}
	return nil
}

//go:embed handbook.json
var handbook []byte

type fieldEntry struct {
	Key, Title, Body, Raw string
	Initial               []byte
}

func (data *State) insertEntry(ctx context.Context, space, now string, entry fieldEntry) error {
	sourceID := uuid.NewString()
	item := LibraryItem{ID: sourceID, Title: entry.Title + " · 观察原稿", Kind: "doc", Author: "自然观察小组"}
	if err := data.SaveItem(ctx, space, item, false, entry.Initial); err != nil {
		return err
	}
	config, err := json.Marshal(map[string]string{"content": entry.Raw, "version": "1", "url": "/#space=" + space + "&doc=" + sourceID})
	if err != nil {
		return err
	}
	if err = data.Write(ctx, gen.QueryStmtInsertEntry, sourceID, space, item.Title, "reference", string(config), "initial", now, now); err != nil {
		return err
	}
	if err = data.Save(ctx, Snapshot{ID: sourceID, Cursor: "initial", Content: entry.Raw, Origin: "/#space=" + space + "&doc=" + sourceID, Product: "1"}); err != nil {
		return err
	}
	anchors, err := Cite(entry.Body, Snapshot{ID: sourceID, Cursor: "initial", Content: entry.Raw})
	if err != nil {
		return err
	}
	refs, err := json.Marshal(anchors)
	if err != nil {
		return err
	}
	return data.Write(ctx, gen.QueryStmtInsertEntry2, uuid.NewString(), space, entry.Key, entry.Title, strings.SplitN(entry.Body, "\n", 2)[0], entry.Body, string(refs), now, now)
}
