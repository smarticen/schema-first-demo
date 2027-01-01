package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAndReplay(t *testing.T) {
	project := t.TempDir()
	source := filepath.Join(project, "lib")
	put(t, filepath.Join(source, "parcel.txt"), "parcel NewParcel {{.Original}} {Parcel}\n")
	put(t, filepath.Join(source, "tests/parcel_case.txt"), "reject Parcel\n")
	put(t, filepath.Join(source, ".env"), "unrelated")
	dir := "templates/languages/custom/modules/record"
	if err := runCLI("template", "extract", dir, "--from", "lib", "--name", "parcel", "--pascal",
		"parcel.txt", "tests/parcel_case.txt", "-d", project); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(source, "parcel.txt"), "parcel NewParcel {{.Original}} {Parcel}\n")
	wantFile(t, filepath.Join(project, dir, "tests/__name___case.txt.tmpl"), "reject {{pascal .Name}}\n")
	if _, err := os.Stat(filepath.Join(project, dir, ".env")); !os.IsNotExist(err) {
		t.Fatalf("extracted an unrelated file: %v", err)
	}
	args := []string{"add", "module", "record", "lib", "--lang", "custom", "-d", project}
	if err := runCLI(append(args, "--name", "parcel", "--check")...); err != nil {
		t.Fatal(err)
	}
	args = append(args, "--name", "dispatch_note")
	if err := runCLI(append(args, "--check")...); err == nil || !strings.Contains(err.Error(), "dispatch_note.txt") {
		t.Fatalf("missing instance passed or lacked a path: %v", err)
	}
	if err := runCLI(append(args, "--add-missing")...); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(source, "dispatch_note.txt"), "dispatch_note NewDispatchNote {{.Original}} {DispatchNote}\n")
	wantFile(t, filepath.Join(source, "tests/dispatch_note_case.txt"), "reject DispatchNote\n")
	put(t, filepath.Join(source, "dispatch_note.txt"), "local decision")
	if err := runCLI(append(args, "--add-missing")...); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(append(args, "--check")...); err == nil || !strings.Contains(err.Error(), "dispatch_note.txt") {
		t.Fatalf("changed instance passed or lacked a path: %v", err)
	}
	wantFile(t, filepath.Join(source, "dispatch_note.txt"), "local decision")
}

func TestExtractOnlySelectedTextAndLiteralNames(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "src/main.txt"), "package receipt\nuse ReceiptEvent\n")
	put(t, filepath.Join(project, "src/binary"), "\x00\xff")
	put(t, filepath.Join(project, "secret"), "private")
	dir := "templates/apps/receiver"
	args := []string{"template", "extract", dir, "-d", project, "--from", "src", "--name", "receipt"}
	put(t, filepath.Join(project, "src/node_modules/lib/main.txt"), "vendor")
	for _, bad := range []string{"../secret", "missing", "binary", ".", "main.txt", "node_modules/lib/main.txt"} {
		if err := runCLI(append(args, "main.txt", bad)...); err == nil {
			t.Errorf("accepted invalid input %q", bad)
		}
		if _, err := os.Stat(filepath.Join(project, dir)); !os.IsNotExist(err) {
			t.Fatalf("left partial template: %v", err)
		}
	}
	if err := runCLI(append(args, "main.txt")...); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(project, dir, "README.md"), "edited")
	if err := runCLI(append(args, "main.txt")...); err == nil {
		t.Fatal("extract must not overwrite a maintained template")
	}
	wantFile(t, filepath.Join(project, dir, "README.md"), "edited")
	if err := runCLI("add", "app", "receiver", "apps/report", "-d", project); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "apps/report/main.txt"), "package report\nuse ReceiptEvent\n")
}

func TestExtractChecksExistingExamplesBeforeWriting(t *testing.T) {
	project := t.TempDir()
	for name, body := range map[string]string{
		"order": "NewOrder", "line_item": "NewLineItem", "invoice": "NewInvoice",
	} {
		put(t, filepath.Join(project, name+".txt"), body)
		put(t, filepath.Join(project, name+"_test.txt"), "assert "+body)
	}
	const dest = "templates/modules/record"
	args := []string{"template", "extract", dest, "-d", project, "--name", "order", "--pascal",
		"order.txt", "order_test.txt", "--example", "line_item", "--example", "invoice"}
	put(t, filepath.Join(project, "line_item_test.txt"), "different behavior")
	if err := runCLI(args...); err == nil || !strings.Contains(err.Error(), "differs line_item_test.txt") {
		t.Fatalf("expected a diagnostic about the inconsistent example: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, dest)); !os.IsNotExist(err) {
		t.Fatalf("created a template despite the mismatch: %v", err)
	}
	put(t, filepath.Join(project, "line_item_test.txt"), "assert NewLineItem")
	if err := runCLI(args...); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, dest, "__name___test.txt.tmpl"), "assert New{{pascal .Name}}")
}

func TestExtractRequiresARealSubstitution(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "main.txt"), "before")
	for _, flags := range [][]string{nil, {"--name", "missing"}, {"--name", "before", "--example", "../outside"}} {
		err := runCLI(append([]string{"template", "extract", "templates/apps/demo", "main.txt", "-d", project}, flags...)...)
		if err == nil {
			t.Errorf("unexpected success with %q", flags)
		}
	}
}

func TestExtractRejectsAnExampleWithCollidingPaths(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "one.txt"), "constant")
	put(t, filepath.Join(project, "two.txt"), "constant")
	err := runCLI("template", "extract", "templates/modules/demo", "one.txt", "two.txt",
		"-d", project, "--name", "one", "--example", "two")
	if err == nil || !strings.Contains(err.Error(), "duplicate template output") {
		t.Fatalf("expected a collision even though the contents match: %v", err)
	}
}

func TestAddPreviewDoesNotWrite(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "templates/modules/pricing/__name__.txt.tmpl"), "{{.Name}}")
	cmd := NewRootCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"add", "module", "pricing", "lib/tax", "-d", project, "--dry-run"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "tax.txt") || !strings.Contains(out.String(), "templates/modules/pricing") {
		t.Fatalf("missing selected template or file in preview: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(project, "lib")); !os.IsNotExist(err) {
		t.Fatalf("preview created directories: %v", err)
	}
	// Existing, customized files do not require the original rendering inputs.
	put(t, filepath.Join(project, "lib/tax/tax.txt"), "local change")
	put(t, filepath.Join(project, "templates/modules/pricing/__name__.txt.tmpl"), "{{.Data.unavailable}}")
	put(t, filepath.Join(project, "templates/modules/pricing/__name___test.txt.tmpl"), "test {{.Name}}")
	out.Reset()
	cmd.SetArgs([]string{"add", "module", "pricing", "lib/tax", "-d", project, "--dry-run", "--add-missing"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keep ") || !strings.Contains(out.String(), "would create ") || !strings.Contains(out.String(), "tax_test.txt") {
		t.Fatalf("incomplete preview: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(project, "lib/tax/tax_test.txt")); !os.IsNotExist(err) {
		t.Fatalf("preview added a file: %v", err)
	}
	wantFile(t, filepath.Join(project, "lib/tax/tax.txt"), "local change")
}
