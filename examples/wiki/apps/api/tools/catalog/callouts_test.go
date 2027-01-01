package main

import (
	"os"
	"strings"
	"testing"
)

func TestCalloutCatalog(t *testing.T) {
	schema, err := os.ReadFile("../../schema/wiki/callouts.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("schema/wiki/callouts", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("schema/wiki/callouts.schema.json", schema, 0644); err != nil {
		t.Fatal(err)
	}
	const first = "kind: 备注\nwords: [memo]\nhint: 补充说明\ntone: info\nshortcuts: ['??']\n"
	if err := os.WriteFile("schema/wiki/callouts/memo.yaml", []byte(first), 0644); err != nil {
		t.Fatal(err)
	}
	if err := publishCallouts(); err != nil {
		t.Fatal(err)
	}
	const next = "kind: 核对\nwords: [check]\nhint: 操作前核对\ntone: warning\nshortcuts: ['!!']\n"
	for _, invalid := range []string{
		strings.Replace(next, "核对", "备注", 1),
		strings.Replace(next, "核对", "标题", 1),
		strings.Replace(next, "!!", "??", 1),
		strings.Replace(next, "warning", "unknown", 1),
	} {
		if err := os.WriteFile("schema/wiki/callouts/check.yaml", []byte(invalid), 0644); err != nil {
			t.Fatal(err)
		}
		if err := publishCallouts(); err == nil {
			t.Fatalf("accepted invalid callout: %s", invalid)
		}
	}
}
