package formal

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

// Both sf prove and the replay script must see every application-model
// module. A new file missing from the root imports could silently escape
// #audit_sfcore, even though the rest of the Lean project builds.
func TestAuditedSources(t *testing.T) {
	files, err := FS.ReadFile("lean/SfCore.lean")
	if err != nil {
		t.Fatal(err)
	}
	entry := strings.TrimSpace(string(files))
	if !strings.HasSuffix(entry, "#audit_sfcore") {
		t.Fatal("end SfCore.lean with the axiom audit")
	}
	err = fs.WalkDir(os.DirFS("lean"), "SfCore", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".lean") {
			return err
		}
		if _, err := fs.Stat(FS, "lean/"+path); err != nil {
			return err
		}
		name := strings.ReplaceAll(strings.TrimSuffix(path, ".lean"), "/", ".")
		if !strings.Contains("\n"+entry, "\nimport "+name+"\n") {
			t.Errorf("import %s in SfCore.lean to include it in the audit", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
