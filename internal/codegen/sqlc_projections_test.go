package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func projectionModel(t *testing.T) *ProjectModel {
	t.Helper()
	app, shared := inputDescriptors()
	shared.MessageType[0].Field = []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("display_name"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Number: proto.Int32(1)},
		{Name: proto.String("stock"), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(), Number: proto.Int32(2)},
		{Name: proto.String("secret"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Number: proto.Int32(3)},
	}
	app.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Shelf"), Field: []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("items"), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".shared.Row"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()},
	}}}
	app.Service[0].Method[0].OutputType = proto.String(".app.Shelf")
	m, err := ParseDescriptors(Options{GoModule: "example.org/books", IncludeFile: func(name string) bool { return name == app.GetName() }},
		&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}})
	if err != nil {
		t.Fatal(err)
	}
	m.Queries = map[string]SQLCQuery{"Books": {Name: "Books", ResultType: "[]Record", ResultFields: map[string]string{
		"Name": "string", "Count": "int64", "Secret": "string", "Nullable": "sql.NullString",
	}}}
	return m
}

func TestSQLCProjectionPreset(t *testing.T) {
	model := projectionModel(t)
	root := t.TempDir()
	const data = "projections:\n  Books: {rpc: app.Reader.Get, field: items, fields: {display_name: Name, stock: {from: Count, cast: int32}}}"
	if err := os.WriteFile(filepath.Join(root, "books.yaml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	ct := CustomTemplate{Name: "shelves", Preset: sqlcPreset, Out: "gen/catalog", Data: "books.yaml", SQLC: true}
	render := func() string {
		if err := model.RenderCustom(root, "", []CustomTemplate{ct}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(root, "gen/catalog/sqlc_adapters_gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	got := render()
	for _, want := range []string{"package catalog", "ProjectBooks(row queries.Record)", "DisplayName: row.Name", "row.Count < math.MinInt32 || row.Count > math.MaxInt32", "int32(row.Count)", "contract_reader.Row"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "Secret") || got != render() {
		t.Fatalf("unexpected projection or unstable output: %s", got)
	}
	if model.Data != nil {
		t.Fatal("data leaked to next template")
	}
	for _, bad := range []CustomTemplate{
		{Preset: sqlcPreset, SQLC: true, Out: "gen/catalog"},
		{Preset: sqlcPreset, Out: "gen/catalog", Data: "books.yaml"},
		{Preset: sqlcPreset, SQLC: true, Out: "internal/queries", Data: "books.yaml"},
	} {
		if err := ValidateCustomTemplate(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestSQLCProjectionRejectsDrift(t *testing.T) {
	m := projectionModel(t)
	for _, tc := range []struct{ input, want string }{
		{"{}", "at least one"},
		{"Books: {rpc: Get, field: items, fields: {}, extra: 1}", "expected rpc"},
		{"Other: {rpc: Get, field: items, fields: {stock: Count}}", "unknown sqlc"},
		{"Books: {rpc: View, field: items, fields: {stock: Count}}", "unknown public RPC"},
		{"Books: {rpc: Get, field: item, fields: {stock: Count}}", "repeated response"},
		{"Books: {rpc: Get, field: items, fields: {}}", "nonempty"},
		{"Books: {rpc: Get, field: items, fields: {stock: Count}}", "cannot populate"},
		{"Books: {rpc: Get, field: items, fields: {stock: {from: Count, cast: uint32}}}", "expected {from"},
		{"Books: {rpc: Get, field: items, fields: {display_name: Nullable}}", "cannot populate"},
		{"Books: {rpc: Get, field: items, fields: {display_name: Missing}}", "unknown sqlc column"},
		{"Books: {rpc: Get, field: items, fields: {displayName: Name}}", "plain scalar"},
	} {
		data, err := decodeStructuredData([]byte(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = m.ListProjections(data.(map[string]any)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %s, got %v", tc.input, tc.want, err)
		}
	}
	other := *m.Services[0]
	other.FullName = "warehouse.Reader"
	m.Services = append(m.Services, &other)
	if _, err := m.PublicRPC("Get"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal(err)
	}
	if _, err := m.PublicRPC("app.Reader.Get"); err != nil {
		t.Fatal(err)
	}
}

func TestSQLCProjectionResolvesSameNameMessages(t *testing.T) {
	// Two distinct Row messages appear in the same RPC. Only the shared
	// package's Row has a title, so a short-name projection cannot compile.
	app, shared := inputDescriptors()
	shared.MessageType[0].Field = []*descriptorpb.FieldDescriptorProto{{
		Name: proto.String("title"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Number: proto.Int32(1),
	}}
	app.MessageType = []*descriptorpb.DescriptorProto{
		{Name: proto.String("Row")},
		{Name: proto.String("Shelf"), Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("local"), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".app.Row"), Number: proto.Int32(1)},
			{Name: proto.String("books"), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".shared.Row"), Number: proto.Int32(2), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()},
		}},
	}
	app.Service[0].Method[0].InputType = proto.String(".app.Shelf")
	app.Service[0].Method[0].OutputType = proto.String(".app.Shelf")
	m, err := ParseDescriptors(Options{GoModule: "example.org/books", IncludeFile: func(name string) bool { return name == app.GetName() }},
		&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}})
	if err != nil {
		t.Fatal(err)
	}
	m.Queries = map[string]SQLCQuery{"Books": {Name: "Books", ResultType: "[]Record", ResultFields: map[string]string{"Title": "string"}}}
	root := t.TempDir()
	if err = m.contracts(root); err != nil {
		t.Fatal(err)
	}
	put := func(path, text string) {
		t.Helper()
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put("books.yaml", "projections:\n  Books: {rpc: Get, field: books, fields: {title: Title}}")
	if err := m.RenderCustom(root, "", []CustomTemplate{{Name: "shelves", Preset: sqlcPreset, Out: "gen/catalog", Data: "books.yaml", SQLC: true}}); err != nil {
		t.Fatal(err)
	}
	put("go.mod", "module example.org/books\n\ngo 1.26\n")
	put("internal/queries/query.go", "package db\ntype Record struct{Title string}\n")
	put("gen/catalog/projection_test.go", `package catalog
import (
 reader "example.org/books/internal/biz/contracts/reader"
 queries "example.org/books/internal/queries"
)
func example(dest *reader.Shelf) {
 row,_ := ProjectBooks(queries.Record{Title:"book"})
 dest.Books = append(dest.Books, row)
}`)
	cmd := exec.Command("go", "test", "./gen/catalog")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
