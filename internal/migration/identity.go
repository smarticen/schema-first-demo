package migration

import (
	"fmt"
	"maps"
	"slices"

	"schema-first-demo/internal/codegen"
)

// A resource key is immutable even if both the API type and SQL name
// change. Fixtures and early schemas without a key stay local
// to their table and never participate in a guessed rename.
func (m Model) byIdentity() (map[string]string, error) {
	out := map[string]string{}
	for table := range m.Resources {
		if _, ok := m.Tables[table]; !ok {
			return nil, fmt.Errorf("resource identity names unknown table %q", table)
		}
	}
	for _, table := range slices.Sorted(maps.Keys(m.Tables)) {
		if !codegen.ValidModelName(table) {
			return nil, fmt.Errorf("invalid table name %q in model", table)
		}
		key := m.Resources[table]
		if key == "" {
			continue
		}
		if other := out[key]; other != "" {
			return nil, fmt.Errorf("duplicate resource identity %q on %s and %s", key, other, table)
		}
		out[key] = table
	}
	return out, nil
}

// Match tables before matching field numbers. Compare both ends of each
// reference in the new namespace, including self-references and cycles.
// Keep the original projection intact for SQL, checksum and rollback checks.
func (p *Evolution) matchTables(old, next Model) (Model, error) {
	before, err := old.byIdentity()
	if err != nil {
		return Model{}, err
	}
	after, err := next.byIdentity()
	if err != nil {
		return Model{}, err
	}
	targets := map[string]bool{}
	for _, fields := range old.Tables {
		for _, f := range fields {
			if f.Reference != "" {
				targets[f.Reference] = true
			}
		}
	}
	moves := map[string]string{}
	var removed, added string
	for _, key := range slices.Sorted(maps.Keys(before)) {
		from, to := before[key], after[key]
		switch {
		case from == to:
		case to == "":
			if _, ok := next.Tables[from]; !ok {
				removed = key
			}
		default:
			if _, occupied := old.Tables[to]; occupied {
				return Model{}, fmt.Errorf("resource identity %q cannot rename %s to occupied table %s", key, from, to)
			}
			if _, reused := next.Tables[from]; reused {
				return Model{}, fmt.Errorf("resource identity %q cannot release and reuse table %s in one migration", key, from)
			}
			moves[from] = to
			p.Tables = append(p.Tables, TableRename{Before: from, After: to, Target: targets[from]})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(after)) {
		if _, existed := old.Tables[after[key]]; !existed && before[key] == "" {
			added = key
			break
		}
	}
	// A missing legacy identity must not turn a possible rename into a
	// delete and create. Re-establish it against the unchanged model first.
	if added != "" {
		for table := range old.Tables {
			if _, kept := next.Tables[table]; !kept && old.Resources[table] == "" {
				return Model{}, fmt.Errorf("missing resource identity for %s, regenerate the original model before renaming it", table)
			}
		}
	}
	if removed != "" && added != "" {
		return Model{}, fmt.Errorf("ambiguous resource replacement: %q disappeared and %q was added; set crud.identity to the original resource type for a rename, or generate unrelated additions and removals separately", removed, added)
	}
	if len(moves) == 0 {
		return old, nil
	}
	mapped := old
	mapped.Tables = make(map[string]map[string]Column, len(old.Tables))
	mapped.Resources = make(map[string]string, len(old.Resources))
	for table, fields := range old.Tables {
		dest := table
		if to := moves[table]; to != "" {
			dest = to
		}
		cols := maps.Clone(fields)
		for name, f := range cols {
			if to := moves[f.Reference]; to != "" {
				f.Reference = to
				cols[name] = f
			}
		}
		mapped.Tables[dest] = cols
		mapped.Resources[dest] = old.Resources[table]
	}
	return mapped, nil
}
