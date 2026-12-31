package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func TestTransactionEffect(t *testing.T) {
	files := syntheticArticleFDS()
	svc := files.File[len(files.File)-1].Service[0]
	svc.Method = nil
	svc.Options = nil
	for _, rpc := range []struct{ name, label string }{{"Preview", "atomic"}, {"Archive", "tx"}} {
		method := &pb.MethodDescriptorProto{Name: proto.String(rpc.name), InputType: proto.String(".article.v1.PingRequest"), OutputType: proto.String(".article.v1.PingResponse"), Options: &pb.MethodOptions{}}
		proto.SetExtension(method.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Transaction: rpc.label}})
		svc.Method = append(svc.Method, method)
	}
	model, err := ParseDescriptors(Options{GoModule: "example.com/demo", GoOnly: true, DB: "sqlite"}, files)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	config := filepath.Join(root, "schema/bindings/app.yaml")
	if err := os.MkdirAll(filepath.Dir(config), 0755); err != nil {
		t.Fatal(err)
	}
	load := func(extra string) error {
		t.Helper()
		if err := os.WriteFile(config, []byte("application: Catalog\n"+extra), 0644); err != nil {
			t.Fatal(err)
		}
		return model.LoadBindings(root)
	}
	for _, value := range []string{"typo", "'  '"} {
		if err := load("transaction_effect: " + value); err == nil || !strings.Contains(err.Error(), "transaction_effect") {
			t.Fatalf("bad transaction label %q: %v", value, err)
		}
	}
	const enabled = "transaction_effect: atomic"
	service := model.Services[0]
	if err := load(enabled); err != nil || !service.NeedsTx {
		t.Fatalf("Archive requires its own transaction dependency: %v", err)
	}
	if err := model.bind(root, ""); err != nil {
		t.Fatal(err)
	}
	if err := model.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	biz := filepath.Join(root, "internal/biz")
	path := filepath.Join(biz, "transaction_effects_gen.go")
	out := assertValidGo(t, path)
	if strings.Contains(out, "Archive") {
		t.Fatal("unselected RPC acquired a wrapper")
	}
	for name, code := range map[string]string{
		filepath.Join(root, "go.mod"):        "module example.com/demo\n\ngo 1.23\n",
		filepath.Join(biz, "effect_test.go"): transactionFixture,
	} {
		if err := os.WriteFile(name, []byte(code), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "transaction_effects_gen.go", "arch_effects_gen.go", "effect_test.go")
	cmd.Dir = biz
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, output, out)
	}

	service.Methods = service.Methods[:1]
	if err := load(enabled); err != nil || service.NeedsTx {
		t.Fatalf("selected RPC changed usecase constructor: %v", err)
	}
	if err := load(""); err != nil || !service.NeedsTx {
		t.Fatalf("Preview requires a transaction dependency without the effect: %v", err)
	}
	if err := model.bind(root, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("disabled adapter retained")
	}
	for name, change := range map[string]func(*ProjectModel, *ServiceModel, *MethodModel){
		"no database":   func(m *ProjectModel, _ *ServiceModel, _ *MethodModel) { m.DB = "none" },
		"internal":      func(_ *ProjectModel, s *ServiceModel, _ *MethodModel) { s.Internal = true },
		"crud":          func(_ *ProjectModel, s *ServiceModel, m *MethodModel) { s.IsCRUD = true; m.CRUDRole = "get" },
		"client stream": func(_ *ProjectModel, _ *ServiceModel, m *MethodModel) { m.ClientStream = true },
		"server stream": func(_ *ProjectModel, _ *ServiceModel, m *MethodModel) { m.ServerStream = true },
		"handler conflict": func(_ *ProjectModel, s *ServiceModel, _ *MethodModel) {
			s.Methods = append(s.Methods, &MethodModel{GoName: "ApplyPreview"})
		},
	} {
		copyModel, copyService, copyMethod := *model, *service, *service.Methods[0]
		copyModel.Services = []*ServiceModel{&copyService}
		copyService.Methods = []*MethodModel{&copyMethod}
		change(&copyModel, &copyService, &copyMethod)
		if err := copyModel.bindTransactions(&Bindings{TransactionEffect: "atomic"}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

const transactionFixture = `package biz

import (
	"context"
	"errors"
	"testing"

	article "example.com/demo/internal/biz/contracts/article"
)

type Transaction interface { InTx(context.Context, func(context.Context) error) error }
type app struct {
	TransactionEffects
	mode string
	cancel context.CancelFunc
	begins, calls, commits int
}
type key struct{}
var failure = errors.New("failure")
func (a *app) InTx(ctx context.Context, fn func(context.Context) error) error {
	a.begins++
	if a.mode == "begin" { return failure }
	if err := fn(context.WithValue(ctx,key{},a)); err != nil { return err }
	if a.mode == "commit" { return failure }
	a.commits++
	return nil
}
func (a *app) ApplyPreview(ctx context.Context, req *article.PingRequest, out *article.PingResponse) error {
	a.calls++
	if ctx.Value(key{}) != a || req == nil || out == nil { panic("missing inputs") }
	if a.mode == "apply" { return failure }
	if a.mode == "during" { a.cancel() }
	return nil
}
func TestMissingBinding(t *testing.T) {
	a := &app{}
	ctx := context.Background()
	for _, missing := range []TransactionEffects{{}, BindTransactionEffects(nil,a), BindTransactionEffects(a,nil)} {
		if reply,err := missing.Preview(ctx, &article.PingRequest{}); reply != nil || !errors.Is(err, ErrEffectUnavailable) {
			t.Fatal(reply,err)
		}
	}
	if reply,err := BindTransactionEffects(a,a).Preview(ctx,nil); reply != nil || err == nil || a.begins != 0 {
		t.Fatal(reply,err,a.begins)
	}
}

func TestExecution(t *testing.T) {
	for _, tc := range []struct{mode string; err error; begins,calls,commits int}{
		{"success",nil,1,1,1},
		{"before",context.Canceled,0,0,0},
		{"begin",failure,1,0,0},
		{"apply",failure,1,1,0},
		{"during",context.Canceled,1,1,0},
		{"commit",failure,1,1,0},
	} {
		ctx,cancel := context.WithCancel(context.Background())
		a := &app{mode:tc.mode,cancel:cancel}
		a.TransactionEffects = BindTransactionEffects(a,a)
		if tc.mode == "before" { cancel() }
		reply,err := a.Preview(ctx,&article.PingRequest{})
		cancel()
		if err != tc.err || (reply != nil) != (err == nil) || a.begins != tc.begins || a.calls != tc.calls || a.commits != tc.commits {
			t.Fatalf("%s: got %v %v, %d/%d/%d",tc.mode,reply,err,a.begins,a.calls,a.commits)
		}
	}
}`
