package criteria

import (
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func TestPreviewCanSpanSetsButNotOwners(t *testing.T) {
	doc := model()
	other := *doc.OrderedSets[0]
	other.Id = "second"
	doc.OrderedSets = append(doc.OrderedSets, &other)
	a := interval("A", "main", "", "", true, true)
	b := interval("A", "main", "", "", true, true)
	b.SetId = other.Id
	first := &meta.PropertyDef{Key: "edition", ValueType: "range", OrderedSetId: a.SetId, Ranges: []*meta.OrderedRange{a, a}}
	doc.Properties = append(doc.Properties, first,
		&meta.PropertyDef{Key: "mirror", ValueType: "range", OrderedSetId: b.SetId, Ranges: []*meta.OrderedRange{b}})
	c := catalog(t, doc)
	if pts := c.PreviewPoints(doc); len(pts) != 8 || pts[0].SetId != a.SetId || pts[4].SetId != b.SetId {
		t.Fatal("preview must deduplicate complete points in declaration order", pts)
	}
	if _, err := c.Expand("A", []*meta.OrderedRange{a, b}); err == nil {
		t.Fatal("formal expansion combined unrelated sets")
	}
	first.Ranges = append(first.Ranges, interval("B", "main", "", "", true, true))
	if pts := catalog(t, doc).PreviewPoints(doc); len(pts) != 0 {
		t.Fatal("preview would conflate owners", pts)
	}
}

func TestCarryMemberChangesOnlyReviewedRevision(t *testing.T) {
	doc := model()
	doc.OrderedSets[0].Branches[0].Revision = 2
	c := catalog(t, doc)
	p := member("6.1.3")
	before := *p
	if c.CarryMember("B", p, 1) || c.CarryMember("A", p, 3) || *p != before {
		t.Fatal("failed lookup changed the observation", p)
	}
	before.Revision = 2
	if !c.CarryMember("A", p, 1) || *p != before {
		t.Fatal("stable member did not follow its branch", p)
	}
}
