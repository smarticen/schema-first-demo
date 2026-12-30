package biz

import (
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"

	"example.com/wiki/app/internal/ingest"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type original struct {
	Filename, MIME, SHA string
	Objects             map[string][]byte
	Snapshot
}

func parseImage(p ingest.Picture) ([]byte, error) {
	if len(p.Bytes) > 0 {
		return p.Bytes, nil
	}
	if !strings.HasPrefix(p.URL, "data:image/") {
		return nil, invalid("外链图片须由授权连接器获取，请改用内嵌图片")
	}
	_, data, ok := strings.Cut(p.URL, ";base64,")
	if !ok {
		return nil, invalid("内嵌图片格式无效")
	}
	return base64.StdEncoding.DecodeString(data)
}

func prepareOriginal(s Snapshot, filename string, raw []byte, d *ingest.Document) (original, error) {
	f := original{Filename: filename, MIME: d.MIME, SHA: digest(string(raw)), Snapshot: s}
	f.Objects = map[string][]byte{f.SHA: raw}
	var text []string
	for _, part := range d.Parts {
		text = append(text, part.Text)
		f.Locations = append(f.Locations, part.Locator)
	}
	f.Content = strings.Join(text, "\n\n")
	if len(paragraphs(f.Content)) != len(d.Parts) {
		return f, invalid("段落与原文位置不一致")
	}
	if f.Attributes == nil {
		f.Attributes = map[string]string{}
	}
	f.Attributes["@locations"] = string(definitionJSON(f.Locations))
	for _, image := range d.Images {
		data, err := parseImage(image)
		if err != nil {
			return f, err
		}
		if err = f.addImage(image, data); err != nil {
			return f, err
		}
	}
	if len(f.Media) > 0 {
		f.Attributes["@media"] = string(definitionJSON(f.Media))
	}
	return f, nil
}

func (f *original) addImage(picture ingest.Picture, data []byte) error {
	typ := http.DetectContentType(data)
	sample := Snapshot{Asset: dataURL(typ, data)}
	if _, err := sample.frames(); err != nil {
		return err
	}
	id := f.ID
	if n := len(f.Media); n > 0 {
		id += "~" + strconv.Itoa(n+1)
	}
	img := mediaObject{ID: id, Anchor: fmt.Sprintf("p%d", picture.At), MIME: typ, Digest: digest(string(data)), Line: picture.Line, Caption: firstLine(picture.Caption)}
	f.Objects[img.Digest] = data
	f.Media = append(f.Media, img)
	return nil
}

func (work *Workspace) saveOriginal(ctx context.Context, f original, config map[string]string, previous string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	signature := digest(string(definitionJSON([]any{f.Name, f.Origin, f.Filename, f.SHA, ingest.Revision, f.Attributes})))
	if previous != "" {
		// A branch awaiting reconfirmation cannot serve the original.
		// Compare only its stored signature after checking the current head.
		prior, err := ops.SpaceID(f.Space).ID(f.ID).PreviousFileHash(ctx, work.store.Q(ctx), previous)
		if err != nil {
			return "", err
		}
		if prior == signature {
			return previous, nil
		}
	}
	f.Attributes["@file_hash"] = signature
	f.Cursor = digest(previous + "/" + signature)
	if config == nil {
		config = map[string]string{}
	}
	var err error
	raw := string(definitionJSON(config))
	if previous == "" {
		err = f.createSource(ctx, work.store.Q(ctx), raw, now)
	} else {
		err = f.updateSource(ctx, work.store.Q(ctx), raw, now)
	}
	if err != nil {
		return "", err
	}
	for key, b := range f.Objects {
		if err = ops.SpaceID(f.Space).Digest(key).StoreObject(ctx, work.store.Q(ctx), b); err != nil {
			return "", err
		}
	}
	if err = work.store.Save(ctx, f.Snapshot); err != nil {
		return "", err
	}
	if err = work.store.Q(ctx).StoreFile(ctx, queries.StoreFileParams{
		SourceID: f.ID,
		Cursor:   f.Cursor,
		SpaceID:  f.Space,
		Filename: f.Filename,
		MimeType: f.MIME,
		Digest:   f.SHA,
		Parser:   ingest.Revision,
	}); err != nil {
		return "", err
	}
	return f.Cursor, work.markOutdated(ctx, f.Space, f.Snapshot)
}
func (work *Workspace) UploadDocument(ctx context.Context, req *wiki.UploadDocumentRequest) (*wiki.UploadDocumentResponse, error) {
	if err := work.check(ctx, req.SpaceId); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Filename)
	if name == "" || strings.ContainsAny(name, "/\\\x00\r\n") {
		return nil, invalid("文件名无效")
	}
	d, err := ingest.Parse(ctx, name, req.Content)
	if err != nil {
		return nil, invalid(err.Error())
	}
	id := req.ReplaceId
	if id == "" {
		id = uuid.NewString()
	}
	snap := nativeSnapshot(req.SpaceId, id, name, "", nil)
	snap.SourceType = "file"
	f, err := prepareOriginal(snap, name, req.Content, d)
	if err != nil {
		return nil, err
	}
	out := &wiki.UploadDocumentResponse{Id: id, Parts: int32(min(len(d.Parts), 10000))}
	err = work.store.InTx(ctx, func(ctx context.Context) error {
		config, err := work.checkFileWrite(ctx, req, f)
		if err != nil {
			return err
		}
		maps.Copy(f.Attributes, config)
		out.Version, err = work.saveOriginal(ctx, f, config, req.BaseVersion)
		if err != nil {
			return err
		}
		return work.store.Log(ctx, req.SpaceId, User(ctx).Email, "file.save", id+"@"+out.Version)
	})
	return out, err
}
func (work *Workspace) checkFileWrite(ctx context.Context, req *wiki.UploadDocumentRequest, f original) (map[string]string, error) {
	// Parsing can outlast a session or membership. Check again inside the
	// write transaction.
	if err := work.checkRequestPermission(ctx, req.SpaceId, "wiki:write"); err != nil {
		return nil, err
	}
	item := LibraryItem{ID: f.ID, Title: f.Name, Parent: req.Parent}
	if req.ReplaceId == "" {
		if req.BaseVersion != "" {
			return nil, invalid("新文件没有基准修订")
		}
		item.Kind = "file"
		return map[string]string{}, work.store.SaveItem(ctx, f.Space, item, false, nil)
	}
	src, err := work.sources.GetSource(ctx, uuidFrom(f.ID))
	if err != nil || src.SpaceId != f.Space || src.SourceType != "file" {
		return nil, gen.ErrSourceNotFound
	}
	if src.SyncCursor != req.BaseVersion {
		return nil, errors.Conflict("FILE", "文件有新修订，请重新核对")
	}
	return src.Config, work.store.SaveItem(ctx, f.Space, item, false, nil)
}
