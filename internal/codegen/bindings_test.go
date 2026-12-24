package codegen

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplicationBindings(test *testing.T) {
	root := test.TempDir()
	dir := filepath.Join(root, "schema", "bindings")
	if err := os.MkdirAll(dir, 0755); err != nil {
		test.Fatal(err)
	}
	configuration := `application: Catalog
providers: [NewIndex]
overrides: [CreateArticle]
queries:
  Count: SELECT count(*) FROM articles
`
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(configuration), 0644); err != nil {
		test.Fatal(err)
	}
	files := syntheticArticleFDS()
	service := files.File[len(files.File)-1].Service[0]
	service.Method = append(service.Method, &descriptorpb.MethodDescriptorProto{Name: proto.String("Preview"), InputType: proto.String(".article.v1.GetArticleRequest"), OutputType: proto.String(".article.v1.Article")})
	options := Options{GoModule: "example.com/demo", DB: "sqlite"}
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	for path, expected := range map[string]string{"internal/service/article_rpc_gen.go": "s.app.Preview", "internal/data/statements_gen.go": "SELECT count(*) FROM articles", "internal/biz/contracts/article/types_gen.go": "type GetArticleRequest struct", "cmd/server/wire.go": "biz.NewCatalog"} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || !strings.Contains(string(raw), expected) || !strings.Contains(string(raw), "DO NOT EDIT") {
			test.Fatalf("%s missing %s, %v", path, expected, err)
		}
	}

	// Changing the RPC shape must update the adapter, never the usecase.
	bizPath := filepath.Join(root, "internal/biz/article.go")
	custom := []byte("package biz\n// app-owned implementation\n")
	if err := os.WriteFile(bizPath, custom, 0644); err != nil {
		test.Fatal(err)
	}
	preview := service.Method[len(service.Method)-1]
	preview.ServerStreaming = proto.Bool(true)
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	adapter := filepath.Join(root, "internal/service/article_rpc_gen.go")
	if raw, err := os.ReadFile(adapter); err != nil || !strings.Contains(string(raw), "stream.Send(") {
		test.Fatalf("stream conversion missing: %v", err)
	}
	service.Method = service.Method[:len(service.Method)-1]
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(adapter); !os.IsNotExist(err) {
		test.Fatal("obsolete stream adapter retained")
	}
	if raw, err := os.ReadFile(bizPath); err != nil || string(raw) != string(custom) {
		test.Fatal("business implementation changed")
	}
	servicePath := filepath.Join(root, "internal/service/article.go")
	if err := os.WriteFile(servicePath, []byte("package service\n"), 0644); err != nil {
		test.Fatal(err)
	}
	if err := Generate(root, options, files); err == nil {
		test.Fatal("expected ownership conflict")
	}
	if raw, err := os.ReadFile(servicePath); err != nil || string(raw) != "package service\n" {
		test.Fatal("hand-written service replaced")
	}
}
func TestResourceChoiceAndMap(t *testing.T) {
	files := syntheticArticleFDS()
	file := files.File[len(files.File)-1]
	var article *descriptorpb.DescriptorProto
	for _, msg := range file.MessageType {
		if msg.GetName() == "Article" {
			article = msg
		}
	}
	article.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("payload")}}
	article.NestedType = append(article.NestedType, &descriptorpb.DescriptorProto{Name: proto.String("ScoresEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)}, Field: []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
		{Name: proto.String("value"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum()},
	}})
	article.Field = append(article.Field,
		&descriptorpb.FieldDescriptorProto{Name: proto.String("text"), Number: proto.Int32(30), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), OneofIndex: proto.Int32(0)},
		&descriptorpb.FieldDescriptorProto{Name: proto.String("binary"), Number: proto.Int32(31), Type: descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(), OneofIndex: proto.Int32(0)},
		&descriptorpb.FieldDescriptorProto{Name: proto.String("scores"), Number: proto.Int32(32), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article.ScoresEntry"), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()})
	root := t.TempDir()
	if err := Generate(root, Options{GoModule: "example.com/demo"}, files); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "internal/service/article.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"payloadWrapper.Payload", "scoresWrapper.Scores", "Payload: in.Payload", "Scores: in.Scores"} {
		if !strings.Contains(string(raw), expected) {
			t.Errorf("missing conversion %s", expected)
		}
	}
}
