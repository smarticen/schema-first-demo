package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schema-first-demo/internal/plugin/sftopology"
)

func TestBlankProject(t *testing.T) {
	for _, tc := range []struct {
		name, target, db string
		flags            []string
	}{
		{"default", targetGo, "", nil},
		{"schema-only", targetGo, "", []string{"--schema-only"}},
		{"fullstack", targetFullStack, "", []string{"--target", "fullstack"}},
		{"typescript", targetTypeScript, "", []string{"--target", "typescript"}},
		{"sqlite", targetGo, "sqlite", []string{"--db", "sqlite"}},
		{"postgres", targetTypeScript, "postgres", []string{"--target", "typescript", "--db", "postgres"}},
		{"none", targetGo, dbNone, []string{"--db", "none"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "project")
			cmd := newNewCmd()
			cmd.SetArgs(append([]string{dir}, tc.flags...))
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var paths []string
			if err := fs.WalkDir(os.DirFS(dir), ".", func(path string, _ fs.DirEntry, err error) error {
				paths = append(paths, path)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(paths, []string{".", "proto", "proto/api", "sf.yaml"}) {
				t.Fatalf("unexpected blank project contents: %v", paths)
			}
			cfg, err := LoadConfig(dir)
			if err != nil || cfg.Target != tc.target || !isSchemaOnlyDir(dir) {
				t.Fatalf("expected a %s model, got %+v (%v)", tc.target, cfg, err)
			}
			out := filepath.Join(t.TempDir(), "missing")
			for _, build := range []func() error{
				func() error { return GenerateTo(dir, out) },
				func() error { return VerifyTo(dir, out, false) },
			} {
				if err := build(); err == nil || !strings.Contains(err.Error(), "proto/model/ or proto/api/") {
					t.Fatalf("missing input should explain where to add a contract: %v", err)
				}
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Fatalf("empty input created an application: %v", err)
				}
			}
			raw := fixtureContent(t, filepath.Join(dir, "sf.yaml"))
			if strings.Contains(raw, "db:") != (tc.db != "") || (tc.db != "" && cfg.DB != tc.db) {
				t.Fatalf("unexpected database selection in %s", raw)
			}
		})
	}
}

