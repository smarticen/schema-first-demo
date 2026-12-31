package codegen

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"schema-first-demo/gen/go/sf/arch/v2"
)

// StorageSignature records how to interpret SQLite values. In particular a
// negative INTEGER has different meanings for an int64 and a uint64 column.
func (r ResourceSpec) StorageSignature() string {
	fields := make([]string, len(r.Fields))
	for i, f := range r.Fields {
		fields[i] = f.Name + ":" + f.Kind
		// Swapping two equal-typed columns leaves both the type list and
		// SQLite shape unchanged. Bind aliases without changing default keys.
		if f.Column != nil && f.Column.ColumnName != "" && f.Column.ColumnName != f.Name {
			fields[i] += "@" + f.Column.ColumnName
		}
		if ref := f.Reference; ref != nil {
			fields[i] += fmt.Sprintf("->%s:%s:%s:required=%t", ref.Name, ref.Table, ref.Type, f.Required)
			if f.Column != nil && f.Column.Unique {
				fields[i] += ":active_unique"
			}
		}
	}
	if len(r.UniqueTogether) > 0 {
		fields = append(fields, "@active_unique_together:"+strings.Join(r.UniqueTogether, ","))
	}
	slices.Sort(fields)
	signature, _ := json.Marshal(fields)
	return string(signature)
}

func (ResourceSpec) StorageCatalog() string {
	return `CREATE TABLE IF NOT EXISTS __sf_resource_types (
  table_name TEXT NOT NULL PRIMARY KEY,
  field_types TEXT NOT NULL
);`
}

// Only reviewed migrations or the initial creation of a new table may
// register a type signature. An existing signature is never overwritten.
func (r ResourceSpec) StorageRegistration() string {
	return fmt.Sprintf(`INSERT INTO __sf_resource_types (table_name, field_types)
VALUES (%s, %s);`, sqliteString(r.Table), sqliteString(r.StorageSignature()))
}

// StorageColumnCheck is shared by Atlas replay and both startup checks.
// Composite indexes support prefix lookups but cannot guarantee uniqueness
// on just their first column. A partial index cannot cover all records.
func (ResourceSpec) StorageColumnCheck() string {
	return `WITH required(tbl, col, lookup, uniq) AS (VALUES (?, ?, ?, ?))
SELECT EXISTS (SELECT 1 FROM pragma_table_info(r.tbl) c WHERE c.name = r.col)
  AND (NOT (r.lookup OR r.uniq) OR EXISTS (
    SELECT 1 FROM pragma_index_list(r.tbl) i JOIN pragma_index_info(i.name) k
    WHERE i.partial = 0 AND k.seqno = 0 AND k.name = r.col
      AND (NOT r.uniq OR (i."unique" AND (SELECT count(*) FROM pragma_index_info(i.name)) = 1))
  )) AS valid FROM required r`
}

// ValidateCRUDColumns checks portable bindings before choosing a dialect.
// Custom types require storage conversions supplied by the application.
func (r ResourceSpec) ValidateCRUDColumns() error {
	if !ValidModelName(r.Table) {
		return fmt.Errorf("invalid CRUD table %q", r.Table)
	}
	used := map[string]bool{"id": true, "created_at": true, "updated_at": true, "status": r.SoftDelete}
	for _, field := range r.Fields {
		c := field.Column
		if c == nil || !ValidModelName(c.ColumnName) || used[c.ColumnName] {
			return fmt.Errorf("invalid or duplicate CRUD column for %s.%s", r.Table, field.Name)
		}
		used[c.ColumnName] = true
		if c.SQLType != "" {
			return fmt.Errorf("custom sql_type for %s.%s requires explicit storage", r.Table, field.Name)
		}
		if ref := field.Reference; ref != nil && (!ValidModelName(ref.Table) || field.Kind != "string" || !r.SoftDelete) {
			return fmt.Errorf("invalid CRUD reference for %s.%s", r.Table, field.Name)
		}
	}
	return nil
}

func (r ResourceSpec) InitialSQLiteMigration(override string) ([]byte, error) {
	if strings.HasPrefix(r.Table, "sqlite_") {
		return nil, fmt.Errorf("invalid SQLite table %q", r.Table)
	}
	if err := r.ValidateCRUDColumns(); err != nil {
		return nil, err
	}
	return RenderTemplate(override, "sql/resource_migration.sql.tmpl", r)
}

func (s *ServiceModel) HasUniqueField() bool {
	return slices.ContainsFunc(s.DomainFields(), func(f *FieldModel) bool { return f.Unique })
}

// StarterStorage projects the migration and type catalog from the same fields
// used by the SQL queries. Unmarked services keep application-owned schemas.
func (p *ProjectModel) StarterStorage() ([]*ResourceSpec, error) {
	if (p.DB != "sqlite" && p.DB != "postgres" && p.DB != "mysql") || p.Arch == nil {
		return nil, nil
	}
	resources, err := StarterResources(p.Arch, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
	if err != nil || len(resources) == 0 {
		return nil, err
	}
	services := make(map[string]*ServiceModel, len(p.Services))
	for _, svc := range p.Services {
		services[svc.FullName] = svc
	}
	for _, resource := range resources {
		name := resource.FullName
		svc := services[name]
		if svc == nil || !svc.IsCRUD || svc.TableName != resource.Table || svc.HasSoftDelete != resource.SoftDelete {
			return nil, fmt.Errorf("%s: sf.starter=crud requires a matching CRUD table", name)
		}
		// Guard the sqlc projection against a change in the shared binding.
		columns := svc.DomainFields()
		if len(columns) != len(resource.Fields) {
			return nil, fmt.Errorf("%s: different numbers of CRUD and storage fields", name)
		}
		for i, col := range columns {
			field := resource.Fields[i]
			if col.ProtoName != field.Name || col.ColumnName != field.Column.ColumnName || col.Kind != field.Column.Kind {
				return nil, fmt.Errorf("%s.%s: inconsistent SQL column binding", name, field.Name)
			}
		}
	}
	return resources, nil
}
