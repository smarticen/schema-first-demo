package sfapp

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestProjectDigestMigratesBareChecksums(t *testing.T) {
	cfg, generate := projectFixture(t)
	const name = "openapi.yaml"
	const original = "openapi: 3.0.0\n"
	const revised = "openapi: 3.0.3\n"
	if err := generate(map[string]string{name: original}); err != nil {
		t.Fatal(err)
	}

	// Emulate an existing v1 checkout without relying on the current writer.
	old := projectStateFile{Version: 1, Target: cfg.Target, Files: map[string]string{name: fmt.Sprintf("%x", sha256.Sum256([]byte(original)))}}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	manifest := cfg.Project + "/" + projectState
	if err := os.WriteFile(manifest, data, 0644); err != nil {
		t.Fatal(err)
	}

	if err := generate(map[string]string{name: revised}); err != nil {
		t.Fatal(err)
	}
	wantFile(t, name, revised)
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var state projectStateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	expected := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(revised)))
	if state.Files[name] != expected {
		t.Fatal("manifest must identify the algorithm and hash the exact output bytes")
	}

	if err := os.WriteFile(cfg.Project+"/"+name, []byte("local edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := generate(map[string]string{name: original}); err == nil {
		t.Fatal("published over a local change")
	}
	wantFile(t, name, "local edit")
	wantFile(t, projectState, string(raw))
}

func TestProjectDigestRejectsMalformedIdentifiers(t *testing.T) {
	sum := strings.Repeat("a", 64)
	for _, invalid := range []string{"", sum[:62], "sha256:" + sum + "00", "sha256:" + strings.Repeat("x", 64), "sha1:" + sum, "sha256:sha256:" + sum} {
		raw, err := json.Marshal(projectStateFile{Version: 1, Files: map[string]string{"api/test.pb.go": invalid}})
		if err != nil {
			t.Fatal(err)
		}
		var state projectStateFile
		if err := state.decode(raw); err == nil {
			t.Errorf("accepted invalid digest %q", invalid)
		}
	}
}
