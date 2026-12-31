package biz

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"example.com/wiki/internal/domain"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	ops "example.com/wiki/internal/operations"
	"github.com/samber/lo"
)

type mediaObject struct {
	ID, Anchor, MIME, Digest string
	Line                     int    `json:",omitempty"`
	Caption                  string `json:",omitempty"`
}
type fileMetadata struct {
	name, mime, digest string
	size               int64
	snapshot           bool
}

func mediaSource(id string) string { source, _, _ := strings.Cut(id, "~"); return source }
func mediaEvidence(ref string) string {
	id, rest, _ := strings.Cut(ref, "@")
	return mediaSource(id) + "@" + rest
}
func (s *Snapshot) unpack() error {
	if raw := s.Attributes["@media"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s.Media); err != nil {
			return err
		}
	}
	if raw := s.Attributes["@locations"]; raw != "" {
		return json.Unmarshal([]byte(raw), &s.Locations)
	}
	return nil
}
func (s Snapshot) location(anchor string) string {
	i, err := strconv.Atoi(strings.TrimPrefix(anchor, "p"))
	if err != nil || i <= 0 || i > len(s.Locations) {
		return ""
	}
	return s.Locations[i-1]
}
func (s Snapshot) mediaRefs(anchor string) []string {
	var refs []string
	if s.Asset != "" && mediaAnchor(s) == anchor {
		refs = append(refs, s.ID+"@"+s.Cursor+"#"+anchor)
	}
	for _, img := range s.Media {
		if img.Anchor == anchor {
			refs = append(refs, img.ID+"@"+s.Cursor+"#"+anchor)
		}
	}
	return refs
}

func (work *Workspace) asset(ctx context.Context, space, id, cursor string) (Snapshot, error) {
	s, err := work.Read(ctx, space, mediaSource(id), cursor)
	if err != nil {
		return Snapshot{}, err
	}
	return s.imageAt(ctx, work.store, id)
}
func (s Snapshot) imageAt(ctx context.Context, db domain.Statements, id string) (Snapshot, error) {
	if s.Asset != "" && s.ID == id {
		return s, nil
	}
	item, ok := lo.Find(s.Media, func(img mediaObject) bool { return img.ID == id })
	if !ok {
		return Snapshot{}, domain.ErrSourceNotFound
	}
	raw, err := readObject(ctx, db, s.Space, item.Digest)
	if err != nil {
		return Snapshot{}, err
	}
	s.ID, s.Asset = id, dataURL(item.MIME, raw)
	s.Attributes = maps.Clone(s.Attributes)
	s.Attributes["asset_anchor"] = item.Anchor
	return s, nil
}
func dataURL(mime string, b []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}

func readObject(ctx context.Context, db domain.Statements, space, key string) ([]byte, error) {
	raw, err := ops.SpaceID(space).ObjectBytes(ctx, db.Q(ctx), key)
	if err == nil && digest(string(raw)) != key {
		err = invalid("原件完整性校验失败")
	}
	return discardOnError(raw, err)
}

func (work *Workspace) file(ctx context.Context, s Snapshot) (fileMetadata, error) {
	row, err := ops.SpaceID(s.Space).SourceID(s.ID).FileDetails(ctx, work.store.Q(ctx), s.Cursor)
	if !errors.Is(err, sql.ErrNoRows) {
		return discardOnError(fileMetadata{name: row.Filename, mime: row.MimeType, digest: row.Digest, size: row.Length.Int64}, err)
	}
	if s.requiresOriginal() {
		return fileMetadata{}, domain.ErrSourceNotFound
	}
	return fileMetadata{name: s.Name + ".md", mime: "text/markdown", digest: digest(s.Content), size: int64(len(s.Content)), snapshot: true}, nil
}

// Connector mirrors retain the provider's type, including on historical
// revisions. Their parsed text cannot replace a missing original object.
func (s Snapshot) requiresOriginal() bool {
	return s.SourceType == "file" || lo.HasKey(s.Attributes, "@file_hash") ||
		lo.HasKey(s.Attributes, "@parent") || lo.HasKey(s.Attributes, "@external")
}

func (work *Workspace) original(ctx context.Context, s Snapshot) ([]byte, string, string, error) {
	f, err := work.file(ctx, s)
	if err != nil {
		return nil, "", "", err
	}
	if f.snapshot {
		return []byte(s.Content), f.name, "text/markdown; charset=utf-8", nil
	}
	b, err := readObject(ctx, work.store, s.Space, f.digest)
	if err != nil {
		return nil, "", "", err
	}
	if f.mime == "text/markdown" && digest(s.Content) == f.digest {
		return b, f.name, "text/markdown; charset=utf-8", nil
	}
	return b, f.name, f.mime, nil
}
func fileLocations(s Snapshot, mime string) []*retrieval.FileLocation {
	if strings.TrimSpace(s.Content) == "" {
		return nil
	}
	return lo.Map(paragraphs(s.Content), func(part string, i int) *retrieval.FileLocation {
		key := "p" + strconv.Itoa(i+1)
		return &retrieval.FileLocation{Anchor: key, Locator: s.location(key), Preview: firstLine(part), MediaIds: s.mediaRefs(key), PreviewUrl: s.previewURL(mime, key)}
	})
}

func (s Snapshot) supportsMedia(ref string) bool {
	_, _, anchor := splitRef(ref)
	return slices.Contains(s.mediaRefs(anchor), ref)
}
