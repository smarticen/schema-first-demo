package cli

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
			for _, file := range []string{"api/book/v1/book.proto", "api/item/v1/item.proto", "third_party/errors/errors.proto", "third_party/sf/arch/v2/arch.proto"} {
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
		})
	}
}

func TestEmptyApplicationPreservesOutput(t *testing.T) {
	source, out := t.TempDir(), t.TempDir()
	putFixture(t, source, "sf.yaml", "name: inventory\ntarget: typescript\n")
	const file = "proto/api/echo/v1/echo.proto"
	input := putFixture(t, source, file, rawService)
	if err := syncModelInputs(source, out); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(input); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"proto/conf", "proto/third_party", "proto/events", "src", "out", "node_modules"} {
		putFixture(t, source, dir+"/example.proto", rawService)
	}
	if err := GenerateTo(source, out); err == nil || !strings.Contains(err.Error(), "empty model") {
		t.Fatalf("expected empty model error: %v", err)
	}
	if fixtureContent(t, filepath.Join(out, file)) != rawService {
		t.Fatal("removed output for an empty model")
	}
}

func TestEmptyCRUDModelPreservesStandaloneAPI(t *testing.T) {
	stage, app := t.TempDir(), t.TempDir()
	const file = "echo/v1/echo.proto"
	putFixture(t, stage, file, rawService)
	if err := syncProtoTree(stage, app, standardProto.api, crudContracts); err != nil {
		t.Fatal(err)
	}
	if err := expandCRUDModels(app, &ProjectConfig{}, nil); err == nil || !strings.Contains(err.Error(), "empty model") {
		t.Fatalf("expected empty model error: %v", err)
	}
	path := filepath.Join(apiRoot(app), file)
	if fixtureContent(t, path) != rawService {
		t.Fatal("deleted the last generated contract")
	}
	putFixture(t, app, "proto/api/local/v1/keep.proto", "message Handwritten {}")
	if err := expandCRUDModels(app, &ProjectConfig{}, nil); err != nil || fileExists(path) {
		t.Fatalf("did not prune a removed model alongside a handwritten API: %v", err)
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
	putFixture(t, app, "proto/third_party/shared/v1/price.proto", `syntax = "proto3"; package shared.v1; message Price {}`)
	putFixture(t, app, "proto/api/"+file, api)
	// A separate plugin owns this input. Neither Buf baseline nor API
	// generation may follow it as an application contract.
	if err := os.MkdirAll(filepath.Join(app, "proto/events"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("external", filepath.Join(app, "proto/events/other.proto")); err != nil {
		t.Fatal(err)
	}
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
	if err := lintProject(app, true, false); err != nil {
		t.Fatalf("unchanged model with a shared import failed: %v", err)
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
