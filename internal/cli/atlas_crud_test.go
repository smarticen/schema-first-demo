package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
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

func TestServerModelChanges(t *testing.T) {
	num, _ := codegen.NewResourceField("quantity", "uint64")
	key, _ := codegen.NewResourceField("person_id", "string")
	key.Reference = &codegen.ResourceReference{Table: "people"}
	old := &resourceSpec{Table: "jobs", Fields: []resourceField{num, key}}
	prior := modelSchema("mysql", []*resourceSpec{old})
	for _, tc := range []string{"drop", "alias", "same SQL type", "target", "required", "add", "optional link", "extra table"} {
		t.Run(tc, func(t *testing.T) {
			count, ref := num, key
			updated := &resourceSpec{Table: "jobs"}
			resources := []*resourceSpec{updated}
			switch tc {
			case "drop":
				resources = nil
			case "alias":
				count.Column = &codegen.FieldModel{ColumnName: "volume"}
			case "same SQL type":
				count.Kind = "int64"
			case "target":
				ref.Reference = &codegen.ResourceReference{Table: "vendors"}
			case "required":
				ref.Required = true
			case "add":
				f, _ := codegen.NewResourceField("note", "string")
				updated.Fields = append(updated.Fields, f)
			case "optional link":
				f, _ := codegen.NewResourceField("other_id", "string")
				f.Reference = ref.Reference
				updated.Fields = append(updated.Fields, f)
			case "extra table":
				resources = append(resources, &resourceSpec{Table: "items"})
			}
			updated.Fields = append(updated.Fields, ref, count)
			ok := tc == "add" || tc == "optional link" || tc == "extra table"
			if err := modelSchema("mysql", resources).compatibleWith(prior); ok != (err == nil) {
				t.Fatalf("%s: %v", tc, err)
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
			if _, _, err := planServerHistory(root, &ProjectConfig{DB: "postgres"}, []*resourceSpec{{Table: "books", SoftDelete: true}}, true, false); err == nil {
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
