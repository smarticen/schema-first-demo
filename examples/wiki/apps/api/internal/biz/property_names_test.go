package biz

import (
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestLiteralMetadataCannotBecomeEvidenceForAnAnswer(t *testing.T) {
	names := labelKeys{}
	names.bind("地区", "area")
	names.bind("地区", "other")
	names.bind("地区", "area")
	if names["地区"] != "" {
		t.Fatal("ambiguous historical label rebound")
	}
	topic := servingTopic{facts: []*wiki.AttributeFact{
		{Key: "region", Value: "华东", Evidence: []string{"a@1#p1"}},
		{Key: "region", Value: "华东", Evidence: []string{"b@2#field/tag/region"}},
		{Key: "city", Value: "华东", Evidence: []string{"c@3#field/city"}},
	}}
	if refs := topic.observations("region", "华东"); len(refs) != 1 || refs[0] != "b@2#field/tag/region" {
		t.Fatal("a descriptive header cannot establish a condition", refs)
	}
}

func TestLiteralMetadataLeavesTypedValuesAndConditionsAlone(t *testing.T) {
	schema := &blueprint{Properties: []*property{
		{Label: "地区", Key: "area", ValueType: "text", Applicability: true},
		{Label: "环境", Key: "env", ValueType: "text"},
		{Label: "制品", Key: "item", ValueType: "relation"},
		{Label: "名称", Key: "name", ValueType: "text"},
		{Label: "别名", Key: "alias", ValueType: "text"},
	}, Questions: []*meta.QuestionDef{{AxisIds: []string{"env"}}}}
	p := &publicationPlan{schema: &evolution{}}
	raw := Snapshot{ID: "a", Cursor: "1", Content: "地区：华南\n环境：预发\n制品：X\n名称：推测\n别名：:A,01", Attributes: map[string]string{"name": "原稿已登记"}}
	origins := map[string]string{}
	got, err := p.attributeInput(schema, raw, origins)
	if err != nil || len(got) != 2 || got["name"] != "原稿已登记" || got["alias"] != ":A,01" || origins["alias"] != "a@1#p1" || len(origins) != 1 {
		t.Fatal(got, origins, err)
	}
	raw.Route = "specific"
	only, err := p.attributeInput(schema, raw, nil)
	if err != nil || len(only) != 1 || only["name"] != "原稿已登记" {
		t.Fatal(only, err)
	}
}
