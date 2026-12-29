package sfapp

import (
	"reflect"
	"testing"

	"schema-first-demo/internal/backend"
)

func TestPluginTargetPlans(t *testing.T) {
	for _, target := range []string{"", "go", "typescript", "fullstack"} {
		cfg := Config{Target: target}
		if err := cfg.defaults(); err != nil {
			t.Fatal(err)
		}
		want := target
		if want == "" {
			want = "fullstack" // The standalone plugin includes its SDK by default.
		}
		if cfg.Target != want || !reflect.DeepEqual(cfg.plan, backend.Lookup(want)) {
			t.Errorf("target %q resolved to %q %+v", target, cfg.Target, cfg.plan)
		}
	}
	cfg := Config{Target: "unknown"}
	if err := cfg.defaults(); err == nil {
		t.Fatal("unknown target accepted")
	}
}
