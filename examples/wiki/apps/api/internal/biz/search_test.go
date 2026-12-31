package biz

import (
	"strings"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

func TestSearchTerms(t *testing.T) {
	got := terms("FineBI报表参数：ERR_01 AND !", true)
	for _, s := range []string{`"finebi"`, `"报表"`, `"表参"`, `"参数"`, `"err"`, `"01"`, `"and"`} {
		if !strings.Contains(got, s) {
			t.Fatal(s, got)
		}
	}
	if terms("雨", true) != `"雨"` || !strings.Contains(terms("暴雨", false), "雨") {
		t.Fatal("one Han character")
	}
}
func TestMixedScriptTokenBoundaries(t *testing.T) {
	const text = "A雨𠀀カbあC"
	if got := terms(text, false); got != "a 雨 雨𠀀 𠀀 𠀀カ カ b あ c" {
		t.Fatal(got)
	}
	if got := strings.Join(queryWords(text), " "); got != "a 雨𠀀 𠀀カ b あ c" {
		t.Fatal(got)
	}
}

func TestScopedSearch(t *testing.T) {
	query, err := newSearch(nil, &retrieve.SearchKnowledgeRequest{Subject: "FineBI", Conditions: map[string]string{"edition": "6.1.5"}})
	if err != nil {
		t.Fatal(err)
	}
	tpe := &blueprint{Properties: []*property{
		{Key: "owner", ValueType: "relation", TargetType: "product", Applicability: true},
		{Key: "edition", ValueType: "text", Applicability: true},
	}}
	row := func(subject, value string) *scope {
		return &scope{Subject: subject, Values: map[string]string{"edition": value}, Comparisons: map[string]string{"edition": "literal"}}
	}
	pairs := []*scope{row("FineReport", "6.1.5"), row("FineBI", "6.0 ~ 6.1.3")}
	if match, _ := query.applicable(tpe, pairs); match != nil {
		t.Fatal("combined different products", match)
	}
	if m, w := query.applicable(tpe, []*scope{row("FineBI", "")}); m == nil || w.String() != "unknown" {
		t.Fatal("unknown version excluded")
	}
	if match, _ := query.applicable(tpe, []*scope{row("FineBI", "6.1.4+")}); match != nil {
		t.Fatal("a literal plus sign implied a version range")
	}
	query.req.Conditions["edition"] = "6.1.4+"
	if m, w := query.applicable(tpe, []*scope{row("FineBI", "6.1.4+")}); m == nil || w.String() != "covered" {
		t.Fatal("specific scope not promoted")
	}
}
