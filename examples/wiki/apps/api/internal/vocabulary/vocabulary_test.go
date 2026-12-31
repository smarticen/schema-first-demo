package vocabulary

import "testing"

func TestNoUniversalOrdering(t *testing.T) {
	for _, pair := range [][2]string{
		{"6.1.4+", "7.0"}, {"6.0.1000", "6.1.0"}, {"01", "1"}, {"全版本", "R1"},
		{">=X", "Y"}, {"蓝鲸 LTS+", "蓝鲸 LTS"}, {"A", "a"}, {"甲,乙", "乙"}, {" A", "A"},
	} {
		d := Domain{}
		if d.Compare(pair[0], pair[0]) != Covered || d.Compare(pair[0], pair[1]) != Excluded {
			t.Fatalf("lost an exact value boundary %q", pair)
		}
	}
}
func TestVocabularyLimits(t *testing.T) {
	d := Domain{Mode: Literal, Catalog: `["R12","2025Q4-preview","a,b"]`}
	if d.Check("2025Q4-preview") != nil || d.Check("2025Q4") == nil || d.Check("a,b") != nil || d.Check("b") == nil {
		t.Fatal(d)
	}
	for _, mode := range []string{"release-lines", "ordered", "arbitrary"} {
		d.Mode = mode
		if d.Compare("X", "X") != Unknown || d.Check("6.0.51+") == nil {
			t.Fatal(mode)
		}
	}
}
