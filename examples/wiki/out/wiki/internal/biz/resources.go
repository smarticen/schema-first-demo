package biz

import (
	"context"
	"net/url"
)

func (work *Workspace) LocalEnabled() bool { return DevMailbox() }
func (work *Workspace) LocalData() any     { return LocalLetters() }
func (work *Workspace) Download(ctx context.Context, values url.Values) ([]byte, string, string, error) {
	if !ValidLink(values) {
		return nil, "", "", Denied()
	}
	snap, err := work.Read(ctx, values.Get("space"), values.Get("id"), values.Get("version"))
	if err != nil {
		return nil, "", "", err
	}
	if values.Get("kind") == "asset" {
		body, err := snap.Image()
		return body, "", snap.MediaType(), err
	}
	return []byte(snap.Content), "source.md", "text/markdown; charset=utf-8", nil
}
