package biz

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/app/internal/document"
)

// A checkpoint speeds up draft replay. Draft persistence never changes
// the complete source, the raw index or the publication input generation.
func (data *State) loadReplica(ctx context.Context, id string) (*document.Replica, int64, error) {
	r := document.New()
	var batch Batch
	baseDocumentRow, err := data.Q(ctx).BaseDocument(ctx, id)
	if err == nil {
		batch.Cursor = baseDocumentRow.Seq
		if err = r.Apply(baseDocumentRow.Payload); err != nil {
			return nil, 0, invalid(err.Error())
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, 0, err
	}
	for {
		batch.Updates = nil
		if err = data.updates(ctx, id, &batch); err != nil {
			return nil, 0, err
		}
		for _, delta := range batch.Updates {
			if err = r.Apply(delta); err != nil {
				return nil, 0, invalid(err.Error())
			}
		}
		if len(batch.Updates) < 250 {
			return r, batch.Cursor, nil
		}
	}
}

func (data *State) writeMutation(ctx context.Context, change Mutation) error {
	saved, err := ops.ItemID(change.ID).SavedMutation(ctx, data.Q(ctx), change.Key)
	if err == nil {
		if !bytes.Equal(saved.Payload, change.Payload) {
			return kerrors.Conflict("MUTATION", "同一操作标识已经用于其他内容")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err = ops.ItemID(change.ID).Mutation(change.Key).AppendMutationIfAbsent(ctx, data.Q(ctx), change.Payload); err != nil {
		return err
	}
	if err = data.Q(ctx).TouchLibraryItem(ctx, change.ID); err != nil {
		return err
	}
	_, _, err = data.checkpoint(ctx, change.ID)
	return err
}

func (data *State) checkpoint(ctx context.Context, id string) ([]document.Line, int64, error) {
	r, seq, err := data.loadReplica(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	b, err := r.Checkpoint()
	if err != nil {
		return nil, 0, invalid(err.Error())
	}
	lines, err := r.Lines()
	if err != nil {
		return nil, 0, invalid(err.Error())
	}
	return lines, seq, data.Q(ctx).SaveDocument(ctx, queries.SaveDocumentParams{
		ItemID:  id,
		Seq:     seq,
		Payload: b,
	})
}

// Keep stable block references on unambiguous paragraphs. If several
// editor blocks form one Markdown paragraph, preserve each list item's ID.
func documentText(lines []document.Line, attrs map[string]string) string {
	text := make([]string, 0, len(lines))
	anchor, part := 0, 0
	for _, line := range lines {
		text = append(text, line.Text)
		if strings.TrimSpace(line.Text) == "" {
			part = 0
			continue
		}
		if part == 0 {
			anchor++
		}
		attrs[fmt.Sprintf("@entry.p%d.%d", anchor, part)] = line.ID
		// Embedded paragraph breaks advance the immutable anchor as well.
		anchor += len(paragraphs(line.Text)) - 1
		part += strings.Count(line.Text, "\n") + 1
	}
	return strings.Join(text, "\n")
}

func (data *State) documentConfig(ctx context.Context, id, space string) (string, map[string]string, error) {
	config := map[string]string{}
	var previous, encoded string
	activeDocumentRow, err := ops.SpaceID(space).ActiveDocument(ctx, data.Q(ctx), id)
	if err == nil {
		previous, encoded = activeDocumentRow.SyncCursor, activeDocumentRow.Config
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", config, nil
	}
	if err != nil {
		return "", nil, err
	}
	if err = json.Unmarshal([]byte(encoded), &config); err != nil {
		return "", nil, err
	}
	return previous, config, nil
}

func nativeSnapshot(space, id, title, content string, attrs map[string]string) Snapshot {
	return Snapshot{Space: space, ID: id, Name: title, SourceType: "library", Content: content, Origin: "/#space=" + space + "&doc=" + id, Attributes: attrs}
}
