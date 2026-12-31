package connector

import (
	"encoding/json"
	"testing"
)

func TestLarkBlockImageCaption(t *testing.T) {
	for raw, want := range map[string]string{
		`{"image":{"token":"a","caption":{"content":" 初始化 "}}}`: "初始化",
		`{"image":{"token":"a","caption":"下一步"}}`:               "下一步",
		`{"image":{"token":"a","caption":{"note":"未知结构"}}}`:     "",
		`{"board":{"token":"b"}}`:                               "",
	} {
		var b larkBlock
		if err := json.Unmarshal([]byte(raw), &b); err != nil || b.Image.caption() != want {
			t.Fatal(raw, err, b.Image.caption())
		}
	}
}
