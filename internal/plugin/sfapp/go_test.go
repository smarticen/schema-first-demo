package sfapp

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoBindingsIncludeLocalImportsOnly(t *testing.T) {
	const module = "example.org/project"
	file := func(name, pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{Name: proto.String(name), Options: &descriptorpb.FileOptions{GoPackage: proto.String(pkg)}}
	}
	api := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		file("option.proto", module+"/api;api"),
		file("sf/arch/v2/arch.proto", module+"/api/sf/arch/v2;sfarchv2"),
		file("other.proto", module+"/apiutils"),
		file("errors/errors.proto", "github.com/go-kratos/kratos/v3/errors"),
		file("entry.proto", module+"/api;api"),
	}}
	inputs := []string{"entry.proto"}
	roots := goBindingInputs(module, api, inputs)
	if !slices.Equal(roots, []string{"entry.proto", "option.proto", "sf/arch/v2/arch.proto"}) {
		t.Fatalf("wrong Go bindings: %v", roots)
	}
}

func TestGoLayoutFollowsStoragePlan(t *testing.T) {
	for _, db := range []string{"none", "sqlite"} {
		t.Run(db, func(t *testing.T) {
			root := t.TempDir()
			cfg := Config{Name: "demo", Target: "go", GoModule: "example.org/demo", DB: db}
			var resources []*codegen.ResourceSpec
			if db == "sqlite" {
				resources = []*codegen.ResourceSpec{{Name: "note"}}
			}
			if err := renderGoLayout(root, cfg, resources, SQLCLayout{}); err != nil {
				t.Fatal(err)
			}
			read := func(name string) []byte {
				t.Helper()
				body, err := os.ReadFile(filepath.Join(root, name))
				if err != nil {
					t.Fatal(err)
				}
				return body
			}
			if !bytes.Contains(read("go.mod"), []byte("module example.org/demo")) ||
				!bytes.Contains(read("proto/conf/conf.proto"), []byte("example.org/demo/internal/conf")) {
				t.Fatal("module paths do not agree")
			}
			config := read("configs/config.yaml")
			for _, key := range []string{"HTTP_TIMEOUT", "GRPC_TIMEOUT"} {
				if !bytes.Contains(config, []byte("${"+key+":5s}")) {
					t.Errorf("missing overridable %s with default", key)
				}
			}
			sql := db == "sqlite"
			if bytes.Contains(read("cmd/server/wire.go"), []byte("internal/data")) != sql ||
				bytes.Contains(read("internal/server/hooks.go"), []byte("resourceAuth")) != sql ||
				bytes.Contains(read("configs/config.yaml"), []byte("database:")) != sql {
				t.Fatal("unexpected SQL or authentication configuration")
			}
			absent := []string{"sf.yaml", ".sf", "buf.gen.yaml", "web"}
			if !sql {
				absent = append(absent, "internal/data")
			}
			for _, name := range absent {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Errorf("unexpected output %s", name)
				}
			}
		})
	}
}

func TestInitialMigrationIsSQLCInput(t *testing.T) {
	if _, err := exec.LookPath("atlas"); err != nil {
		t.Skip("requires Atlas")
	}
	field, _ := codegen.NewResourceField("title", "string")
	resources := []*codegen.ResourceSpec{{
		Name: "note", Type: "Note", Table: "notes", Starter: true, SoftDelete: true,
		Fields: []codegen.ResourceField{field},
	}}
	for _, db := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(db, func(t *testing.T) {
			root := t.TempDir()
			if err := renderMigrations(root, db, "", resources); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, "internal/data/sql")
			if err := runGoTool(dir, "atlas", "migrate", "validate", "--dir", "file://migrations"); err != nil {
				t.Fatal(err)
			}
			ddl, err := os.ReadFile(filepath.Join(dir, "migrations/001_create_resources.sql"))
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := os.ReadFile(filepath.Join(dir, "snapshot/schema.sql"))
			if err != nil || !bytes.Contains(ddl, []byte("CREATE TABLE")) || !bytes.Equal(ddl, snapshot) {
				t.Fatalf("migration and snapshot diverged: %v", err)
			}
		})
	}
}
