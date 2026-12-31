package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/lint"

	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	pb "google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestEffectNarrowingAndBinding(t *testing.T) {
	service := func(name string, cell *v2.CellOptions, methods ...string) *pb.ServiceDescriptorProto {
		s := &pb.ServiceDescriptorProto{Name: proto.String(name), Options: &pb.ServiceOptions{}}
		proto.SetExtension(s.Options, v2.E_Cell, cell)
		for _, rpc := range methods {
			method := &pb.MethodDescriptorProto{Name: proto.String(rpc), Options: &pb.MethodOptions{},
				InputType: proto.String(".google.protobuf.StringValue"), OutputType: proto.String(".google.protobuf.Int64Value")}
			proto.SetExtension(method.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{TimeoutMs: 5000}})
			s.Method = append(s.Method, method)
		}
		return s
	}
	req := &v2.EffectRequirements{Rpc: []string{"shop.v1.RatesService.Quote"}}
	rates := service("RatesService", &v2.CellOptions{Internal: true}, "Quote", "Remove")
	f := &pb.FileDescriptorProto{Name: proto.String("shop/v1/order.proto"), Package: proto.String("shop.v1"),
		Syntax: proto.String("proto3"), Dependency: []string{"google/protobuf/wrappers.proto"},
		Service: []*pb.ServiceDescriptorProto{rates, service("CheckoutService", &v2.CellOptions{Needs: req})}}
	files := &pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{protodesc.ToFileDescriptorProto(wrapperspb.File_google_protobuf_wrappers_proto), f}}
	parse := func() *ProjectModel {
		t.Helper()
		m, err := ParseDescriptors(Options{GoModule: "example.org/shop", GoOnly: true}, files)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	root := t.TempDir()
	model := parse()
	checkEffectDependencies(t, model, 0)
	// An explicit cell dependency also exposes the entire service.
	consumer := f.Service[1].Options
	dep := []string{"shop.v1.RatesService"}
	proto.SetExtension(consumer, v2.E_Cell, &v2.CellOptions{Needs: req, DependsOn: dep})
	checkEffectDependencies(t, parse(), 1)
	proto.SetExtension(consumer, v2.E_Cell, &v2.CellOptions{Needs: req})
	if err := model.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	biz := filepath.Join(root, "internal/biz")
	src := assertValidGo(t, filepath.Join(biz, "arch_effects_gen.go"))
	if strings.Contains(src, "Remove") || strings.Contains(src, "Embedding") || !strings.Contains(src, "CheckoutEffects") {
		t.Fatal(src)
	}
	for _, name := range []string{"embedding_effect_gen.go", "arch_runtime_gen.go"} {
		if _, err := os.Stat(filepath.Join(biz, name)); !os.IsNotExist(err) {
			t.Fatalf("unneeded runtime %s", name)
		}
	}
	runEffectFixture(t, root, "quote_test.go")
	model.Bindings = &Bindings{Application: "CheckoutEffects"}
	if _, err := model.goEffects(); err == nil || !strings.Contains(err.Error(), "CheckoutEffects conflicts") {
		t.Fatalf("consumer and application name collision: %v", err)
	}
	model.Bindings = &Bindings{Application: "App", TransactionEffect: "atomic"}
	for _, svc := range model.Services {
		if svc.Resource == "Checkout" {
			svc.Resource = "Transaction"
		}
	}
	if _, err := model.goEffects(); err == nil || !strings.Contains(err.Error(), "TransactionEffects conflicts") {
		t.Fatalf("transaction wrapper collision: %v", err)
	}
	f.Service = append(f.Service, service("OtherService", &v2.CellOptions{Internal: true}, "Quote"))
	req.Rpc = append(req.Rpc, "shop.v1.OtherService.Quote")
	plan, err := parse().goEffects()
	if err != nil {
		t.Fatal(err)
	}
	if calls := plan.Consumers[0].Calls; calls[0].Name != "OtherServiceQuote" || calls[1].Name != "RatesServiceQuote" || calls[0].RPCName != "Quote" {
		t.Fatalf("provider identity lost: %+v", calls)
	}
	f.Service = append(f.Service, service("ThirdService", &v2.CellOptions{Internal: true}, "RatesServiceQuote"))
	req.Rpc = append(req.Rpc, "shop.v1.ThirdService.RatesServiceQuote")
	if _, err := parse().goEffects(); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("ambiguous generated method accepted: %v", err)
	}
}

