package connector

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"example.com/wiki/app/internal/ingest"
)

type larkFile struct {
	Token, Name string
	Caption     json.RawMessage
}

func (f *larkFile) caption() string {
	if f == nil {
		return ""
	}
	var value string
	if json.Unmarshal(f.Caption, &value) == nil {
		return strings.TrimSpace(value)
	}
	var v struct{ Content string }
	if json.Unmarshal(f.Caption, &v) == nil {
		return strings.TrimSpace(v.Content)
	}
	return ""
}

type larkBlock struct {
	ID                 string `json:"block_id"`
	Image, Board, File *larkFile
}

var larkText = []struct{ name, lead string }{
	{"page", "# "}, {"text", ""}, {"bullet", "- "}, {"ordered", "1. "}, {"code", ""}, {"todo", "- "}, {"quote", "> "}, {"callout", ""},
	{"heading1", "# "}, {"heading2", "## "}, {"heading3", "### "}, {"heading4", "#### "}, {"heading5", "##### "},
	{"heading6", "###### "}, {"heading7", "###### "}, {"heading8", "###### "}, {"heading9", "###### "},
}

type larkTextValue struct {
	Elements []struct {
		Run      struct{ Content string } `json:"text_run"`
		Equation struct{ Content string }
		Mention  struct{ Title string } `json:"mention_doc"`
	}
}

func blockText(raw []byte) string {
	// Non-text fields include scalars. Decode only the selected text object.
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return ""
	}
	for _, k := range larkText {
		if name, ok := values[k.name]; ok {
			var v larkTextValue
			if json.Unmarshal(name, &v) != nil {
				return ""
			}
			var b strings.Builder
			for _, s := range v.Elements {
				b.WriteString(s.Run.Content + s.Equation.Content + s.Mention.Title)
			}
			if strings.TrimSpace(b.String()) != "" {
				return k.lead + b.String()
			}
		}
	}
	return ""
}
func (c *lark) blocks(item *Item, blocks []json.RawMessage) ([]larkFile, error) {
	var files []larkFile
	var parts []ingest.Part
	var images []ingest.Picture
	for _, raw := range blocks {
		var b larkBlock
		if json.Unmarshal(raw, &b) != nil || !objectKey.MatchString(b.ID) {
			return nil, ErrIncomplete
		}
		if b.File != nil {
			files = append(files, *b.File)
		}
		text := blockText(raw)
		if remote := c.picture(b); remote != "" {
			caption := b.Image.caption()
			if text == "" {
				text = caption
			}
			if text == "" {
				text = "插图"
			}
			images = append(images, ingest.Picture{At: len(parts) + 1, URL: remote, Caption: caption})
		}
		if text != "" {
			parts = append(parts, ingest.Part{Text: text, Locator: "block=" + b.ID})
		}
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	item.Filename = item.Key + ".json"
	item.Body = raw
	item.Parsed, err = ingest.Structured(raw, parts, images)
	return files, parseError(err)
}

func (c *lark) picture(b larkBlock) string {
	if b.Image != nil && objectKey.MatchString(b.Image.Token) {
		return c.link("open-apis/drive/v1/medias/" + b.Image.Token + "/download")
	}
	if b.Board != nil && objectKey.MatchString(b.Board.Token) {
		return c.link("open-apis/board/v1/whiteboards/" + b.Board.Token + "/download_as_image")
	}
	return ""
}
func (t traversal) stageFiles(files []larkFile, prefix, parent string) error {
	if t.emit.ObservePage == nil {
		return nil
	}
	items := make([]Item, 0, len(files))
	for _, file := range files {
		if !objectKey.MatchString(file.Token) {
			return ErrIncomplete
		}
		items = append(items, Item{Key: prefix + file.Token, Container: parent, Kind: "attachment"})
	}
	return t.emit.ObservePage(items)
}

func (c *lark) file(ctx context.Context, t traversal, f larkFile, parent Item, prefix string) error {
	if !objectKey.MatchString(f.Token) {
		return ErrIncomplete
	}
	key := prefix + f.Token
	if err := t.add(key); err != nil {
		return err
	}
	item := Item{Key: key, Container: parent.Key, Kind: "attachment", Title: f.Name, Filename: f.Name, Origin: parent.Origin}
	if !ingest.Supported(item.Filename) {
		item.Issue = parseError(errors.New("附件格式暂不支持"))
		return t.emit.Accept(item)
	}
	if err := t.emit.discover(item); err != nil {
		return err
	}
	item.Body, item.Issue = c.get(ctx, c.link("open-apis/drive/v1/medias/"+f.Token+"/download"), true)
	return c.deliver(ctx, item, t.known, t.emit)
}
