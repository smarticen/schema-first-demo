package migration

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/encoding/protowire"
)

// Prefer the application's resource identity to generated package and service
// names. A field number by itself is not a global identifier.
func ResourceKey(r *codegen.ResourceSpec) string {
	if r.Identity != "" {
		return r.Identity
	}
	if r.ResourceType != "" {
		return r.ResourceType
	}
	return r.FullName
}

// Only widen when every old value survives both the protobuf wire format and
// the signed SQL representation used by the Go and Node stores.
func canWiden(from, to string) bool {
	return from == to || (from == "int32" && to == "int64") ||
		(from == "uint32" && (to == "uint64" || to == "int64"))
}

type Rename struct {
	Table, Before, After string
	Old                  Column
}

type TableRename struct {
	Before, After string
	Target        bool // Existing (id, status) key referenced by at least one FK.
}

type Evolution struct {
	Tables []TableRename
	// The CLI can apply migrations automatically. Removals need a review
	// there, even though a local plugin may safely emit the proposed SQL.
	Review  string
	Renames []Rename
	// Changes that must precede the Atlas diff because old rows must
	// satisfy the new constraints before those constraints can be installed.
	Add      []Addition
	Widen    []Addition
	Backfill []string
}

type Addition struct {
	Table string
	Field codegen.ResourceField
}

func numbered(fields map[string]Column) (map[int32]string, error) {
	numbers := map[int32]string{}
	for name, f := range fields {
		if f.Number == 0 {
			continue
		}
		n := protowire.Number(f.Number)
		if !n.IsValid() || (protowire.FirstReservedNumber <= n && n <= protowire.LastReservedNumber) || numbers[f.Number] != "" {
			return nil, fmt.Errorf("invalid or duplicate field number %d on %s", f.Number, name)
		}
		numbers[f.Number] = name
	}
	return numbers, nil
}

// Evolve compares the numbered projections. Synthetic (unnumbered) inputs
// retain the older conservative checks and never infer a rename by position.
func Evolve(old Model, next *Model, resources []*codegen.ResourceSpec) (*Evolution, error) {
	if old.Driver != next.Driver {
		return nil, fmt.Errorf("migration history uses %s, requested %s", old.Driver, next.Driver)
	}
	plan := new(Evolution)
	var err error
	old, err = plan.matchTables(old, *next)
	if err != nil {
		return nil, err
	}
	next.Retired = map[string][]int32{}
	for key, retired := range old.Retired {
		next.Retired[key] = slices.Clone(retired)
	}
	for table, prior := range old.Tables {
		key := old.Resources[table]
		if key == "" {
			key = table
		}
		after, ok := next.Tables[table]
		if !ok {
			plan.Review = fmt.Sprintf("cannot drop table %s automatically", table)
		}
		if ok && old.Resources[table] != "" && old.Resources[table] != next.Resources[table] {
			return nil, fmt.Errorf("resource identity changed for %s: %s to %s", table, old.Resources[table], next.Resources[table])
		}
		ids, err := numbered(after)
		if err != nil {
			return nil, err
		}
		for _, field := range prior {
			if field.Number != 0 && ids[field.Number] == "" {
				next.Retired[key] = append(next.Retired[key], field.Number)
				plan.Review = fmt.Sprintf("dropping %s.%s needs review", table, field.Column)
			}
		}
		if retired := next.Retired[key]; len(retired) > 0 {
			slices.Sort(retired)
			next.Retired[key] = slices.Compact(retired)
		}
	}
	for _, r := range resources {
		if err := plan.table(old, *next, r); err != nil {
			return nil, fmt.Errorf("%s: %w", r.Table, err)
		}
	}
	return plan, nil
}

func (p *Evolution) table(old, next Model, r *codegen.ResourceSpec) error {
	key := next.Resources[r.Table]
	if key == "" {
		key = r.Table
	}
	prior := old.Tables[r.Table]
	byID, err := numbered(prior)
	if err != nil {
		return err
	}
	after := next.Tables[r.Table]
	if _, err = numbered(after); err != nil {
		return err
	}
	byColumn := map[string]string{}
	for name, c := range prior {
		byColumn[c.Column] = name
	}
	toFill := map[int32]codegen.ResourceField{}
	for _, f := range r.Fields {
		n := after[f.Name]
		if !codegen.ValidModelName(n.Column) || !codegen.ValidModelName(r.Table) {
			return fmt.Errorf("invalid storage identifier for %s", f.Name)
		}
		if slices.Contains(next.Retired[key], n.Number) {
			return fmt.Errorf("retired field number %d reused by %s", n.Number, f.Name)
		}
		oldName := byID[n.Number]
		if c, ok := prior[f.Name]; ok {
			if c.Number != n.Number {
				return fmt.Errorf("field number changed for %s from %d to %d", f.Name, c.Number, n.Number)
			}
			if c.Number == 0 {
				oldName = f.Name
			}
		}
		if other := byColumn[n.Column]; other != "" && other != oldName {
			return fmt.Errorf("field number for column %s belongs to %s, cannot reuse for %s", n.Column, other, f.Name)
		}
		if prior == nil {
			if f.Backfill != nil {
				// A fresh project has no historical rows. Validate the rule
				// against this snapshot without emitting any UPDATE.
				if _, err := BackfillSQL(next.Driver, r, f, after, false); err != nil {
					return err
				}
			}
			continue
		}
		before, exists := prior[oldName]
		if exists {
			if before.Reference != n.Reference {
				p.Review = fmt.Sprintf("changing the relationship of %s.%s needs review", r.Table, f.Name)
			}
			if before.Reference != "" && n.Reference != "" && before.Reference != n.Reference {
				return fmt.Errorf("retargeting %s requires an explicit relationship migration", f.Name)
			}
			if !canWiden(before.Kind, n.Kind) || (n.Number == 0 && before.Kind != n.Kind) {
				return fmt.Errorf("unsafe type change for %s (#%d) from %s to %s, introduce a new field number", f.Name, n.Number, before.Kind, n.Kind)
			}
			if before.Column != n.Column {
				if n.Number == 0 || !codegen.ValidModelName(before.Column) {
					return fmt.Errorf("cannot remap %s without a stable field number", f.Name)
				}
				p.Renames = append(p.Renames, Rename{r.Table, before.Column, n.Column, before})
			}
			if before.Kind == "int32" && n.Kind == "int64" {
				p.Widen = append(p.Widen, Addition{r.Table, f})
			}
		}
		needsValue := n.Required && (!exists || !before.Required || n.Reference != "" && before.Reference == "") || !exists && n.Unique && n.Reference == ""
		if needsValue && f.Backfill == nil {
			return fmt.Errorf("%s (#%d) needs a value for historical rows, set field_contract.backfill.literal or backfill.from_field", f.Name, n.Number)
		}
		if f.Backfill != nil && (!exists || needsValue || !before.Backfill) {
			if n.Number == 0 {
				return fmt.Errorf("%s backfill needs a field number", f.Name)
			}
			if !exists {
				p.Add = append(p.Add, Addition{r.Table, f})
			}
			toFill[n.Number] = f
		}
	}
	for _, id := range slices.Sorted(maps.Keys(toFill)) {
		f := toFill[id]
		if _, ok := toFill[int32(f.Backfill.GetFromField())]; ok {
			return fmt.Errorf("%s backfill cannot depend on another field being filled in the same migration", f.Name)
		}
		stmt, err := BackfillSQL(next.Driver, r, f, prior, byID[id] != "")
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		p.Backfill = append(p.Backfill, strings.TrimSpace(stmt)+"\n")
	}
	return nil
}
