package biz

import (
	"strings"
	"testing"
)

func TestDeclarationFenceBoundaries(t *testing.T) {
	const payload = `[{"topic_id":"$page","question_id":"switch","owner_id":"$topic","primary":{"kind":"none"},"value":"关"}]`
	const block = statementFence + "\n" + payload + "\n```"
	for _, newline := range []string{"\n", "\r\n"} {
		body := strings.ReplaceAll("原始说明\n\n"+block, "\n", newline)
		rows, err := extractDeclarations(Snapshot{Content: body})
		if err != nil || len(rows) != 1 || rows[0].Anchor != "p2" || rows[0].Statement.Value != "关" {
			t.Fatalf("lost the canonical declaration: %+v, %v", rows, err)
		}
	}
	for _, body := range []string{
		"说明\n" + block,
		"说明\n " + block,
		"说明\r\n   " + block,
		"说明\r\t" + block,
		"\uFEFF" + block,
		"说明\n\u3000```\tares-facts  \n" + payload + "\n```",
		"~~~ares-facts\n" + payload + "\n~~~",
		"  ~~~~  ares-facts extra\n" + payload + "\n~~~~",
		"````ares-facts\n" + payload + "\n````",
		block + "\n\n说明\n  ~~~ares-facts",
	} {
		if rows, err := extractDeclarations(Snapshot{Content: body}); err == nil || len(rows) != 0 {
			t.Errorf("a misplaced declaration must hold the whole source: %q, %+v, %v", body, rows, err)
		}
	}
	for _, body := range []string{
		"说明里提到 ares-facts，不是来源声明。",
		"请添加 ```ares-facts 代码块",
		"```text\nares-facts\n```",
		"~~~text\nares-facts\n~~~",
		"> " + block,
		"~~ares-facts~~",
		"~~~ares-facts-notes",
	} {
		if rows, err := extractDeclarations(Snapshot{Content: body}); err != nil || len(rows) != 0 {
			t.Errorf("ordinary prose or code mistaken for a declaration: %q, %+v, %v", body, rows, err)
		}
	}
}
