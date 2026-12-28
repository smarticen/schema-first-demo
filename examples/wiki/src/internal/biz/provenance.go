package biz

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	gen "example.com/wiki/internal/biz"
)

var paragraphBreak = regexp.MustCompile("\n[ \t]*\n(?:[ \t]*\n)*")

func paragraphs(body string) []string {
	return paragraphBreak.Split(strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")), -1)
}
func Cite(body string, snapshots ...Snapshot) ([]string, error) {
	if strings.TrimSpace(body) == "" {
		return nil, invalid("请先选择原稿并填写正文")
	}
	index := map[string]string{}
	for _, snap := range snapshots {
		for position, text := range paragraphs(snap.Content) {
			index[strings.TrimSpace(text)] = snap.ID + "@" + snap.Cursor + "#p" + strconv.Itoa(position+1)
		}
	}
	var refs []string
	for position, text := range paragraphs(body) {
		ref := index[strings.TrimSpace(text)]
		if ref == "" {
			return nil, invalid("第 " + strconv.Itoa(position+1) + " 段缺少匹配的原文，请先更新原稿")
		}
		refs = append(refs, ref)
	}
	return refs, nil
}
func (work *Workspace) CitePage(ctx context.Context, page *gen.WikiPage) error {
	if page == nil {
		return gen.ErrWikiPageInvalidArgument
	}
	var snapshots []Snapshot
	seen := map[string]bool{}
	for _, ref := range page.SourceRefs {
		key, _, _ := strings.Cut(ref, "#")
		if seen[key] {
			continue
		}
		seen[key] = true
		id, version, _ := strings.Cut(key, "@")
		snap, err := work.Read(ctx, page.SpaceId, id, version)
		if err != nil {
			return err
		}
		snapshots = append(snapshots, snap)
	}
	refs, err := Cite(page.MarkdownBody, snapshots...)
	if err != nil {
		return err
	}
	page.SourceRefs = refs
	page.Summary = strings.SplitN(page.MarkdownBody, "\n", 2)[0]
	return nil
}
func (work *Workspace) CheckSourceRemoval(ctx context.Context, id string) error {
	source, err := work.sources.GetSource(ctx, uuidFrom(id))
	if err != nil {
		return err
	}
	pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", source.SpaceId), gen.ListLimit(100000))
	if err != nil {
		return err
	}
	for _, page := range pages {
		for _, ref := range page.SourceRefs {
			if strings.HasPrefix(ref, id+"@") {
				return invalid("原稿仍被引用：" + page.Title)
			}
		}
	}
	return nil
}
