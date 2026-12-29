package cli

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/modelproof"
)

func TestApplicationSourceLayout(t *testing.T) {
	for _, target := range []string{targetGo, targetFullStack, targetTypeScript} {
		t.Run(target, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "inventory")
			if err := NewWithOptions(NewOptions{TargetDir: root, Target: target, Resource: "item"}); err != nil {
				t.Fatal(err)
			}
			if isSchemaOnlyDir(root) {
				t.Fatal("misclassified a standalone app")
			}
			if err := AddResource(root, "book", "title:string", true); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{"api/book/v1/book.proto", "api/item/v1/item.proto", "third_party/errors/errors.proto", "third_party/sf/v1/options.proto", "third_party/sf/arch/v2/arch.proto"} {
				if !fileExists(filepath.Join(root, "proto", file)) {
					t.Errorf("missing proto/%s", file)
				}
			}
			if fileExists(filepath.Join(root, "proto/conf/conf.proto")) != (target != targetTypeScript) {
				t.Fatal("unexpected configuration module")
			}
			if err := fs.WalkDir(os.DirFS(root), ".", func(path string, e fs.DirEntry, err error) error {
				if err == nil && strings.HasSuffix(path, ".proto") && !strings.HasPrefix(path, "proto/") {
					t.Errorf("source outside proto tree: %s", path)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			putFixture(t, root, "api/book/v1/book.pb.go", "package v1")
			if _, err := LoadConfig(root); err != nil {
				t.Fatal(err)
			}
			path := putFixture(t, root, "api/old/v1/old.proto", "user edit")
			if _, err := LoadConfig(root); err == nil || !strings.Contains(err.Error(), "mixed protobuf layouts") {
				t.Fatalf("missed mixed schema: %v", err)
			}
			if fixtureContent(t, path) != "user edit" {
				t.Fatal("changed a conflicting source")
			}
		})
	}
}

func TestLegacyBufWorkspace(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires Buf")
	}
	for _, target := range []string{targetTypeScript, targetGo} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			putFixture(t, dir, "api/x/v1/command.proto", "syntax = \"proto3\"; package x.v1; message Input {}")
			cfg := &ProjectConfig{Name: "demo", GoModule: "example.com/demo", DB: dbNone, Target: target}
			if target == targetGo {
				if err := BootstrapSkeleton(dir, cfg); err != nil {
					t.Fatal(err)
				}
				putFixture(t, dir, "internal/conf/conf.proto", "syntax = \"proto3\"; package kratos.api; message Bootstrap {}")
			}
			if err := prepareAPIWorkspace(dir, cfg.GoModule); err != nil {
				t.Fatal(err)
			}
			if _, err := compileDescriptors(dir, buildToolEnv(), filepath.Join(dir, "api.binpb")); err != nil {
				t.Fatal(err)
			}
			if dirExists(filepath.Join(dir, "proto")) {
				t.Fatal("mixed legacy and current sources")
			}
			if !fileExists(filepath.Join(dir, "third_party/sf/arch/v2/arch.proto")) {
				t.Fatal("missing legacy imports")
			}
		})
	}
}

func TestSchemaBreakingAndAccess(t *testing.T) {
	for _, name := range []string{"buf", "git"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("requires %s", name)
		}
	}
	root := t.TempDir()
	app := filepath.Join(root, "account")
	putFixture(t, app, "sf.yaml", "name: account\ntarget: typescript\n")
	const file = "stock/v1/stock.proto"
	api := fixtureContent(t, "../../proto/testdata/stock/v1/stock.proto")
	api = strings.Replace(api, "package stock.v1;", `package stock.v1;
import "shared/v1/price.proto";`, 1)
	api = strings.Replace(api, "message Stock {", "message Stock { shared.v1.Price price = 3;", 1)
	putFixture(t, app, "third_party/shared/v1/price.proto", `syntax = "proto3"; package shared.v1; message Price {}`)
	putFixture(t, app, "schema/api/"+file, api)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v %s", args, err, log)
		}
	}
	git("init", "-q")
	git("add", "account")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "baseline")
	if err := os.Rename(filepath.Join(app, "schema"), filepath.Join(app, "proto")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(app, "third_party"), filepath.Join(app, "proto/third_party")); err != nil {
		t.Fatal(err)
	}
	if err := lintProject(app, true, false); err != nil {
		t.Fatalf("source move misdetected as an API break: %v", err)
	}
	err := lintProject(app, false, true)
	if err == nil || !strings.Contains(err.Error(), "MISSING_EXPLICIT_AUTH") || !strings.Contains(err.Error(), "WatchStock") || strings.Contains(err.Error(), "Snapshot") {
		t.Fatalf("unexpected public policy diagnostics: %v", err)
	}
	putFixture(t, app, "proto/api/"+file, strings.Replace(api, "int64 quantity = 2;", "", 1))
	if err := lintProject(app, true, false); err == nil || !strings.Contains(err.Error(), "breaking") {
		t.Fatalf("ignored a removed field: %v", err)
	}
	if err := lintProject(app, false, false); err != nil {
		t.Fatalf("unexpected default lint failure: %v", err)
	}
	if fileExists(filepath.Join(app, "buf.yaml")) || dirExists(filepath.Join(app, ".sf")) {
		t.Fatal("altered model while linting")
	}
}

