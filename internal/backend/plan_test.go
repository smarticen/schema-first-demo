package backend

import (
	"errors"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func TestTargetPlans(t *testing.T) {
	for _, tc := range []struct {
		target            string
		lang              v2.TargetLanguage
		runtime           Runtime
		web               bool
		generate, observe string
	}{
		{"", v2.TargetLanguage_TARGET_LANGUAGE_GO, Kratos, false, "custom go", "go"},
		{"go", v2.TargetLanguage_TARGET_LANGUAGE_GO, Kratos, false, "custom go", "go"},
		{"fullstack", v2.TargetLanguage_TARGET_LANGUAGE_GO, Kratos, true, "ts custom go", "go ts"},
		{"typescript", v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, Node, true, "ts custom", "ts"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			p, err := Resolve(tc.target)
			if err != nil || p.Language != tc.lang || p.Runtime != tc.runtime || p.Web != tc.web || p.ConnectGo() != (tc.target == "fullstack") {
				t.Fatalf("wrong plan %+v: %v", p, err)
			}
			var calls []string
			run := func(name string) func() error {
				return func() error { calls = append(calls, name); return nil }
			}
			a := Adapters{GoModule: run("go"), TypeScriptPackage: run("ts")}
			if err := p.Generate(a, run("custom")); err != nil || strings.Join(calls, " ") != tc.generate {
				t.Fatalf("generate %v: %v", calls, err)
			}
			calls = nil
			if err := p.Observe(a); err != nil || strings.Join(calls, " ") != tc.observe {
				t.Fatalf("observe %v: %v", calls, err)
			}
			for _, db := range []string{"none", "sqlite", "postgres", "mysql"} {
				wantSQLC := db != "none" && tc.runtime == Kratos
				wantAtlas := wantSQLC || db == "postgres" || db == "mysql"
				for tool, want := range map[string]bool{"buf": true, "go": tc.runtime == Kratos, "wire": tc.runtime == Kratos, "npm": tc.web, "sqlc": wantSQLC, "atlas": wantAtlas} {
					if p.UsesTool(tool, db) != want {
						t.Errorf("%s tool %s: want %t", db, tool, want)
					}
				}
			}
		})
	}
}

func TestRejectIncompletePlansBeforeRunningAnyAdapter(t *testing.T) {
	if p, err := Resolve("unknown"); err == nil || p.GoModule() || p.Language != 0 {
		t.Fatalf("unknown target fell back to %+v: %v", p, err)
	}
	unexpected := func() error { t.Fatal("adapter ran"); return nil }
	for _, adapters := range []Adapters{{GoModule: unexpected}, {TypeScriptPackage: unexpected}} {
		p := Lookup(FullStack)
		if p.Generate(adapters, unexpected) == nil || p.Observe(adapters) == nil {
			t.Fatal("accepted incomplete adapters")
		}
	}
	stop := errors.New("stop")
	failure := func() error { return stop }
	p := Lookup(FullStack)
	if err := p.Generate(Adapters{GoModule: unexpected, TypeScriptPackage: failure}, unexpected); !errors.Is(err, stop) {
		t.Fatalf("lost generator failure: %v", err)
	}
	if err := p.Generate(Adapters{GoModule: unexpected, TypeScriptPackage: func() error { return nil }}, failure); !errors.Is(err, stop) {
		t.Fatalf("lost custom plugin failure: %v", err)
	}
	if err := p.Observe(Adapters{GoModule: failure, TypeScriptPackage: unexpected}); !errors.Is(err, stop) {
		t.Fatalf("lost probe failure: %v", err)
	}
}

// An extra generated artifact can use its own adapter without changing the
// dispatcher, the probe order or the list of supported languages.
func TestArtifactRegistrationIsOperationSpecific(t *testing.T) {
	const manifest Artifact = "manifest"
	p := Lookup(Go)
	p.generate = []Artifact{manifest, customPlugins, GoModule}
	var calls []string
	a := Adapters{
		manifest: func() error { calls = append(calls, "manifest"); return nil },
		GoModule: func() error { calls = append(calls, "go"); return nil },
	}
	if err := p.Generate(a, nil); err != nil || strings.Join(calls, " ") != "manifest go" {
		t.Fatalf("custom projection: %v, %v", calls, err)
	}
	calls = nil
	delete(a, manifest)
	if err := p.Observe(a); err != nil || strings.Join(calls, " ") != "go" {
		t.Fatalf("unexpected probe requirement: %v, %v", calls, err)
	}
	if err := p.Generate(a, nil); err == nil || !strings.Contains(err.Error(), string(manifest)) {
		t.Fatalf("missing artifact accepted: %v", err)
	}
}
