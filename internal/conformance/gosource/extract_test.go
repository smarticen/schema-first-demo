package gosource

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func module(t *testing.T, files map[string]string) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	files["go.mod"] = "module example.net/inventory\n\ngo 1.26\n"
	for file, text := range files {
		target := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestProductionBindings(t *testing.T) {
	const rules = `//go:build warehouse

package stock
//line other.go:17
func reserve(cold bool, bin, backup string) bool { return !cold && bin != "" && bin == backup }
func amount(requested, available int32) int32 {
	if requested <= -1 { return 0 }
	return min(requested, available)
}
func advance(seq uint64) uint64 { return seq + 0x1 }
func label(cold bool) string {
	if cold { return "冰\"\n" }
	return "dry"
}
`
	const callers = `package stock
type Shelf struct { seq uint64 }
func (s *Shelf) Move(cold bool, bin, backup string) bool {
	if !reserve(cold,bin,backup) { return false }
	s.seq = advance(s.seq)
	return true
}
func (s Shelf) Take(n int32) int32 { return amount(n,4) }
func wrap(do func() string) string { return do() }
func Print(cold bool) string { return wrap(func() string { return label(cold) }) }
`
	dir := module(t, map[string]string{
		"internal/stock/rules.go":      rules,
		"internal/stock/shelf.go":      callers,
		"internal/stock/other.go":      "//go:build !warehouse\n\npackage stock\nvar bad = unknown\n",
		"internal/stock/shelf_test.go": "package stock\nvar bad = unknown\n",
	})
	bindings := []Binding{
		{"reserve", "Shelf.Move", "!reserve(cold, bin, backup)"},
		{"amount", "Shelf.Take", "return amount(n, 4)"},
		{"advance", "Shelf.Move", "s.seq = advance(s.seq)"},
		{"label", "Print", "return label(cold)"},
	}
	env := append(os.Environ(), "GOFLAGS=-tags=warehouse")
	got, err := Extract(t.Context(), dir, env, "internal/stock", bindings)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		params       []string
		result, body string
	}{
		{[]string{"Bool", "String", "String"}, "Bool", `(((!x0) && (x1 != "")) && (x1 == x2))`},
		{[]string{"Int", "Int"}, "Int", "(if (decide (x0 <= (-1 : Int))) then (0 : Int) else (min x0 x1))"},
		{[]string{"UInt64"}, "UInt64", "(x0 + (1 : UInt64))"},
		{[]string{"Bool"}, "String", `(if x0 then (String.ofList (List.map Char.ofNat [20912,34,10])) else "dry")`},
	}
	if len(got) != len(want) {
		t.Fatalf("returned %d functions", len(got))
	}
	for i, f := range got {
		if f.File != "internal/stock/rules.go" || f.CallerFile != "internal/stock/shelf.go" ||
			string(f.Source) != rules || string(f.CallerSource) != callers || f.Name != bindings[i].Function {
			t.Errorf("mismatched source for %s", f.Name)
		}
		if !slices.Equal(f.Params, want[i].params) || f.Result != want[i].result || f.Body != want[i].body {
			t.Errorf("%s = %v → %s: %s", f.Name, f.Params, f.Result, f.Body)
		}
	}
}

func TestRejectUseDrift(t *testing.T) {
	const use = "accept(a, b)"
	const rules = `package stock
func accept(a,b int) bool {return a>b}
`
	for _, tc := range []struct{ name, body, expected string }{
		{"arguments", "if accept(b,a) { return true }; return false", use},
		{"polarity", "if !accept(a,b) { return true }; return false", use},
		{"shadow", "accept := func(a,b int)bool{return false}; if accept(a,b){return true}; return false", use},
		{"duplicate", "if accept(a,b) { return true }; return accept(b,a)", use},
		{"blank", "_ = accept(a,b); return false", "_ = accept(a, b)"},
		{"discard", "accept(a,b); return false", use},
		{"unused", "ok := accept(a,b); _ = ok; return false", "ok := accept(a, b)"},
		{"unused branch", "ok := accept(a,b); if false {return ok}; return false", "ok := accept(a, b)"},
		{"unused negation", "ok := accept(a,b); _ = !ok; return false", "ok := accept(a, b)"},
		{"unreachable", "return false; if accept(a,b){return true}; return false", use},
		{"dead branch", "if false {if accept(a,b){return true}};return false", use},
		{"dead closure", "_ = func()bool { if accept(a,b){return true};return false }; return false", use},
		{"type error", "if accept(a,b){return unknown};return false", use},
		{"test only", "return false", use},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := module(t, map[string]string{
				"stock.go":      rules + "func move(a,b int) bool {" + tc.body + "}\n",
				"stock_test.go": "package stock\nfunc move(a,b int) bool {if accept(a,b){return true};return false}\n",
			})
			if _, err := Extract(t.Context(), dir, nil, ".", []Binding{{"accept", "move", tc.expected}}); err == nil {
				t.Fatal("accepted disconnected call")
			}
		})
	}
}