func TestProofFromStandaloneModel(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Lean and Buf")
	}
	for _, tool := range []string{"buf", "lake"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires " + tool)
		}
	}
	root := t.TempDir()
	var first []byte
	for _, target := range []string{targetGo, targetTypeScript} {
		dir := filepath.Join(root, target)
		if err := NewWithOptions(NewOptions{TargetDir: dir, Name: "compute", Target: target, SchemaOnly: true}); err != nil {
			t.Fatal(err)
		}
		add := newAddPipelineCmd()
		add.SetArgs([]string{"--dir", dir, "frames", "--stages", "decode:2,gray:4,collect:1", "--capacity", "32"})
		if err := add.Execute(); err != nil {
			t.Fatal(err)
		}
		snapshot, lang, err := proofSnapshot(dir, "", "")
		if err != nil {
			t.Fatal(err)
		}
		proof, err := modelproof.GenerateForSnapshot(snapshot.set, snapshot.bytes, lang, apiInputs(dir))
		if err != nil {
			t.Fatal(err)
		}
		if len(proof.Pipelines) != 1 || proof.Pipelines[0].Budget != 103 {
			t.Fatalf("unexpected proof scope %+v", proof.Pipelines)
		}
		// The two inputs have different language defaults and file fingerprints.
		terms := proof.Source[bytes.Index(proof.Source, []byte("import SfCore")):]
		language := map[string]string{targetGo: "1", targetTypeScript: "4"}[target]
		// This fixture deploys all three stages together. Check the target
		// in both the reader and its deployment slice before comparing the
		// remaining terms, including the complete graph and its links.
		for _, decl := range []string{
			"def language : Nat := " + language,
			`def units : List Deployment.Slice := [⟨"monolith",` + language + `,[0, 1, 2],[],[]⟩]`,
		} {
			line := []byte(decl + "\n")
			if bytes.Count(terms, line) != 1 {
				t.Fatalf("%s: expected exactly one declaration %q", target, decl)
			}
			terms = bytes.Replace(terms, line, nil, 1)
		}
		// SourceCodeInfo differs with the generated language defaults.
		// Compare all semantic terms. Each complete source is checked
		// separately by the kernel and by the independent reader.
		start := bytes.Index(terms, []byte("def rawInput :"))
		end := bytes.Index(terms, []byte("def roots :"))
		if start < 0 || end <= start {
			t.Fatal("missing snapshot or file selection")
		}
		terms = bytes.Join([][]byte{terms[:start], terms[end:]}, nil)
		if first == nil {
			first = terms
		} else if !bytes.Equal(first, terms) {
			t.Fatal("backends disagree about the same graph")
		}
		if target == targetTypeScript {
			out := filepath.Join(root, "Application.lean")
			cmd := newProveCmd()
			archive := filepath.Join(root, "archive")
			cmd.SetArgs([]string{"--dir", dir, "--require-pipeline", "--out", out, "--evidence-out", archive})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if fixtureContent(t, filepath.Join(archive, "Application.lean")) != fixtureContent(t, out) ||
				!strings.Contains(fixtureContent(t, filepath.Join(archive, "Obligations.lean")), "Checked original Protobuf bytes and 0 raw probe report(s).") {
				t.Fatal("incorrect standalone evidence")
			}
			for _, name := range []string{"go.json", "node.json", "client.json", ".lake"} {
				if _, err := os.Stat(filepath.Join(archive, name)); !os.IsNotExist(err) {
					t.Fatalf("unexpected exported %s", name)
				}
			}
			if fixtureContent(t, out) != string(proof.Source) {
				t.Fatal("published terms differ from checked terms")
			}
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 2 {
			t.Fatalf("source model polluted: %v %v", files, err)
		}
		cfg, err := LoadConfig(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := materializeSchemaDir(dir, filepath.Join(dir, "proto", "tmp"), cfg); err == nil {
			t.Fatal("output would overwrite sources")
		}
	}
	handwritten := putFixture(t, root, "Manual.lean", "theorem keep : True := trivial\n")
	if err := saveProof(handwritten, first); err == nil || !strings.Contains(fixtureContent(t, handwritten), "theorem keep") {
		t.Fatal("replaced a user proof")
	}
}

func TestPluginOutputWithOnlyConfigurationContract(t *testing.T) {
	root := t.TempDir()
	putFixture(t, root, "proto/conf/conf.proto", "syntax = \"proto3\";")
	putFixture(t, root, "api/book/v1/book.pb.go", "package book")
	if protoPaths(root) != standardProto {
		t.Fatal("generated Go bindings are not legacy API inputs")
	}
	if err := checkProtoLayout(root); err != nil {
		t.Fatal(err)
	}
	putFixture(t, root, "api/book/v1/book.proto", "syntax = \"proto3\";")
	if err := checkProtoLayout(root); err == nil {
		t.Fatal("expected a mixed layout conflict")
	}
}
