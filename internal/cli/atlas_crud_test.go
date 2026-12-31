package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

func TestServerCRUDConfig(t *testing.T) {
	for _, db := range []string{"mysql", "postgres"} {
		for _, target := range []string{targetGo, targetFullStack, targetTypeScript} {
			t.Run(db+"/"+target, func(t *testing.T) {
				model := filepath.Join(t.TempDir(), "library")
				if err := NewWithOptions(NewOptions{TargetDir: model, DB: db, Resource: "book", Target: target, SchemaOnly: true}); err != nil {
					t.Fatal(err)
				}
				if dirExists(migrationDir(model)) {
					t.Fatal("created SQLite history in server source")
				}
				cfg, err := LoadConfig(model)
				if err != nil || cfg.DB != db {
					t.Fatalf("lost db %v %v", cfg, err)
				}
				if err = addResource(model, "author", "name:string", true, true); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(fixtureContent(t, filepath.Join(model, "proto/api/author/v1/author.proto")), "sf.starter") {
					t.Fatal("added API is not managed")
				}
				app := t.TempDir()
				if err = materializeSchemaDir(model, app, cfg); err != nil {
					t.Fatal(err)
				}
				got, err := LoadConfig(app)
				if err != nil || got.DB != db {
					t.Fatalf("lost database %v %v", got, err)
				}
				fds, err := buildAPIDescriptors(app, buildToolEnv())
				if err != nil {
					t.Fatal(err)
				}
				plan, err := prepareApplication(app, got, fds)
				if err != nil {
					t.Fatal(err)
				}
				if len(plan.Storage) != 2 {
					t.Fatalf("expected both CRUD resources, got %d", len(plan.Storage))
				}
				initial := migration.Project(db, plan.Storage)
				if _, err := migration.Evolve(migration.Model{Driver: db}, &initial, plan.Storage); err != nil {
					t.Fatalf("invalid starter storage: %v", err)
				}
				if _, err = loadBuildConfig(app, "", db); err == nil {
					t.Fatal("accepted overriding an existing application's driver")
				}
				cfg.DB = "sqlite"
				if err = materializeSchemaDir(model, app, cfg); err == nil || !strings.Contains(err.Error(), "different --out") {
					t.Fatalf("accepted switch: %v", err)
				}
			})
		}
	}
}

func TestServerHistoryRequiresResourceAndFieldIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, model, want string
	}{
		{"no driver", `{"tables":{}}`, "invalid"},
		{"no resource identity", `{"driver":"mysql","tables":{"jobs":{"quantity":{"kind":"uint64","column":"quantity","number":7}}}}`, "resource identity"},
		{"no field number", `{"driver":"mysql","resources":{"jobs":"test.example/Job"},"tables":{"jobs":{"quantity":{"kind":"uint64","column":"quantity"}}}}`, "field number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			manifest := filepath.Join(filepath.Dir(migrationDir(root)), "crud-model.json")
			writeDraftFixture(t, manifest, tc.model)
			field, _ := codegen.NewResourceField("quantity", "uint64")
			field.Number = 7
			resources := []*resourceSpec{{Table: "jobs", ResourceType: "test.example/Job", SoftDelete: true, Fields: []resourceField{field}}}
			for _, preview := range []bool{false, true} {
				_, _, err := planServerHistory(root, &ProjectConfig{DB: "mysql"}, resources, !preview, preview)
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "crud-model.json") {
					t.Fatalf("expected model rejection before Atlas (preview=%v): %v", preview, err)
				}
				if fixtureContent(t, manifest) != tc.model {
					t.Fatal("rewrote the stored model")
				}
			}
		})
	}
}

func TestServerHistoryRefusesCorruption(t *testing.T) {
	for _, tc := range []string{"missing migrations", "missing checksum", "different checksum", "broken manifest"} {
		t.Run(tc, func(t *testing.T) {
			root := t.TempDir()
			dir := migrationDir(root)
			manifest := filepath.Join(filepath.Dir(dir), "crud-model.json")
			writeDraftFixture(t, manifest, `{"driver":"postgres","tables":{}}`)
			const initial = "001_create_resources.sql"
			switch tc {
			case "missing checksum":
				writeDraftFixture(t, filepath.Join(dir, initial), "SELECT 1;")
			case "different checksum":
				writeDraftFixture(t, filepath.Join(dir, initial), "SELECT 1;")
				if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
					t.Fatal(err)
				}
				writeDraftFixture(t, filepath.Join(dir, initial), "SELECT 2;")
			case "broken manifest":
				writeDraftFixture(t, manifest, "!")
			}
			files, _ := os.ReadDir(dir)
			old, _ := os.ReadFile(filepath.Join(dir, "atlas.sum"))
			if _, _, err := planServerHistory(root, &ProjectConfig{DB: "postgres"}, []*resourceSpec{{Table: "books", ResourceType: "test.example/Book", SoftDelete: true}}, true, false); err == nil {
				t.Fatal("corrupt history accepted")
			}
			after, _ := os.ReadDir(dir)
			sum, _ := os.ReadFile(filepath.Join(dir, "atlas.sum"))
			if len(files) != len(after) || string(sum) != string(old) {
				t.Fatal("changed broken history")
			}
		})
	}
}

func TestDevelopmentDatabaseMatch(t *testing.T) {
	const pg = "postgres://a@127.0.0.1:5432/demo?sslmode=disable"
	const my = "mysql://admin@localhost:3306/demo"
	for _, tc := range []struct {
		driver, atlas, app string
		node, want         bool
	}{
		{"postgres", pg, pg, false, true},
		{"postgres", pg, pg + "&search_path=other", false, false},
		{"postgres", pg, pg + "&search_path=other", true, false},
		{"postgres", pg, "postgres://worker@localhost:5432/demo", false, false},
		{"mysql", my, "root@tcp(localhost:3306)/demo?parseTime=true", false, true},
		{"mysql", my, "root@tcp(localhost:3306)/prod", false, false},
		{"mysql", my, "root@tcp(localhost:3307)/demo", false, false},
		{"mysql", my, my + "?allowPublicKeyRetrieval=true", true, true},
		{"mysql", my, pg, true, false},
	} {
		if sameDevDatabase(tc.driver, tc.atlas, tc.app, tc.node) != tc.want {
			t.Errorf("connection comparison failed: %+v", tc)
		}
	}
}
