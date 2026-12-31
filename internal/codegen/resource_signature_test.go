package codegen

import (
	"slices"
	"strings"
	"testing"
)

func TestStorageSignatureBindsColumnAliases(t *testing.T) {
	left, _ := NewResourceField("left", "string")
	right, _ := NewResourceField("right", "string")
	r := ResourceSpec{Fields: []ResourceField{left, right}}
	if got := r.StorageSignature(); got != `["left:string","right:string"]` {
		t.Fatalf("default binding changed: %s", got)
	}
	left.Column.ColumnName, right.Column.ColumnName = "right", "left"
	if got := r.StorageSignature(); got != `["left:string@right","right:string@left"]` {
		t.Fatalf("invisible column swap: %s", got)
	}
}

func TestStorageSignatureAndRegistration(t *testing.T) {
	r := ResourceSpec{Table: "entries", Starter: true, SoftDelete: true}
	for name, kind := range map[string]string{"title": "string", "balance": "uint64", "expires_at": "timestamp"} {
		f, ok := NewResourceField(name, kind)
		if !ok {
			t.Fatal(kind)
		}
		r.Fields = append(r.Fields, f)
	}
	const expected = `["balance:uint64","expires_at:timestamp","title:string"]`
	if r.StorageSignature() != expected {
		t.Fatal(r.StorageSignature())
	}
	slices.Reverse(r.Fields)
	if r.StorageSignature() != expected {
		t.Fatal("field order changed storage types")
	}
	render := func() string {
		t.Helper()
		b, err := RenderTemplate("", "sql/resource_migration.sql.tmpl", r)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	sql := render()
	if !strings.Contains(sql, r.StorageCatalog()) || !strings.Contains(sql, r.StorageRegistration()) {
		t.Fatal("missing initial SQLite registration")
	}
	r.IfNotExists = true
	if strings.Contains(render(), "__sf_resource_types") {
		t.Fatal("replaying Node DDL would register types without checking the existing table")
	}
	r.Starter, r.IfNotExists = false, false
	if strings.Contains(render(), "__sf_resource_types") {
		t.Fatal("ordinary add resource acquired a starter-only table")
	}
}
