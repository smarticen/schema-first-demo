package codegen

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
)

// ServerSchema renders the complete desired schema for Atlas. No connection,
// project files or migration history are used by the generator.
func ServerSchema(dialect, override string, resources []*ResourceSpec) ([]byte, error) {
	if dialect != "postgres" && dialect != "mysql" {
		return nil, fmt.Errorf("unsupported server dialect %q", dialect)
	}
	if len(resources) == 0 {
		return nil, fmt.Errorf("cannot generate an empty %s CRUD schema", dialect)
	}
	model := serverSchema{Dialect: dialect}
	tables := make(map[string]*ResourceSpec, len(resources))
	targets := make(map[string]bool)
	for _, r := range resources {
		if r == nil {
			return nil, fmt.Errorf("nil %s CRUD resource", dialect)
		}
		if !model.identifier(r.Table) {
			return nil, fmt.Errorf("invalid %s CRUD table %q", dialect, r.Table)
		}
		if tables[r.Table] != nil {
			return nil, fmt.Errorf("duplicate %s CRUD table %q", dialect, r.Table)
		}
		tables[r.Table] = r
		for _, f := range r.Fields {
			if f.Reference != nil {
				targets[f.Reference.Table] = true
			}
		}
	}
	for target := range targets {
		if tables[target] == nil {
			return nil, fmt.Errorf("missing %s CRUD reference target %q", dialect, target)
		}
	}
	for _, r := range resources {
		table, err := model.table(r, targets[r.Table])
		if err != nil {
			return nil, fmt.Errorf("%s table %s: %w", dialect, r.Table, err)
		}
		model.Tables = append(model.Tables, table)
	}
	slices.SortFunc(model.Tables, func(a, b serverTable) int { return strings.Compare(a.Name, b.Name) })
	return RenderTemplate(override, "sql/resource_server.sql.tmpl", model)
}

type serverSchema struct {
	Dialect string
	Tables  []serverTable
}

type serverTable struct {
	Name, StatusCheck, TargetKey string
	Columns                      []serverColumn
	References                   []serverReference
	Indexes                      []serverIndex
}

type serverColumn struct{ Name, Definition string }

type serverIndex struct {
	Name    string
	Columns []string
	Unique  bool
}

type serverReference struct {
	Column, Active, Foreign, Target, Constraint, RequiredCheck string
	Self                                                       bool
}

func (s serverSchema) identifier(name string) bool {
	maxLen := 63
	if s.Dialect == "mysql" {
		maxLen = 64
	}
	return ValidModelName(name) && len(name) <= maxLen
}

func (s serverSchema) quote(name string) string {
	return sqlIdentifier(s.Dialect, name)
}

// A double underscore separates components and cannot occur in model names.
// Keep the semantic prefix intact for the drivers' constraint error mapping.
func (s serverSchema) object(prefix string, parts ...string) string {
	name := "sf_" + prefix + "__" + strings.Join(parts, "__")
	if len(name) > 63 {
		sum := sha256.Sum256([]byte(name))
		name = fmt.Sprintf("%s_%x", name[:46], sum[:8])
	}
	return s.quote(name)
}

