package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLCNamedScopes(t *testing.T) {
	m := &ProjectModel{GoModule: "example.org/books", Queries: map[string]SQLCQuery{}}
	add := func(name string, tail ...string) {
		params := map[string]string{"Tenant": "string", "Shelf": "string"}
		for _, key := range tail {
			params[key] = "string"
		}
		m.Queries[name] = SQLCQuery{Name: name, ParamType: name + "Params", Params: params}
	}
	add("Move", "Book", "Target")
	add("Reserve", "Book", "Days", "Owner")
	m.Queries["Reserve"].Params["Days"] = "int64"
	add("Loan", "Note", "Book", "Owner", "Days", "Receipt")
	m.Queries["Loan"].Params["Days"] = "int64"
	add("Private", "Book", "Target")
	render := func(names string) (string, error) {
		config, err := decodeStructuredData([]byte("scopes: {primary: [Tenant], secondary: [Shelf], named: " + names + "}"))
		if err != nil {
			t.Fatal(err)
		}
		m.Data = config
		_, body, err := renderProjectPreset("", CustomTemplate{Preset: sqlcPreset, Out: "gen/books"}, m)
		return string(body), err
	}
	code, err := render("[Reserve, Move, Loan]")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(code, ") Book(") != 1 || strings.Contains(code, "Private") {
		t.Fatal(code)
	}
	dir := t.TempDir()
	for file, src := range map[string]string{
		"go.mod": "module example.org/books\n\ngo 1.23\n",
		"internal/queries/mock.go": `package db
import "context"
type MoveParams struct { Shelf,Target,Book,Tenant string }
type ReserveParams struct { Owner,Book string; Days int64; Tenant,Shelf string }
type LoanParams struct { Receipt,Owner string; Days int64; Note,Shelf,Book,Tenant string }
type Querier interface {
	Move(context.Context, MoveParams) error
	Reserve(context.Context, ReserveParams) error
	Loan(context.Context, LoanParams) error
}`,
		"books.go": code,
		"books_test.go": `package books
import (
	"context"
	"testing"
	db "example.org/books/internal/queries"
)
type library struct { move db.MoveParams; reserve db.ReserveParams; loan db.LoanParams }
func (l *library) Move(_ context.Context,p db.MoveParams) error {l.move=p;return nil}
func (l *library) Reserve(_ context.Context,p db.ReserveParams) error {l.reserve=p;return nil}
func (l *library) Loan(_ context.Context,p db.LoanParams) error {l.loan=p;return nil}
func TestLibrary(t *testing.T) {
	book := Tenant("west").Shelf("a").Book("atlas")
	l := new(library)
	book.Target("b").Move(context.Background(),l)
	book.Days(3).Owner("ada").Reserve(context.Background(),l)
	book.Days(7).Note("return").Owner("bob").Receipt("R1").Loan(context.Background(),l)
	if l.move != (db.MoveParams{Tenant:"west", Shelf:"a", Book:"atlas", Target:"b"}) ||
	l.loan != (db.LoanParams{Tenant:"west", Shelf:"a", Book:"atlas", Days:7, Owner:"bob", Note:"return", Receipt:"R1"}) ||
	l.reserve != (db.ReserveParams{Tenant:"west", Shelf:"a", Book:"atlas", Days:3, Owner:"ada"}) { t.Fatal(l) }
}`,
	} {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func() ([]byte, error) {
		cmd := exec.Command("go", "test", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		return cmd.CombinedOutput()
	}
	if output, err := check(); err != nil {
		t.Fatalf("%v: %s\n%s", err, output, code)
	}
	// A string in the wrong position and an incomplete key must both fail
	// at compile time, before either can reach the database.
	const bad = `package books
var _ = Tenant("west").Shelf("a").Target("b")
var _ = Tenant("west").Shelf("a").Book("atlas").Move
var _ = Tenant("west").Shelf("a").Book("atlas").Days(7).Note("return").Owner("bob").Loan
`
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte(bad), 0644); err != nil {
		t.Fatal(err)
	}
	if output, err := check(); err == nil || !strings.Contains(string(output), "method Target") || !strings.Contains(string(output), "method Move") || !strings.Contains(string(output), "method Loan") {
		t.Fatalf("unexpected compiler diagnostics: %v, %s", err, output)
	}
	add("Small", "Value")
	add("Large", "A", "B", "C", "D", "E", "F")
	add("Write", "Book", "Target")
	add("Conflict", "Book", "Target", "Write")
	add("Untyped", "Book", "Target")
	m.Queries["Untyped"].Params["Target"] = "any"
	add("Wrong", "Book", "Target")
	m.Queries["Wrong"].Params["Book"] = "int64"
	add("Unscoped", "Book", "Target")
	m.Queries["Unscoped"].Params["Shelf"] = "int64"
	for _, names := range []string{"[]", "[Move, Move]", "[Absent]", "[Small]", "[Large]", "[Unscoped]", "[Untyped]", "[Move, Wrong]", "[Write, Conflict]"} {
		if _, err := render(names); err == nil || !strings.Contains(err.Error(), "scopes.named") {
			t.Errorf("%s: %v", names, err)
		}
	}
	add("Book", "ID")
	if _, err := render("[Move]"); err == nil {
		t.Fatal("a column shadows an existing query")
	}
}
