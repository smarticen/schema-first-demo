package biz

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"time"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

func (data *State) IssueAction(ctx context.Context, email, purpose, digest string) (bool, error) {
	result, err := ops.Email(email).Digest(digest).IssueEmailAction(ctx, data.Q(ctx), purpose)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}
func (data *State) FinishAction(ctx context.Context, purpose, digest, hash string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		email, err := ops.Digest(digest).ConsumeEmailAction(ctx, data.Q(ctx), purpose)
		if errors.Is(err, sql.ErrNoRows) {
			return kerrors.BadRequest("EXPIRED", "链接已使用或过期，请重新申请")
		}
		if err != nil {
			return err
		}
		if err = ops.Email(email).ResetVerifier(ctx, data.Q(ctx), hash); err != nil {
			return err
		}
		return resetSessions(ctx, data.Q(ctx), email)
	})
}
func (data *State) welcome(ctx context.Context, email string) error {
	space := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	q := data.Q(ctx)
	if err := q.CreatePersonalSpace(ctx, queries.CreatePersonalSpaceParams{
		ID:        space,
		Slug:      "guide-" + space,
		Name:      "自然观察手册",
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		return err
	}
	personal := ops.SpaceID(space)
	if err := personal.AddSpaceOwner(ctx, q, email); err != nil {
		return err
	}
	if err := personal.PersonalSpace(ctx, q, email); err != nil {
		return err
	}
	if err := data.starterPages(ctx, space, now); err != nil {
		return err
	}
	return data.compileHandbook(ctx, space, now)
}
func (data *State) starterPages(ctx context.Context, space, now string) error {
	for key, title := range map[string]string{"sky": "天空观察", "plants": "植物物候", "birds": "鸟类观察", "water": "溪流与湿地", "notes": "野外笔记"} {
		if err := data.Q(ctx).InsertStarterSchema(ctx, queries.InsertStarterSchemaParams{
			ID:         uuid.NewString(),
			SpaceID:    space,
			SchemaKey:  key,
			Title:      title,
			Properties: `[{"key":"owner","label":"观察者","value_type":"text"}]`,
			Blocks:     `[{"key":"intro","title":"现场观察","rule":"summary","required":true},{"key":"steps","title":"记录与比较","rule":"procedure"},{"key":"see","title":"延伸阅读","rule":"items"}]`,
			CreatedAt:  now,
			UpdatedAt:  now,
		}); err != nil {
			return err
		}
	}
	if err := ops.SpaceID(space).LinkStarterSchemas(ctx, data.Q(ctx), space); err != nil {
		return err
	}
	return data.Q(ctx).PublishDefinitions(ctx, space)
}

//go:embed handbook.json
var handbook []byte

type fieldEntry struct {
	Key, Title string
	Initial    []byte
}

// Bootstrapping uses the normal compiler. Only the original Yjs documents,
// the template and their stable public addresses are provided.
func (data *State) compileHandbook(ctx context.Context, space, now string) error {
	defs, err := publishedDefinitions(ctx, data, space)
	if err != nil {
		return err
	}
	p := planFor(space, &evolution{queued: defs, published: defs})
	var entries []fieldEntry
	if err = json.Unmarshal(handbook, &entries); err != nil {
		return err
	}
	for _, e := range entries {
		key, _, _ := strings.Cut(e.Key, "/")
		t := defs[defs.typeID(key)]
		snap, err := data.seedDocument(ctx, space, now, e, t)
		if err != nil {
			return err
		}
		id, _, _ := p.identify(t, snap)
		p.byIdentity[id] = e.Key
		p.frozen[snap.ID] = snap
		if err = p.group(t, inputDocument{snap: snap}); err != nil {
			return err
		}
	}
	p.build()
	if p.first != nil {
		return p.first
	}
	if err = p.persistTopics(ctx, data); err != nil {
		return err
	}
	for _, c := range p.current {
		if err = data.seedProjection(ctx, c, now); err != nil {
			return err
		}
	}
	return p.schema.persistNames(ctx, data, space)
}

func (data *State) seedDocument(ctx context.Context, space, now string, e fieldEntry, t *blueprint) (Snapshot, error) {
	id := uuid.NewString()
	item := LibraryItem{ID: id, Title: e.Title + " · 观察原稿", Kind: "doc", Author: "自然观察小组", creator: "system/starter"}
	if err := data.SaveItem(ctx, space, item, false, nil); err != nil {
		return Snapshot{}, err
	}
	if err := ops.ItemID(id).Mutation("initial").InsertInitialMutation(ctx, data.Q(ctx), e.Initial); err != nil {
		return Snapshot{}, err
	}
	lines, _, err := data.checkpoint(ctx, id)
	if err != nil {
		return Snapshot{}, err
	}
	if err = ops.SpaceID(space).ID(id).CompleteBody(ctx, data.Q(ctx), bodyDigest(item.Title, lines)); err != nil {
		return Snapshot{}, err
	}
	attrs := map[string]string{"schema_id": t.Id, "topic": e.Title}
	config := string(definitionJSON(attrs))
	snap := nativeSnapshot(space, id, item.Title, documentText(lines, attrs), attrs)
	snap.Cursor = "initial"
	if err = snap.createSource(ctx, data.Q(ctx), config, now); err != nil {
		return Snapshot{}, err
	}
	return snap, data.Save(ctx, snap)
}
func (data *State) seedProjection(ctx context.Context, c *candidate, now string) error {
	page := c.page
	id := uuid.NewString()
	if err := data.Q(ctx).InsertLibraryPage(ctx, queries.InsertLibraryPageParams{
		ID:           id,
		SpaceID:      page.SpaceId,
		PageKey:      page.PageKey,
		Title:        page.Title,
		Summary:      page.Summary,
		MarkdownBody: page.MarkdownBody,
		SourceRefs:   string(definitionJSON(page.SourceRefs)),
		CreatedAt:    now,
		UpdatedAt:    now,
	}); err != nil {
		return err
	}
	if err := data.Q(ctx).InitializePage(ctx, queries.InitializePageParams{
		SchemaID:    page.SchemaId,
		IdentityKey: page.IdentityKey,
		Entries:     string(page.Entries),
		TopicID:     page.TopicId,
		ID:          id,
	}); err != nil {
		return err
	}
	if err := indexPage(ctx, data, page, c.entries, c.schema); err != nil {
		return err
	}
	return data.Publish(ctx, c.documents[0].snap.ID, Publication{ID: id, Schema: c.schema.Id, SchemaVersion: c.schema.Version, Version: 1, Cursor: "initial"})
}
