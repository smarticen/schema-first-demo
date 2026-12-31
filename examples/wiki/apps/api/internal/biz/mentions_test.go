package biz

import (
	"strings"
	"testing"
)

func TestInlineMentionsUseUniqueLiteralNames(t *testing.T) {
	index := &mentionNode{}
	index.add("报表", "a")
	index.add("报表中心", "b")
	index.add("报表中心", "c")
	index.add("报表管理", "d")
	index.add("FineReport", "report")
	index.add("FR", "report")
	index.add("首页", "here")
	index.add("甲", "agent")
	text := "首页，报表中心，报表管理，报表。安装FineReport，FR、FREE、FR_10、XFR。甲方，甲。"
	expected := "首页，报表中心，[[wiki:d|报表管理]]，[[wiki:a|报表]]。安装[[wiki:report|FineReport]]，[[wiki:report|FR]]、FREE、FR_10、XFR。甲方，[[wiki:agent|甲]]。"
	if got := index.link(text, "here"); got != expected {
		t.Fatal(got)
	}
	if index.link(expected, "here") != expected {
		t.Fatal("nested an existing link")
	}
	for _, literal := range []string{"https://example.org/FR", "FR@example.com", "![报表](file)", "`FR`", "```sh\n报表\n```", "[[wiki:here|报表]]", "```ares-facts\n[{\"value\":\"报表\"}]\n```"} {
		if update := index.link(literal, "here"); update != literal {
			t.Fatal(literal, update)
		}
	}
	if text := index.link("报表管理和报表", "d"); strings.Count(text, "[[wiki:") != 1 {
		t.Fatal(text)
	}
}
