package criteria

import (
	"slices"
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// Describe the expected members of a range, including open and unbounded ends.
type testEdge struct {
	name     string
	included bool
}

func acceptedMembers(names []string, lo, hi testEdge) []string {
	left, right := slices.Index(names, lo.name), slices.Index(names, hi.name)
	var result []string
	for i, name := range names {
		from := lo.name == "" || left < i || i == left && lo.included
		through := hi.name == "" || i < right || i == right && hi.included
		if from && through {
			result = append(result, "m"+name)
		}
	}
	return result
}
func edgeCases(names []string) []testEdge {
	cases := []testEdge{{}}
	for _, name := range names {
		cases = append(cases, testEdge{name, false}, testEdge{name, true})
	}
	return cases
}
func eachOrder(names []string, i int, check func([]string)) {
	if i == len(names) {
		check(names)
		return
	}
	for j := i; j < len(names); j++ {
		names[i], names[j] = names[j], names[i]
		eachOrder(names, i+1, check)
		names[i], names[j] = names[j], names[i]
	}
}

func TestFiniteMembershipAndRebaseAgreement(t *testing.T) {
	names := []string{"9", "001", "春季", "LTS+"}
	x := model()
	x.OrderedSets[0].Branches[0] = branch("main", 1, names...)
	original := catalog(t, x)
	cases := edgeCases(names)
	for _, lo := range cases {
		for _, hi := range cases {
			r := interval("A", "main", lo.name, hi.name, lo.included, hi.included)
			segments := []*meta.OrderedRange{r}
			expected := acceptedMembers(names, lo, hi)
			observed, err := original.Expand("A", segments)
			if (err == nil) != (len(expected) > 0) || !slices.Equal(memberIDs(observed), expected) {
				t.Fatalf("bounds %+v %+v: %v %v", lo, hi, observed, err)
			}
			if err != nil {
				continue
			}
			for _, name := range names {
				if original.Covers("A", segments, member(name)) != slices.Contains(expected, "m"+name) {
					t.Fatalf("membership mismatch for %s", name)
				}
			}
			eachOrder(append(slices.Clone(names), "新增"), 0, func(next []string) {
				after := model()
				after.OrderedSets[0].Branches[0] = branch("main", 2, next...)
				allowed := acceptedMembers(next, lo, hi)
				lost := slices.ContainsFunc(expected, func(id string) bool { return !slices.Contains(allowed, id) })
				mapped, err := catalog(t, after).RebaseObserved("A", segments, observed)
				if (err != nil) != lost || !lost && !slices.Equal(memberIDs(mapped), expected) {
					t.Fatalf("bounds %+v %+v, next=%v, allowed=%v, want original %v or reject if any lost: got %v, %v", lo, hi, next, allowed, expected, memberIDs(mapped), err)
				}
			})
		}
	}
}

func TestDynamicQuestionMustNameItsActualOwnerRelation(t *testing.T) {
	x := model()
	x.Properties = append(x.Properties, &meta.PropertyDef{Key: "owner", ValueType: "relation", TargetType: "product"})
	x.Properties[0].RefRelationProp = "owner.tier"
	if _, err := New(map[string]*meta.MetaSchema{x.Id: x}); err == nil {
		t.Fatal("dynamic value on a different object accepted")
	}
	x.Questions[1].OwnerRelation = "owner"
	catalog(t, x)
	other := model()
	other.Id = "event"
	other.SpaceId = "other"
	other.Questions = nil
	other.OrderedSets = nil
	other.Properties = nil
	if _, err := New(map[string]*meta.MetaSchema{x.Id: x, other.Id: other}); err == nil {
		t.Fatal("cross-space catalog accepted")
	}
}
