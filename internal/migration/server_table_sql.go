package migration

import (
	"fmt"
	"strings"

	"schema-first-demo/internal/codegen"
)

// Keep the exact key that incoming foreign keys already reference. Replacing
// it with an equivalent fresh UNIQUE (id, status) would first break those FKs.
func (p *Evolution) serverTableRenameSQL(driver string) (string, error) {
	var b strings.Builder
	for _, r := range p.Tables {
		if !codegen.ValidModelName(r.Before) || !codegen.ValidModelName(r.After) || r.Before == r.After {
			return "", fmt.Errorf("invalid table rename %q to %q", r.Before, r.After)
		}
		switch driver {
		case "postgres":
			fmt.Fprintf(&b, "ALTER TABLE \"%s\" RENAME TO \"%s\";\n", r.Before, r.After)
			// PostgreSQL caps automatically derived names at 63 bytes.
			old, next := fmt.Sprintf("%.58s_pkey", r.Before), fmt.Sprintf("%.58s_pkey", r.After)
			if old != next {
				fmt.Fprintf(&b, "ALTER TABLE \"%s\" RENAME CONSTRAINT \"%s\" TO \"%s\";\n", r.After, old, next)
			}
			if r.Target {
				fmt.Fprintf(&b, "ALTER TABLE \"%s\" RENAME CONSTRAINT %s TO %s;\n", r.After,
					codegen.ServerResourceObject(driver, "target", r.Before), codegen.ServerResourceObject(driver, "target", r.After))
			}
		case "mysql":
			fmt.Fprintf(&b, "RENAME TABLE `%s` TO `%s`;\n", r.Before, r.After)
			if r.Target {
				fmt.Fprintf(&b, "ALTER TABLE `%s` RENAME INDEX %s TO %s;\n", r.After,
					codegen.MySQLResourceObject("target", r.Before), codegen.MySQLResourceObject("target", r.After))
			}
		default:
			return "", fmt.Errorf("unsupported table rename driver %q", driver)
		}
	}
	return b.String(), nil
}