func checkEffectDependencies(t *testing.T, model *ProjectModel, want int) {
	t.Helper()
	for _, service := range model.Services {
		if service.Resource != "Checkout" {
			continue
		}
		if len(service.DependsOn) != 1 || service.DependsOn[0] != "shop.v1.RatesService" {
			t.Fatalf("lost provider from the topology: %v", service.DependsOn)
		}
		if got := len(service.ServiceDeps); got != want {
			t.Fatalf("CheckoutUsecase receives %d whole services, want %d", got, want)
		}
		return
	}
	t.Fatal("missing CheckoutService")
}

func runEffectFixture(t *testing.T, root, fixture string) {
	t.Helper()
	cases, err := os.ReadFile(filepath.Join("testdata/effects", fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal/biz", fixture), cases, 0600); err != nil {
		t.Fatal(err)
	}
	const mod = `module example.org/shop

go 1.26.11
require (
	buf.build/go/protovalidate v1.4.1
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)
`
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-mod=mod", "./internal/biz")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestImportedEffectBindsExistingGRPCClient(t *testing.T) {
	// The official Health proto has no sf annotations. Do not regenerate it
	// or expose its other operations when the consumer only asks for Check.
	imported := protodesc.ToFileDescriptorProto(health.File_grpc_health_v1_health_proto)
	app, _ := inputDescriptors()
	app.Dependency = []string{imported.GetName()}
	app.Service[0].Name = proto.String("MonitorService")
	app.Service[0].Method = nil
	opts := Options{GoOnly: true, IncludeFile: func(path string) bool { return path == app.GetName() }}
	fds := &pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{imported, app}}
	needs := &v2.EffectRequirements{Rpc: []string{"grpc.health.v1.Health.Check"}}
	proto.SetExtension(app.Service[0].Options, v2.E_Cell, &v2.CellOptions{Needs: needs})
	channel := &v2.ChannelSpec{
		Id: "probe", Src: &v2.EndpointRef{Cell: "app.MonitorService", Port: "probe"},
		Dst:         &v2.EndpointRef{Cell: "grpc.health.v1.Health", Port: "Check"},
		Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC, Transport: v2.WireTransport_WIRE_TRANSPORT_GRPC,
		MessageType: "grpc.health.v1.HealthCheckRequest",
	}
	topology := &v2.TopologySpec{Channels: []*v2.ChannelSpec{channel}}
	proto.SetExtension(app.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{Topology: topology}})
	model, err := ParseDescriptors(opts, fds)
	if err != nil {
		t.Fatal(err)
	}
	if violations := lint.CheckArchitecture(model.Arch, nil); len(violations) > 0 {
		t.Fatal(violations)
	}
	root := t.TempDir()
	if err := model.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	src := assertValidGo(t, filepath.Join(root, "internal/biz/arch_effects_gen.go"))
	if len(model.Services) != 1 || len(model.Services[0].ServiceDeps) != 0 ||
		!strings.Contains(src, "BindCheckGRPC") || strings.Contains(src, "Watch") || strings.Contains(src, "ListHandler") || strings.Contains(src, "HealthClient") {
		t.Fatalf("wrong binding:\n%s", src)
	}
	runEffectFixture(t, root, "health_test.go")
	for name, change := range map[string]func(*v2.ChannelSpec){
		"wrong method":    func(ch *v2.ChannelSpec) { ch.Dst.Port = "Watch" },
		"wrong type":      func(ch *v2.ChannelSpec) { ch.MessageType = "grpc.health.v1.HealthCheckResponse" },
		"wrong transport": func(ch *v2.ChannelSpec) { ch.Transport = v2.WireTransport_WIRE_TRANSPORT_KAFKA_NATS },
		"backpressure": func(ch *v2.ChannelSpec) {
			ch.Backpressure = &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 1}
		},
		"shared":    func(ch *v2.ChannelSpec) { ch.Locality = v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM },
		"implicit":  func(ch *v2.ChannelSpec) { topology.Channels = nil },
		"ambiguous": func(ch *v2.ChannelSpec) { ch.Id = "another"; topology.Channels = append(topology.Channels, channel) },
	} {
		t.Run(name, func(t *testing.T) {
			topology.Channels = []*v2.ChannelSpec{proto.CloneOf(channel)}
			change(topology.Channels[0])
			if _, err := ParseDescriptors(opts, fds); err == nil {
				t.Fatal("invalid imported effect accepted")
			}
		})
	}
}
