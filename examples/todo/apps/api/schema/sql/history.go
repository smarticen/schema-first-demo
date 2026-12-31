// Package migrations exposes the same SQLite history used by Atlas to fixtures.
package migrations

import (
	"embed"
	"strings"
)

//go:embed migrations/*.sql
var history embed.FS

func SQLite() string {
	entries, err := history.ReadDir("migrations")
	if err != nil {
		panic(err)
	}
	var result strings.Builder
	for _, entry := range entries {
		raw, err := history.ReadFile("migrations/" + entry.Name())
		if err != nil {
			panic(err)
		}
		result.Write(raw)
		result.WriteByte('\n')
	}
	return result.String()
}
