package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddResourceSQLiteMigration(t *testing.T) {
	sf := buildTestSF(t)
	root := t.TempDir()
	read := func(t *testing.T, path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	t.Run("starter", func(t *testing.T) {
		dir := filepath.Join(root, "demo")
		mustRunSF(t, root, sf, "new", dir, "--module", "example.com/demo", "--resource", "item")
		migrations := filepath.Join(dir, "internal/data/sql/migrations")
		history := filepath.Join(migrations, "001_create_items.sql")
		sum := filepath.Join(migrations, "atlas.sum")
		original, checksum := read(t, history), read(t, sum)
		fields := "title:string,published:bool,priority:int32,views:int64,publish_at:timestamp,author_id:string,ratio:float,score:double,quota:uint32,amount:uint64"
		log := mustRunSF(t, dir, sf, "add", "resource", "article", "--fields", fields, "--with-migration")
		drafts, err := filepath.Glob(filepath.Join(migrations, "*_create_articles.sql"))
		if err != nil || len(drafts) != 1 || !strings.Contains(log, "sf migrate hash") {
			t.Fatalf("missing reviewable draft: %v %v\n%s", drafts, err, log)
		}
		if !bytes.Equal(read(t, history), original) || !bytes.Equal(read(t, sum), checksum) {
			t.Fatal("existing SQL history or checksum was changed")
		}
		sql := read(t, drafts[0])
		for _, needle := range []string{`CREATE TABLE "articles"`, `"views" BIGINT`, `"publish_at" TEXT`, "status INTEGER", "created_at TEXT", "updated_at TEXT"} {
			if !bytes.Contains(sql, []byte(needle)) {
				t.Fatalf("draft missing %q:\n%s", needle, sql)
			}
		}
		if _, err := runBin(dir, sf, "migrate", "validate"); err == nil {
			t.Fatal("accepted an unreviewed SQL migration")
		}
		if _, err := runBin(dir, sf, "add", "resource", "article", "--with-migration"); err == nil || !bytes.Equal(read(t, drafts[0]), sql) {
			t.Fatal("duplicate add overwrote the draft")
		}
		mustRunSF(t, dir, sf, "migrate", "hash")
		mustRunSF(t, dir, sf, "migrate", "validate")
		// Enrich the application schema before generating. Exercise both the
		// standard field behaviors and a stricter sf immutable column.
		resource := filepath.Join(dir, "proto/api/article/v1/article.proto")
		source := strings.NewReplacer(
			"author_id = 7 [", "author_id = 7 [(google.api.field_behavior) = IMMUTABLE, ",
			"quota = 10 [", "quota = 10 [(google.api.field_behavior) = OUTPUT_ONLY, ",
			"amount = 11 [(sf.arch.v2.field_contract) = {", "amount = 11 [(sf.arch.v2.field_contract) = { immutable: true,",
		).Replace(string(read(t, resource)))
		if err := os.WriteFile(resource, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
		mustRunSF(t, dir, sf, "generate")
		// Exercise the generated, authenticated HTTP client and handlers against
		// the exact SQLite schema sqlc consumed, including a masked update.
		if err := os.MkdirAll(filepath.Join(dir, "integration"), 0755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"article_test.go", "mask_test.go"} {
			if err := os.WriteFile(filepath.Join(dir, "integration", name), read(t, filepath.Join("testdata/resource", name)), 0644); err != nil {
				t.Fatal(err)
			}
		}
		log = mustRunSF(t, dir, sf, "verify")
		for _, name := range []string{"TestArticleHTTPPersistence", "TestArticleRepoCRUD", "TestArticleUpdateMask", "TestConcurrentArticleUpdates"} {
			if !strings.Contains(log, "PASS: "+name) {
				t.Fatalf("missing %s:\n%s", name, log)
			}
		}
		if !bytes.Equal(read(t, drafts[0]), sql) {
			t.Fatal("verification changed SQL migration")
		}
	})

	t.Run("schemaOnlyHardDelete", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "schema/api"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sf.yaml"), []byte("name: catalog\ngo_module: example.com/catalog\ndb: sqlite\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mustRunSF(t, dir, sf, "add", "resource", "category", "--fields", "group:string,select:int32,order:int64", "--with-migration", "--no-soft-delete")
		drafts, err := filepath.Glob(filepath.Join(dir, "schema/sql/migrations/*_create_categories.sql"))
		if err != nil || len(drafts) != 1 || bytes.Contains(read(t, drafts[0]), []byte("status")) || bytes.Contains(read(t, filepath.Join(dir, "schema/api/category/v1/category.proto")), []byte("CategoryStatus")) {
			t.Fatalf("unexpected hard-delete migration: %v %v", drafts, err)
		}
		mustRunSF(t, dir, sf, "migrate", "hash")
		log := mustRunSF(t, dir, sf, "verify")
		if !strings.Contains(log, "PASS: TestCategoryRepoCRUD") {
			t.Fatalf("hard-delete verification incomplete:\n%s", log)
		}
	})
}
