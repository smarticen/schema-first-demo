package templates

import (
	"bytes"
	"strings"
	"testing"
)

func TestCodegenOverrideKeys(t *testing.T) {
	err := Walk("codegen", func(rel string, want []byte) error {
		_, key, grouped := strings.Cut(rel, "/")
		if !grouped {
			t.Errorf("missing target directory for %s", rel)
			return nil
		}
		got, err := ReadCodegen(key)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("codegen override %q does not identify %s: %v", key, rel, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
