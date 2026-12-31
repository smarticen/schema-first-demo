package templates

import (
	"bytes"
	"strings"
	"testing"
)

func TestCodegenOverrideKeys(t *testing.T) {
	err := Walk("codegen", func(rel string, want []byte) error {
		_, flat, grouped := strings.Cut(rel, "/")
		if !grouped {
			t.Errorf("missing target directory for %s", rel)
			return nil
		}
		got, err := ReadCodegen(rel)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("codegen override %q: %v", rel, err)
		}
		if _, err := ReadCodegen(flat); err == nil {
			t.Errorf("accepted an override key without a target: %s", flat)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