func TestRejectUnsupported(t *testing.T) {
	for _, tc := range []struct{ name, source, call string }{
		{"side effect", "func rule(x int) int { x++; return x }", "rule(1)"},
		{"global", "var quota int; func rule(x int) int { return quota }", "rule(1)"},
		{"named result", "func rule(x int) (y int) { return x }", "rule(1)"},
		{"signed overflow", "func rule(x int64) int64 { return x+1 }", "rule(1)"},
		{"comparison with effects", "func f()bool{return true};func rule(x bool) bool { return x && f() }", "rule(true)"},
		{"generic", "func rule[T ~int](x T) T {return x}", "rule(1)"},
		{"shadowed min", "func min(x,y int) int {return y};func rule(x int) int{return min(x,5)}", "rule(1)"},
		{"unused branch", "func rule(x int) int {if false { panic(0) }; return x}", "rule(1)"},
		{"invalid utf8", `func rule(x int) string {return "\xff"}`, "rule(1)"},
		{"string order", `func rule(x string) bool {return x < "b"}`, `rule("a")`},
		{"float", "func rule(x float32) float32 {return x}", "rule(1)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := module(t, map[string]string{"stock.go": "package stock\n" + tc.source + "\nfunc use() any {return " + tc.call + "}\n"})
			_, err := Extract(t.Context(), dir, nil, ".", []Binding{{"rule", "use", "return " + tc.call}})
			if err == nil || !strings.HasPrefix(err.Error(), "rule:") {
				t.Fatalf("expected translation rejection, got %v", err)
			}
		})
	}
}

func TestValidateBinding(t *testing.T) {
	b := Binding{"rule", "Shelf.Take", "return rule(n)"}
	for _, pkg := range []string{"", "../etc", "/var", "...", "a/...", ".\\internal"} {
		if validate(pkg, []Binding{b}) == nil {
			t.Errorf("accepted package %q", pkg)
		}
	}
	for _, bs := range [][]Binding{nil, {b, b}, {{"rule«", "f", "x"}}, {{"_", "f", "x"}}, {{"rule", "a.b.c", "x"}}, {{"rule", "f", ""}}} {
		if validate(".", bs) == nil {
			t.Errorf("accepted bindings %v", bs)
		}
	}
}

func TestConstantConversion(t *testing.T) {
	const source = `package stock
func price(x uint64) uint64 { return min(x, min(18446744073709551617, 18446744073709551615)) + 1 }
func order(x uint64) uint64 { return price(x) }
`
	dir := module(t, map[string]string{"stock.go": source})
	fns, err := Extract(t.Context(), dir, nil, ".", []Binding{{"price", "order", "return price(x)"}})
	if err != nil {
		t.Fatal(err)
	}
	// Reducing the operands modulo 2^64 before evaluating min gives 1,
	// whereas Go only converts the final constant to uint64.
	if got := fns[0].Body; got != "((min x0 (18446744073709551615 : UInt64)) + (1 : UInt64))" {
		t.Fatal(got)
	}
	oversized := strings.Replace(source, "18446744073709551615", "18446744073709551616", 1)
	dir = module(t, map[string]string{"stock.go": oversized})
	if _, err := Extract(t.Context(), dir, nil, ".", []Binding{{"price", "order", "return price(x)"}}); err == nil || !strings.Contains(err.Error(), "type check") {
		t.Fatalf("expected Go overflow rejection, got %v", err)
	}
}