func TestBlankProjectAfterCheckout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := New(dir, "app", "example.org/app", ""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"proto/api", "proto"} {
		if err := os.Remove(filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
	}
	if !isSchemaOnlyDir(dir) {
		t.Fatal("Git checkout lost the project's model layout")
	}
	cmd := newAddPipelineCmd()
	cmd.SetArgs([]string{"--dir", dir, "flow"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(dir, "proto/api/flow/v1/flow.proto")) || !isSchemaOnlyDir(dir) {
		t.Fatal("sf add failed to restore the model's API root")
	}
}

func TestPipelineDocsSeparateExecutionAndDependencies(t *testing.T) {
	g := &sftopology.Graph{
		TopologicalOrder: []string{"Compute", "Inspect", "Repo", "App"},
		Edges: []sftopology.Edge{
			{Kind: "channel", From: "Inspect", To: "Compute"},
			{Kind: "depends_on", From: "Repo", To: "db:articles"},
		},
		Pipelines: []sftopology.Pipeline{{Entry: "Inspect", Stages: []sftopology.Stage{
			{Service: "Inspect", Parallelism: 2, Capacity: 64},
			{Service: "Compute", Parallelism: 4, Capacity: 32},
		}}},
	}
	ref := &reference{Graph: g}
	for _, doc := range []string{ref.topologyMarkdown(), ref.architectureMDX("architecture")} {
		if !strings.Contains(doc, "本地流水线") || strings.Contains(doc, "服务依赖顺序") {
			t.Fatalf("invented ordering for non-RPC cells: %s", doc)
		}
	}
	g.Edges = append(g.Edges, sftopology.Edge{Kind: "depends_on", From: "App", To: "Repo"})
	if order := strings.Join(ref.dependencyOrder(), ","); order != "Repo,App" {
		t.Fatalf("service dependency order: %s", order)
	}
}

func TestEmptyModelAndPipeline(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "flow")
	if err := NewWithOptions(NewOptions{TargetDir: dir, Target: targetGo, SchemaOnly: true}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil || cfg.DB != dbNone || !isSchemaOnlyDir(dir) {
		t.Fatal(cfg, err)
	}
	add := func(name, stages, capacity string) error {
		cmd := newAddPipelineCmd()
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{"--dir", dir, name, "--stages", stages, "--capacity", capacity})
		return cmd.Execute()
	}
	for _, args := range [][3]string{
		{"../bad", "a,b", "2"}, {"sf", "a,b", "2"}, {"demo", "inspect", "2"},
		{"demo", "run:0,end", "1"}, {"demo", "test:2,test", "3"}, {"demo", "in,bad/dir", "1"},
		{"demo", "a,b", "0"}, {"demo", "a,b", "2147483648"}, {"demo", "run:2147483648,end", "2"},
	} {
		if err := add(args[0], args[1], args[2]); err == nil {
			t.Errorf("accepted invalid pipeline %v", args)
		}
	}
	if err := add("frames", "decode:2,gray:4,collect", "12"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "proto/api/frames/v1/frames.proto")
	body := fixtureContent(t, path)
	if strings.Count(body, "COMPOSITION_COMBINATOR_PIPELINE") != 3 || strings.Count(body, "capacity: 12") != 3 ||
		!strings.Contains(body, "FramesGrayService") || !strings.Contains(body, "parallelism: 4") || strings.Contains(body, "TARGET_LANGUAGE_") {
		t.Fatal(body)
	}
	if err := add("frames", "source,sink", "4"); err == nil || fixtureContent(t, path) != body {
		t.Fatal("overwrote the existing pipeline")
	}
	putFixture(t, dir, "schema/templates/pipeline.proto.tmpl", "{{.Type}} {{range .Stages}}{{.Name}}/{{.Workers}} {{end}}")
	if err := add("custom", "inspect,compute:3", "16"); err != nil {
		t.Fatal(err)
	}
	if got := fixtureContent(t, filepath.Join(dir, "proto/api/custom/v1/custom.proto")); got != "Custom inspect/1 compute/3 " {
		t.Fatal(got)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 3 || files[0].Name() != "proto" || files[1].Name() != "schema" || files[2].Name() != "sf.yaml" {
		t.Fatalf("polluted schema-only project: %v %v", files, err)
	}
}

func TestResourceModelAndRejectedOptions(t *testing.T) {
	for _, opt := range []NewOptions{
		{Fields: "title:string"}, {Resource: "article", DB: "unknown"},
		{Resource: "article", DB: "none", SchemaOnly: true}, {Resource: "sf"}, {Resource: "sqlite_map"},
		{Resource: "update_mask"}, {Resource: "../oops"}, {Resource: "article", Fields: "status:string"},
		{Resource: "article", Fields: "photo:binary"}, {Resource: "sample", Fields: "a:string,a:bool"},
		{Resource: "article", Fields: ","}, {SchemaOnly: true, Repo: "unused"},
	} {
		opt.TargetDir = filepath.Join(t.TempDir(), "sample")
		if err := NewWithOptions(opt); err == nil {
			t.Errorf("accepted %+v", opt)
		}
		if _, err := os.Stat(opt.TargetDir); !os.IsNotExist(err) {
			t.Fatalf("published partial output for %+v", opt)
		}
	}
	dir := filepath.Join(t.TempDir(), "notes")
	if err := NewWithOptions(NewOptions{TargetDir: dir, Target: targetTypeScript, Resource: "story", SchemaOnly: true}); err != nil {
		t.Fatal(err)
	}
	body := fixtureContent(t, filepath.Join(dir, "proto/api/story/v1/story.proto"))
	for _, expected := range []string{"sf.starter", "ListStories", "string title", "string content"} {
		if !strings.Contains(body, expected) {
			t.Errorf("missing %q", expected)
		}
	}
	if strings.Contains(body, "go_package") || strings.Contains(body, "TARGET_LANGUAGE_") || dirExists(filepath.Join(dir, "web")) || dirExists(filepath.Join(dir, "schema/sql")) {
		t.Error("unexpected layout, SQL or explicit deployment in portable TypeScript model")
	}
}

func TestNoStorageCannotActivateManagedCRUD(t *testing.T) {
	root := filepath.Join(t.TempDir(), "notes")
	if err := NewWithOptions(NewOptions{TargetDir: root, Target: targetTypeScript, Resource: "story", SchemaOnly: true}); err != nil {
		t.Fatal(err)
	}
	putFixture(t, root, "sf.yaml", "name: notes\ngo_module: example.com/notes\ndb: none\n")
	for _, target := range []string{targetGo, targetFullStack, targetTypeScript} {
		t.Run(target, func(t *testing.T) {
			err := lintTarget(root, target, "", false, false)
			want := "db:stories"
			if target == targetTypeScript {
				want = "Node CRUD"
			}
			if err == nil || !strings.Contains(err.Error(), "db: none") || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected a storage conflict before generating: %v", err)
			}
		})
	}
}

func TestFirstMigrationNeedsImplicitOrSQLiteStorage(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Atlas")
	}
	for _, db := range []string{"", dbNone} {
		dir := filepath.Join(t.TempDir(), "start")
		if err := NewWithOptions(NewOptions{TargetDir: dir, SchemaOnly: true, DB: db}); err != nil {
			t.Fatal(err)
		}
		err := addResource(dir, "book", "title:string", true, true)
		if db == dbNone {
			if err == nil || dirExists(filepath.Join(dir, "schema/sql")) {
				t.Error("changed explicit db: none")
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadConfig(dir)
			if err != nil || cfg.DB != "sqlite" {
				t.Fatal(cfg, err)
			}
		}
	}
}