func (s serverSchema) table(r *ResourceSpec, target bool) (serverTable, error) {
	t := serverTable{Name: s.quote(r.Table), StatusCheck: s.object("status", r.Table)}
	if !r.SoftDelete {
		return t, fmt.Errorf("server CRUD requires status-based soft deletion")
	}
	if target {
		t.TargetKey = s.object("target", r.Table)
	}
	index := func(name string, unique bool, cols ...string) {
		t.Indexes = append(t.Indexes, serverIndex{Name: name, Unique: unique, Columns: cols})
	}
	index(s.object("list", r.Table), false, "status", "id")
	used := map[string]bool{"id": true, "status": true, "created_at": true, "updated_at": true}
	required := make(map[string]string)
	for _, field := range r.Fields {
		c := field.Column
		if c == nil || !s.identifier(c.ColumnName) || used[c.ColumnName] {
			return t, fmt.Errorf("invalid or duplicate column for %s", field.Name)
		}
		col := c.ColumnName
		used[col] = true
		name := s.quote(col)
		def, err := s.column(field)
		if err != nil {
			return t, fmt.Errorf("%s: %w", col, err)
		}
		t.Columns = append(t.Columns, serverColumn{Name: name, Definition: def})
		if field.Reference == nil {
			if c.Unique || c.Index {
				index(s.object("column", r.Table, col), c.Unique, name)
			}
			continue
		}
		// Queries use the original column. The generated active key also
		// needs an index for referential checks during a parent deletion.
		index(s.object("column", r.Table, col), false, name)
		active := s.object("active", col)
		ref := serverReference{
			Column: name, Active: active, Foreign: active, Target: s.quote(field.Reference.Table),
			Constraint: s.object("ref", r.Table, col), Self: r.Table == field.Reference.Table,
		}
		if field.Required {
			ref.RequiredCheck = s.object("required", r.Table, col)
			required[col] = active
		}
		// InnoDB checks immediately and otherwise blocks deletion of a row
		// pointing to itself. Such a link is valid by definition, but still
		// participates in one-to-one uniqueness.
		if ref.Self {
			ref.Foreign = s.object("external", col)
			if !c.Unique && !slices.Contains(r.UniqueTogether, col) {
				ref.Active = ""
			}
		}
		t.References = append(t.References, ref)
		// Inactive children have a NULL key. All remaining links have
		// status = 1, so the composite FK can only reach an active parent.
		index(s.object("fk", r.Table, col), false, ref.Foreign, "status")
		if c.Unique {
			index(s.object("unique", r.Table, "ref", col), true, active)
		}
	}
	if len(r.UniqueTogether) > 0 {
		var keys []string
		for _, col := range r.UniqueTogether {
			key := required[col]
			if key == "" || slices.Contains(keys, key) {
				return t, fmt.Errorf("unique_together requires distinct required reference columns, got %q", col)
			}
			keys = append(keys, key)
		}
		if len(keys) < 2 {
			return t, fmt.Errorf("unique_together requires at least two columns")
		}
		index(s.object("unique", r.Table, "together"), true, keys...)
	}
	return t, nil
}

func (s serverSchema) column(f ResourceField) (string, error) {
	if f.Column.SQLType != "" || f.Column.IsJSON {
		return "", fmt.Errorf("custom sql_type or JSON storage requires an explicit schema")
	}
	if f.Reference != nil {
		if f.Kind != "string" {
			return "", fmt.Errorf("expected a string reference")
		}
		return "VARCHAR(36) NOT NULL DEFAULT ''", nil
	}
	switch f.Kind {
	case "string":
		if s.Dialect == "mysql" {
			if f.Column.Index || f.Column.Unique {
				// InnoDB's 3072-byte key limit under utf8mb4.
				return "VARCHAR(768) NOT NULL DEFAULT ''", nil
			}
			return "TEXT NOT NULL DEFAULT ('')", nil
		}
		return "TEXT NOT NULL DEFAULT ''", nil
	case "timestamp":
		return "VARCHAR(64) NOT NULL DEFAULT ''", nil
	case "int32":
		return "INTEGER NOT NULL DEFAULT 0", nil
	case "uint32", "int64", "uint64":
		return "BIGINT NOT NULL DEFAULT 0", nil
	case "bool":
		return "BOOLEAN NOT NULL DEFAULT FALSE", nil
	case "float":
		if s.Dialect == "mysql" {
			return "FLOAT NOT NULL DEFAULT 0", nil
		}
		return "REAL NOT NULL DEFAULT 0", nil
	case "double":
		return "DOUBLE PRECISION NOT NULL DEFAULT 0", nil
	default:
		return "", fmt.Errorf("unsupported CRUD field kind %q", f.Kind)
	}
}

// ServerColumnDefinition keeps columns staged for data backfill identical to
// the final Atlas target. Constraints and indexes are installed afterwards.
func ServerColumnDefinition(driver string, f ResourceField) (string, error) {
	return (serverSchema{Dialect: driver}).column(f)
}

// MySQLResourceObject returns the exact quoted name used by the generated
// schema, including its deterministic shortening for long identifiers.
func MySQLResourceObject(prefix string, parts ...string) string {
	return (serverSchema{Dialect: "mysql"}).object(prefix, parts...)
}

// ServerResourceObject applies the template's identifier length, hashing and
// quoting rules to a generated index or constraint during migration.
func ServerResourceObject(driver, prefix string, parts ...string) string {
	return (serverSchema{Dialect: driver}).object(prefix, parts...)
}
