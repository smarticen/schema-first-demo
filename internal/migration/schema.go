// Package migration shares the storage projection and Atlas planning rules
// used by the project plugin and the CLI.
package migration

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"
)

// Physical SQL types alone cannot distinguish int64 from uint64, or detect
// two fields whose column aliases have been exchanged. Persist the mapping
// next to the history, not in deployment data or a disposable build cache.
type Model struct {
	// Field numbers are local to a resource. Keep tombstones even after a
	// field is removed so that a later addition cannot recycle its wire tag.
	Resources map[string]string            `json:"resources,omitempty"`
	Retired   map[string][]int32           `json:"retired,omitempty"`
	Driver    string                       `json:"driver"`
	Tables    map[string]map[string]Column `json:"tables"`
}
type Column struct {
	Composite bool   `json:"composite,omitempty"`
	Backfill  bool   `json:"backfill,omitempty"`
	Number    int32  `json:"number,omitempty"`
	Column    string `json:"column"`
	Kind      string `json:"kind"`
	Reference string `json:"reference,omitempty"`
	Required  bool   `json:"required,omitempty"`
	Unique    bool   `json:"unique,omitempty"`
}

func Project(driver string, resources []*codegen.ResourceSpec) Model {
	s := Model{Driver: driver, Tables: map[string]map[string]Column{}, Resources: map[string]string{}}
	for _, r := range resources {
		if key := ResourceKey(r); key != "" {
			s.Resources[r.Table] = key
		}
		fields := map[string]Column{}
		for _, f := range r.Fields {
			c := Column{Composite: slices.Contains(r.UniqueTogether, f.Column.ColumnName), Backfill: f.Backfill != nil, Number: f.Number, Column: f.Column.ColumnName, Kind: f.Kind, Required: f.Required, Unique: f.Column.Unique}
			if ref := f.Reference; ref != nil {
				c.Reference = ref.Table
			}
			fields[f.Name] = c
		}
		s.Tables[r.Table] = fields
	}
	return s
}

// Check rejects changes for which the previous data would take on a new
// meaning. The standalone planner can stage removals for review because it
// never applies migrations. The CLI also supports automatic application, so
// its policy keeps the original restriction on drops and relation changes.
func (s Model) Check(old Model, reviewRemovals bool) error {
	if old.Driver != s.Driver {
		return fmt.Errorf("migration history uses %s, requested %s", old.Driver, s.Driver)
	}
	for table, fields := range old.Tables {
		next, ok := s.Tables[table]
		if !ok {
			if reviewRemovals {
				continue
			}
			return fmt.Errorf("cannot drop table %s automatically", table)
		}
		for name, c := range fields {
			n, ok := next[name]
			if !ok && reviewRemovals {
				for _, alias := range next {
					if alias.Column == c.Column {
						return fmt.Errorf("remapping %s.%s to another field requires a reviewed data migration", table, name)
					}
				}
				continue
			}
			retargeted := n.Reference != c.Reference && (!reviewRemovals || n.Reference != "" && c.Reference != "")
			if !ok || n.Kind != c.Kind || n.Column != c.Column || retargeted {
				return fmt.Errorf("removal, remapping or type change of %s.%s needs a reviewed data migration", table, name)
			}
		}
		for name, n := range next {
			prior, exists := fields[name]
			needsValue := !exists && (n.Required || (n.Unique && n.Reference == ""))
			tightensReference := n.Reference != "" && n.Required && !prior.Required
			if needsValue || tightensReference {
				return fmt.Errorf("required or unique field %s.%s needs a backfill, add it as optional first", table, name)
			}
		}
	}
	return nil
}

// Only model-owned histories may be changed unattended. Also reject removal
// of extra columns/tables that are outside the descriptor projection.
var UnsafeDDL = regexp.MustCompile(`(?i)\b(?:DROP\s+(?:SCHEMA|DATABASE|TABLE|COLUMN)|TRUNCATE|MODIFY\s+COLUMN|ALTER\s+COLUMN\s+\S+\s+TYPE|RENAME\s+(?:TABLE|COLUMN))\b`)

func DevURL(db string) string {
	switch db {
	case "postgres":
		return "docker://postgres/17/dev?search_path=public"
	case "mysql":
		return "docker://mysql/8.4/dev"
	case "sqlite":
		return "sqlite://file?mode=memory&_fk=1"
	}
	return ""
}

func PendingMigration(dir, stage string) (string, []byte, error) {
	files, err := os.ReadDir(stage)
	if err != nil {
		return "", nil, err
	}
	var name string
	var body []byte
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(stage, f.Name()))
		if err != nil {
			return "", nil, err
		}
		old, err := os.ReadFile(filepath.Join(dir, f.Name()))
		switch {
		case os.IsNotExist(err) && name == "":
			name, body = f.Name(), data
		case err != nil || !bytes.Equal(old, data):
			return "", nil, fmt.Errorf("expected Atlas to append a single migration without rewriting %s", f.Name())
		}
	}
	return name, body, nil
}
