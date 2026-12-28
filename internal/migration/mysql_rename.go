package migration

import (
	"fmt"
	"strings"

	"schema-first-demo/internal/codegen"
)

// MySQL rejects RENAME when a generated expression or CHECK reads the
// column. CHANGE and MODIFY must update every expression in the same ALTER.
// Rename the generated keys separately: InnoDB cannot rename an FK column
// during a table copy. Atlas reconciles check, index and FK names afterwards.
func mysqlRenameSQL(rename Rename, tables ...TableRename) (string, error) {
	old := rename.Old
	if !codegen.ValidModelName(rename.Table) || !codegen.ValidModelName(rename.Before) ||
		!codegen.ValidModelName(rename.After) || old.Kind != "string" || old.Reference == "" {
		return "", fmt.Errorf("invalid MySQL reference rename on %s", rename.Table)
	}
	field, _ := codegen.NewResourceField(rename.Before, old.Kind)
	field.Reference = &codegen.ResourceReference{Table: old.Reference}
	def, err := codegen.ServerColumnDefinition("mysql", field)
	if err != nil {
		return "", err
	}
	object := codegen.MySQLResourceObject
	table, dest := "`"+rename.Table+"`", "`"+rename.After+"`"
	var change, keys []string
	if old.Required {
		// MySQL preserves user-defined constraint names when renaming a table.
		original := rename.Table
		for _, t := range tables {
			if t.After == rename.Table {
				original = t.Before
				break
			}
		}
		change = append(change, "DROP CHECK "+object("required", original, rename.Before))
	}
	change = append(change, fmt.Sprintf("CHANGE COLUMN `%s` %s %s", rename.Before, dest, def))
	for _, kind := range referenceKeys(rename) {
		condition := ""
		if kind == "external" {
			condition = " AND " + dest + " <> id"
		}
		name := object(kind, rename.Before)
		change = append(change, fmt.Sprintf("MODIFY COLUMN %s VARCHAR(36) GENERATED ALWAYS AS (CASE WHEN status = 1%s THEN NULLIF(%s, '') END) STORED", name, condition, dest))
		keys = append(keys, "RENAME COLUMN "+name+" TO "+object(kind, rename.After))
	}
	return fmt.Sprintf("ALTER TABLE %s %s;\nALTER TABLE %s %s;\n", table, strings.Join(change, ",\n  "), table, strings.Join(keys, ",\n  ")), nil
}
