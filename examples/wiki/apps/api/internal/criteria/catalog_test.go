package criteria

import (
	"slices"
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func branch(id string, revision int32, labels ...string) *meta.OrderedBranch {
	b := &meta.OrderedBranch{Id: id, Label: id, Revision: revision}
	for _, s := range labels {
		b.Members = append(b.Members, &meta.OrderedMember{Id: "m" + s, Label: s})
	}
	return b
}
func model() *meta.MetaSchema {
	return &meta.MetaSchema{Id: "product", SpaceId: "space", Properties: []*meta.PropertyDef{
		{Key: "region", ValueType: "text"}, {Key: "tier", ValueType: "text"},
		{Key: "tag", ValueType: "text", ValuePolicy: "strict", Options: "6.1.4+\nR2\nr2\n06,LTS"},
		{Key: "release", ValueType: "ordered_set", OrderedSetId: "sequence"},
		{Key: "date", ValueType: "date"},
	}, OrderedSets: []*meta.OrderedSet{
		{Id: "sequence", OwnerId: "A", Label: "发布序列", Branches: []*meta.OrderedBranch{
			branch("main", 1, "6.1.3", "6.1.4", "6.1.8", "7.0"), branch("maintenance", 1, "7.0", "6.1.8")}},
		{Id: "sequence", OwnerId: "B", Label: "发布序列", Branches: []*meta.OrderedBranch{
			branch("main", 1, "7.0", "6.1.8", "6.1.4")}},
	}, Questions: []*meta.QuestionDef{
		{Id: "supported", Label: "是否支持", PrimaryKind: "member", PrimaryField: "release", OrderedSetId: "sequence"},
		{Id: "policy", Label: "权益", PrimaryKind: "text", PrimaryField: "tag", AxisIds: []string{"tier", "region"}},
		{Id: "always", Label: "开关", PrimaryKind: "none"},
	}}
}
func catalog(t *testing.T, s *meta.MetaSchema) *Catalog {
	t.Helper()
	c, err := New(map[string]*meta.MetaSchema{s.Id: s})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func member(id string) *meta.Point {
	return &meta.Point{Kind: "member", SetId: "sequence", BranchId: "main", Revision: 1, MemberId: "m" + id}
}
func interval(owner, b, lo, hi string, includedLo, includedHi bool) *meta.OrderedRange {
	bound := func(s string, closed bool) *meta.RangeBound {
		if s == "" {
			return &meta.RangeBound{Mode: "unbounded"}
		}
		v := &meta.RangeBound{OwnerId: owner, SetId: "sequence", BranchId: b, Revision: 1, Mode: "open", MemberId: "m" + s}
		if closed {
			v.Mode = "closed"
		}
		return v
	}
	return &meta.OrderedRange{OwnerId: owner, SetId: "sequence", BranchId: b, Revision: 1, Lower: bound(lo, includedLo), Upper: bound(hi, includedHi)}
}
func TestQuestionConditionsAreCompleteAndOrderIndependent(t *testing.T) {
	c := catalog(t, model())
	point := &meta.Point{Kind: "text", Text: "6.1.4+"}
	row := []*meta.Dimension{{Id: "tier", Value: "金卡"}, {Id: "region", Value: "华东"}}
	out, err := c.Normalize("policy", "A", point, row)
	if err != nil || out[0].Id != "region" || out[1].Id != "tier" || row[0].Id != "tier" {
		t.Fatal(out, err)
	}
	out[0].Value = "华西"
	if row[1].Value != "华东" {
		t.Fatal("input row was aliased")
	}
	for _, bad := range [][]*meta.Dimension{nil, {row[0]}, {row[0], row[0]}, append(row, row[0]), {row[0], nil}, {row[0], {Id: "region", Value: " "}}, {row[0], {Id: "other", Value: "华东"}}} {
		if _, err = c.Normalize("policy", "A", point, bad); err == nil {
			t.Fatal("invalid dimensions accepted", bad)
		}
	}
	for _, bad := range []*meta.Point{nil, {Kind: "text", Text: "7.0"}, {Kind: "text", Text: "r2 "}, {Kind: "text", Text: "R2", BranchId: "x"}, member("6.1.4")} {
		if _, err = c.Normalize("policy", "A", bad, row); err == nil {
			t.Fatal("invalid primary", bad)
		}
	}
	for _, value := range []string{"6.1.4+", "r2", "R2", "06,LTS"} {
		if _, err = c.Normalize("policy", "A", &meta.Point{Kind: "text", Text: value}, row); err != nil {
			t.Fatal(err)
		}
	}
}
func TestPrimaryNoneRequiresExplicitMarker(t *testing.T) {
	c := catalog(t, model())
	if _, err := c.Normalize("always", "A", &meta.Point{Kind: "none"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*meta.Point{nil, {}, {Kind: "none", Text: "0"}, {Kind: "text", Text: "none"}, {Kind: "none", Revision: 1}} {
		if _, err := c.Normalize("always", "A", p, nil); err == nil {
			t.Fatal("implicit default", p)
		}
	}
	if _, err := c.Normalize("always", "", &meta.Point{Kind: "none"}, nil); err == nil {
		t.Fatal("owner missing")
	}
}
func TestDefinitionsAndOwners(t *testing.T) {
	base := model()
	c := catalog(t, base)
	if _, found := c.Set("sequence"); found {
		t.Fatal("ambiguous owner was guessed")
	}
	a, _ := c.OwnedSet("A", "sequence")
	if a.OwnerId != "A" || c.Schema("policy") != "product" {
		t.Fatal("wrong binding")
	}
	other := &meta.MetaSchema{Id: "guide", SpaceId: "space", Questions: base.Questions[2:]}
	if _, err := New(map[string]*meta.MetaSchema{"product": base, "guide": other}); err == nil {
		t.Fatal("second definition of the same question ID accepted")
	}
	for _, breakIt := range []func(*meta.MetaSchema){
		func(x *meta.MetaSchema) { x.Questions[1].AxisIds = []string{"tag"} },
		func(x *meta.MetaSchema) { x.Questions[1].AxisIds = []string{"tier", "tier"} },
		func(x *meta.MetaSchema) { x.Questions[2].OwnerRelation = "tag" },
		func(x *meta.MetaSchema) { x.Questions[0].PrimaryKind = "text" },
		func(x *meta.MetaSchema) { x.Properties[0].OrderedSetId = "sequence" },
		func(x *meta.MetaSchema) { x.OrderedSets[1].OwnerId = "A" },
		func(x *meta.MetaSchema) { x.OrderedSets[0].Branches[0].Members[1].Label = "6.1.3" },
		func(x *meta.MetaSchema) { x.OrderedSets[0].Branches[0].Members[1].Id = "m6.1.3" },
		func(x *meta.MetaSchema) { x.OrderedSets[0].Branches[1].Label = "main" },
		func(x *meta.MetaSchema) { x.OrderedSets[0].Branches[0].Members = nil },
	} {
		x := model()
		breakIt(x)
		if _, err := New(map[string]*meta.MetaSchema{x.Id: x}); err == nil {
			t.Fatal("invalid definition accepted")
		}
	}
}
func TestGregorianDates(t *testing.T) {
	for _, date := range []string{"2026-02-29", "0000-01-01", "2024-04-31", "2024-1-1", "1900-02-29", "2024-13-05"} {
		if ValidDate(date) {
			t.Fatal(date)
		}
	}
	for _, date := range []string{"2024-02-29", "2000-02-29", "0001-01-01"} {
		if !ValidDate(date) {
			t.Fatal(date)
		}
	}
}

func memberIDs(points []*meta.Point) []string {
	ids := make([]string, len(points))
	for i, p := range points {
		ids[i] = p.MemberId
	}
	return ids
}
func TestFiniteBranchesAndUnion(t *testing.T) {
	c := catalog(t, model())
	yes := interval("A", "main", "6.1.4", "7.0", true, false)
	no := interval("A", "main", "6.1.8", "7.0", true, true)
	for _, test := range []struct {
		segment  *meta.OrderedRange
		expected []string
	}{
		{yes, []string{"m6.1.4", "m6.1.8"}}, {no, []string{"m6.1.8", "m7.0"}},
		{interval("A", "main", "7.0", "7.0", true, true), []string{"m7.0"}},
		{interval("B", "main", "7.0", "6.1.4", true, false), []string{"m7.0", "m6.1.8"}},
		{interval("A", "main", "", "6.1.4", false, false), []string{"m6.1.3"}},
		{interval("A", "main", "6.1.8", "", true, false), []string{"m6.1.8", "m7.0"}},
	} {
		pts, err := c.Expand(test.segment.OwnerId, []*meta.OrderedRange{test.segment})
		if err != nil || !slices.Equal(memberIDs(pts), test.expected) {
			t.Fatal(memberIDs(pts), err)
		}
	}
	second := interval("A", "maintenance", "", "", false, false)
	all, err := c.Expand("A", []*meta.OrderedRange{yes, no, second})
	if err != nil || len(all) != 5 || all[3].BranchId != "maintenance" {
		t.Fatal(all, err)
	}
	p := member("6.1.8")
	if c.Compare("A", yes, p) != Inside || c.Compare("A", no, p) != Inside || c.Compare("A", second, p) != Incomparable {
		t.Fatal("branch conflated")
	}
	if c.Compare("A", yes, member("6.1.5")) != Unknown || c.Compare("A", yes, member("7.0")) != Outside {
		t.Fatal("missing and outside conflated")
	}
}
func TestRejectMalformedRangeInUnion(t *testing.T) {
	c := catalog(t, model())
	good := interval("A", "main", "6.1.4", "7.0", true, false)
	for _, mutate := range []func(*meta.OrderedRange){
		func(s *meta.OrderedRange) { s.Lower.Mode = "open"; s.Upper.MemberId = "m6.1.8" },
		func(s *meta.OrderedRange) { s.Lower.Mode = "unknown" },
		func(s *meta.OrderedRange) { s.Lower.Mode = "unbounded" },
		func(s *meta.OrderedRange) { s.Lower = nil },
		func(s *meta.OrderedRange) { s.Upper.OwnerId = "B" },
		func(s *meta.OrderedRange) { s.Upper.Revision = 2 },
		func(s *meta.OrderedRange) { s.Lower.BranchId = "maintenance" },
		func(s *meta.OrderedRange) { s.Upper.MemberId = "m6.1.5" },
		func(s *meta.OrderedRange) { s.Upper.MemberId = "m6.1.3" },
		func(s *meta.OrderedRange) { s.OwnerId = "B" },
	} {
		bad := interval("A", "main", "6.1.4", "7.0", true, false)
		mutate(bad)
		if _, err := c.Expand("A", []*meta.OrderedRange{good, bad}); err == nil {
			t.Fatal("malformed segment ignored", bad)
		}
	}
}
func TestRebaseNeverWidensObservation(t *testing.T) {
	old := catalog(t, model())
	x := model()
	x.OrderedSets[0].Branches[0] = branch("main", 2, "6.1.3", "6.1.4", "6.1.5", "6.1.8", "7.0")
	segments := []*meta.OrderedRange{interval("A", "main", "6.1.4", "7.0", true, false)}
	got, err := Rebase(old, catalog(t, x), "A", segments)
	if err != nil || !slices.Equal(memberIDs(got), []string{"m6.1.4", "m6.1.8"}) || got[0].Revision != 2 {
		t.Fatal("review invented or dropped facts", got, err)
	}
	saved, err := old.Expand("A", segments)
	if err != nil {
		t.Fatal(err)
	}
	x.OrderedSets[0].Branches[0] = branch("main", 3, "6.1.4", "6.1.5", "6.1.6", "6.1.8", "7.0")
	got, err = catalog(t, x).RebaseObserved("A", segments, saved)
	if err != nil || !slices.Equal(memberIDs(got), memberIDs(saved)) || got[0].Revision != 3 || saved[0].Revision != 1 {
		t.Fatal(got, err)
	}
	x.OrderedSets[0].Branches[0] = branch("main", 4, "6.1.4", "7.0", "6.1.8")
	if _, err = catalog(t, x).RebaseObserved("A", segments, saved); err == nil {
		t.Fatal("lost opposition silently accepted")
	}
}
