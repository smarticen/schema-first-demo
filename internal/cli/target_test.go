package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestSchemaTargetSelection(t *testing.T) {
	model := t.TempDir()
	const original = "name: app\ngo_module: example.org/app\n# keep\nextension: custom\ncodegen:\n  business_dir: business\n"
	const goSource = "internal/biz/extra.go"
	putFixture(t, model, "business/"+goSource, "package biz\n")
	const source = "proto/api/item/v1/item.proto"
	putFixture(t, model, "sf.yaml", original)
	putFixture(t, model, source, `syntax = "proto3"; package item.v1; message Item {}`)

	for _, target := range []string{targetTypeScript, targetFullStack, targetGo} {
		t.Run(target, func(t *testing.T) {
			dst := t.TempDir()
			cfg, err := loadConfigForTarget(model, target)
			if err != nil || cfg.Target != target {
				t.Fatalf("load target: %v %#v", err, cfg)
			}
			if err := materializeSchemaDir(model, dst, cfg); err != nil {
				t.Fatal(err)
			}
			if fileExists(filepath.Join(dst, goSource)) != (target != targetTypeScript) {
				t.Fatal("Go-only business source copied to the wrong target")
			}
			output, err := LoadConfig(dst)
			if err != nil || output.Target != target || (target != targetTypeScript && output.DB != dbNone) {
				t.Fatalf("materialized target: %v %#v", err, output)
			}
			saved := fixtureContent(t, filepath.Join(dst, "sf.yaml"))
			var values map[string]any
			if err := yaml.Unmarshal([]byte(saved), &values); err != nil || values["extension"] != "custom" || !strings.Contains(saved, "# keep") {
				t.Fatalf("dropped model configuration: %v\n%s", err, saved)
			}
			if _, err := loadConfigForTarget(dst, target); err == nil || !strings.Contains(err.Error(), "schema-only") {
				t.Fatalf("in-place target switch: %v", err)
			}
			other := targetTypeScript
			if other == target {
				other = targetFullStack
			}
			next, err := loadConfigForTarget(model, other)
			if err != nil {
				t.Fatal(err)
			}
			const addition = "proto/api/other/v1/other.proto"
			putFixture(t, model, addition, `syntax = "proto3"; package other.v1;`)
			if err := materializeSchemaDir(model, dst, next); err == nil || !strings.Contains(err.Error(), "different --out") {
				t.Fatalf("wrong destination accepted: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dst, addition)); !os.IsNotExist(err) || fixtureContent(t, filepath.Join(dst, "sf.yaml")) != saved {
				t.Fatal("refused generation modified the other application")
			}
			if err := os.Remove(filepath.Join(model, addition)); err != nil {
				t.Fatal(err)
			}
		})
	}
	if fixtureContent(t, filepath.Join(model, "sf.yaml")) != original {
		t.Fatal("source config changed")
	}
	if _, err := loadConfigForTarget(model, "typo"); err == nil || !strings.Contains(err.Error(), "unsupported target") {
		t.Fatalf("silently ignored bad target: %v", err)
	}
}

func TestTargetChecksWebConfigBeforeCopy(t *testing.T) {
	model := t.TempDir()
	putFixture(t, model, "sf.yaml", "name: app\ngo_module: example.org/app\nweb:\n  dir: ../outside\n")
	putFixture(t, model, "proto/api/msg.proto", `syntax = "proto3";`)
	if _, err := loadConfigForTarget(model, targetTypeScript); err == nil || !strings.Contains(err.Error(), "project subdirectories") {
		t.Fatalf("did not apply web target constraints: %v", err)
	}
}
