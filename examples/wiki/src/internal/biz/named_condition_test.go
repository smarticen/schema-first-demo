package biz

import (
	"testing"

	"example.com/wiki/app/internal/vocabulary"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func TestNamedConditionRequiresDeclaredKey(t *testing.T) {
	const label = "青鸾·秋季版+"
	for _, key := range []string{"region", "edition", "service_line"} {
		field := &property{Key: key, Label: "产品版本", ValueType: "text", Applicability: true}
		kind := &blueprint{Properties: []*property{field}}
		row := &scope{Values: map[string]string{key: label}}
		check := func(asked, value string, want vocabulary.Match) {
			t.Helper()
			q, err := newSearch(nil, &retrieve.SearchKnowledgeRequest{Conditions: map[string]string{asked: value}})
			if err != nil {
				t.Fatal(err)
			}
			if got := q.matchRow(kind, row); got != want {
				t.Fatalf("schema %q, condition %q=%q: got %v, want %v", key, asked, value, got, want)
			}
		}
		check(key, label, vocabulary.Covered)
		check(key, "青鸾·冬季版", vocabulary.Excluded)
		check("产品版本", label, vocabulary.Unknown)
		if key != "edition" {
			check("edition", label, vocabulary.Unknown)
		}
		field.Label = "适用范围"
		check(key, label, vocabulary.Covered)
		row.Values = nil
		check(key, label, vocabulary.Unknown)
	}
	if _, err := newSearch(nil, &retrieve.SearchKnowledgeRequest{
		Conditions: map[string]string{"channel": label},
		Filters:    map[string]string{"channel": "另一个渠道"},
	}); err == nil {
		t.Fatal("conflicting named inputs must be rejected")
	}
}
