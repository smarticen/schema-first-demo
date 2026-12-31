package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestPropertyLabelsRetainAnchorsAcrossRenames(t *testing.T) {
	s := example(t)
	st := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: json.RawMessage(`[
		{"key":"editor","label":"负责人","value_type":"text","required":true},
		{"key":"code","label":"资料编号","value_type":"text"},
		{"key":"tags","label":"区域","value_type":"text","multiple":true},
		{"key":"day","label":"登记日","value_type":"date"}
	]`)})
	doc := s.source("手册", "# 观察记录\n\n负责人：林\n资料编号：006.1.4+\n区域：春季、稳定,试用\n区域: 华西\n登记日：2024-02-29\n\n负责人：这只是正文", st, nil)
	s.refresh("succeeded")
	check := func() {
		t.Helper()
		pages := s.pages()
		if len(pages) != 1 {
			t.Fatal(pages)
		}
		page := pages[0]
		m := page.Attributes
		if m["editor"] != "林" || m["day"] != "2024-02-29" || m["code"] != "006.1.4+" {
			t.Fatal(m)
		}
		var tags []string
		checkCall(t, json.Unmarshal([]byte(m["tags"]), &tags))
		if len(tags) != 2 || !strings.Contains(m["tags"], "春季、稳定,试用") {
			t.Fatal(tags)
		}
		var observations []*wiki.AttributeFact
		checkCall(t, json.Unmarshal(page.AttributeFacts, &observations))
		if len(observations) != 4 {
			t.Fatal(observations)
		}
		for _, x := range observations {
			if len(x.Evidence) != 1 || !strings.HasPrefix(x.Evidence[0], doc.ID.String()+"@") || !strings.HasSuffix(x.Evidence[0], "#p2") {
				t.Fatal(x)
			}
		}
	}
	check()
	st.Properties = json.RawMessage(strings.Replace(string(st.Properties), "负责人", "维护人", 1))
	st = s.schema(st)
	s.refresh("succeeded")
	run, err := s.work.Refresh(s.Context(), s.space, true, nil)
	checkCall(t, err)
	if run.State != "succeeded" {
		t.Fatal(run)
	}
	check()
	st.Properties = json.RawMessage(`[{"key":"replacement","label":"负责人","value_type":"text"}]`)
	s.schema(st)
	s.refresh("succeeded")
	if attrs := s.read("guide/手册.md").Attributes; len(attrs) != 0 {
		t.Fatal("an old header was automatically rebound to a new business field", attrs)
	}
}

func TestHeaderAttributesWithdrawIndependently(t *testing.T) {
	s := example(t)
	st := s.schema(&domain.MetaSchema{Title: "公告", SchemaKey: "notice", Properties: json.RawMessage(`[
		{"key":"owner","label":"负责人","value_type":"text"},
		{"key":"code","label":"编号","value_type":"text"}
	]`)})
	a := s.source("编辑", "负责人：甲\n\n摘要", st, map[string]string{"topic": "联合公告"})
	s.source("索引", "编号：B,2\n\n说明", st, map[string]string{"topic": "联合公告"})
	s.refresh("succeeded")
	page := s.read("notice/联合公告.md")
	if page.Attributes["owner"] != "甲" || page.Attributes["code"] != "B,2" {
		t.Fatal(page)
	}
	checkCall(t, s.deleteSource(t.Context(), a.ID))
	page = s.read(page.PageKey)
	if page.Attributes["owner"] != "" || page.Attributes["code"] != "B,2" {
		t.Fatal(page)
	}
}

func TestHeaderValuesRemainSubjectToValidation(t *testing.T) {
	s := example(t)
	st := s.schema(&domain.MetaSchema{Title: "文档", SchemaKey: "docs", Properties: json.RawMessage(`[
		{"key":"day","label":"采集日","value_type":"date","required":true}
	]`)})
	raw := s.source("示例", "采集日：2024-02-29\n\n样本", st, nil)
	s.refresh("succeeded")
	before := s.generation()
	for _, header := range []string{"采集日：2026-02-29", "采集日：2024-02-29\n采集日：2025-03-01", "采集日：", "```text\n采集日：2024-02-29\n```"} {
		raw.Config["content"] = header + "\n\n样本"
		_, err := s.deps.Source.UpdateSource(t.Context(), raw)
		checkCall(t, err)
		s.refresh("failed")
		if s.generation() != before {
			t.Fatalf("invalid metadata advanced the generation: %q", header)
		}
	}
}
