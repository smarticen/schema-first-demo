package semantics

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/archir"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

const goTarget = v2.TargetLanguage_TARGET_LANGUAGE_GO

func pipelineSource(t *testing.T) *descriptorpb.FileDescriptorSet {
	t.Helper()
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires Buf")
	}
	out := filepath.Join(t.TempDir(), "model.binpb")
	cmd := exec.CommandContext(t.Context(), "buf", "build", "--config", "tests/buf.architecture.yaml",
		"--path", "proto/testdata/pipeline/v1/pipeline.proto", "--as-file-descriptor-set", "-o", out)
	cmd.Dir = "../.."
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err = proto.Unmarshal(raw, &fds); err != nil {
		t.Fatal(err)
	}
	return &fds
}

// Corrupt the shared IR, so a generator and proof emitter trusting the same
// plan would both be wrong in precisely the same way.
func TestIndependentSourceRejectsIRDrift(t *testing.T) {
	fd := pipelineSource(t)
	for name, change := range map[string]func(*archir.Architecture){
		"missing cell":      func(a *archir.Architecture) { a.Cells = a.Cells[1:] },
		"invented behavior": func(a *archir.Architecture) { a.Cells[0].Behavior = &v2.BehaviorSpec{Initial: "other"} },
		"misplaced service": func(a *archir.Architecture) { a.Cells[0].Deployment.Unit = "other" },
		"queue inheritance changed": func(a *archir.Architecture) {
			p := &a.Cells[0].Ports[0].Backpressure
			*p = archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED}
		},
		"persisted state": func(a *archir.Architecture) { a.Cells[0].State.WALEnabled = true },
		"external state": func(a *archir.Architecture) {
			a.Cells[0].State.AccessMode = v2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE
		},
		"lost message":         func(a *archir.Architecture) { delete(a.AllMessages, "pipeline.v1.BatchRef") },
		"port switched":        func(a *archir.Architecture) { a.Cells[0].Ports[0].Name = "other" },
		"missing port":         func(a *archir.Architecture) { a.Cells[0].Ports = nil },
		"shard count":          func(a *archir.Architecture) { a.Cells[0].Concurrency.ShardCount = 1 },
		"kernel contract":      func(a *archir.Architecture) { a.Cells[0].KernelContract = "other" },
		"restarts":             func(a *archir.Architecture) { a.Cells[0].Supervision.MaxRestarts = 4 },
		"dropped edge":         func(a *archir.Architecture) { a.Channels = a.Channels[1:] },
		"direct became remote": func(a *archir.Architecture) { a.Channels[0].Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC },
		"reversed endpoints":   func(a *archir.Architecture) { c := a.Channels[0]; c.Dst, c.Src = c.Src, c.Dst },
		"weakened delivery":    func(a *archir.Architecture) { a.Channels[1].Delivery = 0 },
		"wrong input policy": func(a *archir.Architecture) {
			a.CellByFullName["pipeline.v1.InspectService"].Ports[0].Backpressure.Capacity++
		},
		"equal budget": func(a *archir.Architecture) {
			a.Cells[0].Concurrency.Parallelism--
			a.Cells[1].Concurrency.Parallelism++
		},
		"missing pipeline": func(a *archir.Architecture) {
			a.Cells[1].Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_STATELESS_PARALLEL
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, err := archir.Build(fd)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = Check(fd, goTarget, nil, a); err != nil {
				t.Fatal(err)
			}
			change(a)
			if _, err = Check(fd, goTarget, nil, a); err == nil || !strings.Contains(err.Error(), "descriptor/IR mismatch") {
				t.Fatalf("accepted drift: %v", err)
			}
		})
	}
}

func TestProjectionUsesInputRootsAndBothEventOptions(t *testing.T) {
	api := &descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("demo"), Syntax: proto.String("proto3")}
	makeService := func(name string) *descriptorpb.ServiceDescriptorProto {
		s := &descriptorpb.ServiceDescriptorProto{Name: proto.String(name), Options: new(descriptorpb.ServiceOptions)}
		api.Service = append(api.Service, s)
		return s
	}
	a, b := makeService("A"), makeService("B")
	old := &v1.ServiceOptions{DependsOn: []string{"demo.B", "mq:jobs"}}
	proto.SetExtension(a.Options, v1.E_Service, old)
	proto.SetExtension(a.Options, v2.E_Cell, &v2.CellOptions{DependsOn: []string{"demo.B", "cache:repo"}})
	api.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Job")}, {Name: proto.String("Batch")}}
	op := new(descriptorpb.MethodOptions)
	a.Method = []*descriptorpb.MethodDescriptorProto{{Name: proto.String("Run"), InputType: proto.String(".demo.Job"), OutputType: proto.String(".demo.Job"), Options: op}}
	proto.SetExtension(op, v1.E_Method, &v1.MethodOptions{EmitsEvents: []string{"demo.Job"}})
	proto.SetExtension(op, v2.E_Port, &v2.PortOptions{EmitsEvents: []string{"demo.Job", "demo.Batch"}})
	proto.SetExtension(b.Options, v1.E_Service, &v1.ServiceOptions{ConsumesEvents: []string{"demo.Job", "demo.Batch"}})
	ignored := &descriptorpb.FileDescriptorProto{Name: proto.String("other.proto"), Package: proto.String("extra"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Foreign")}}}
	fd := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{ignored, api}}
	input := func(p string) bool { return p == "a.proto" }
	model, err := archir.BuildForInputs(fd, goTarget, input)
	if err != nil {
		t.Fatal(err)
	}
	src, err := Check(fd, goTarget, input, model)
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Cells) != 2 || len(src.Links) != 3 || src.Explicit != 0 || src.Links[0].Interaction != 1 || src.Links[1].MessageType != "demo.Batch" || src.Links[2].MessageType != "demo.Job" {
		t.Fatalf("projection: %+v", src.Links)
	}
	model.Channels = slices.Delete(model.Channels, 2, 3)
	if _, err = Check(fd, goTarget, input, model); err == nil {
		t.Fatal("accepted dropped event")
	}
}

func TestCompareResolvesExtensionRepresentations(t *testing.T) {
	file := &descriptorpb.FileDescriptorProto{Name: proto.String("item.proto"), Package: proto.String("demo"), Syntax: proto.String("proto3"),
		Dependency: []string{"sf/arch/v2/arch.proto"}, Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Store"), Options: new(descriptorpb.ServiceOptions)}}}
	cell := &v2.CellOptions{Internal: true, Meta: map[string]string{"one": "a", "two": "b"}}
	proto.SetExtension(file.Service[0].Options, v2.E_Cell, cell)
	src := &Source{Descriptors: &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto),
		protodesc.ToFileDescriptorProto(v2.File_sf_arch_v2_arch_proto), file,
	}}}
	raw, err := proto.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	opaque := new(descriptorpb.FileDescriptorProto)
	opts := proto.UnmarshalOptions{Resolver: new(protoregistry.Types)}
	if err = opts.Unmarshal(raw, opaque); err != nil {
		t.Fatal(err)
	}
	if proto.Equal(file, opaque) {
		t.Fatal("test needs different representations")
	}
	opaque.Options = &descriptorpb.FileOptions{GoPackage: proto.String("managed.example/api/v1")}
	if err = src.CompareFile(file, opaque); err != nil {
		t.Fatal(err)
	}
	cell.Internal = false
	if err = src.CompareFile(file, opaque); err == nil {
		t.Fatal("ignored changed custom option")
	}
}

func TestPolicyDefaultsAndOverlay(t *testing.T) {
	m := &descriptorpb.MethodDescriptorProto{Options: new(descriptorpb.MethodOptions)}
	if p := MethodPolicy(m); !p.Public {
		t.Fatal("omission must not create an auth requirement")
	}
	proto.SetExtension(m.Options, v1.E_Method, &v1.MethodOptions{Auth: &v1.AuthPolicy{}, Idempotent: true, TimeoutMs: 10, RateLimit: &v1.RateLimitPolicy{RequestsPerMinute: 10, Scope: "user"}})
	proto.SetExtension(m.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{TimeoutMs: 15, AuditLog: true}})
	if actual := MethodPolicy(m); !actual.Equal(Policy{TimeoutMS: 15, Idempotent: true, AuditLog: true, RateLimit: 10, RateScope: "user"}) {
		t.Errorf("wrong overlay: %+v", actual)
	}
}

func TestServiceCacheEffects(t *testing.T) {
	owner := &Service{Descriptor: &descriptorpb.ServiceDescriptorProto{}}
	add := func(name string, rule *annotations.HttpRule) *descriptorpb.MethodDescriptorProto {
		m := &descriptorpb.MethodDescriptorProto{Name: proto.String(name), Options: new(descriptorpb.MethodOptions)}
		if rule != nil {
			proto.SetExtension(m.Options, annotations.E_Http, rule)
		}
		owner.Descriptor.Method = append(owner.Descriptor.Method, m)
		return m
	}
	read := add("Read", nil)
	add("List", &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/v1/list"}})
	add("Head", &annotations.HttpRule{Pattern: &annotations.HttpRule_Custom{Custom: &annotations.CustomHttpPattern{Kind: "HEAD", Path: "/v1/info"}}})
	add("Write", &annotations.HttpRule{Pattern: &annotations.HttpRule_Post{Post: "/v1/update"}})
	add("Send", nil)
	for name, p := range owner.Policies() {
		if p.InvalidatesCache {
			t.Fatalf("no cache to invalidate in %s", name)
		}
	}
	proto.SetExtension(read.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Cache: &v2.CachePolicySpec{TtlSeconds: 10}}})
	for name, p := range owner.Policies() {
		if p.InvalidatesCache != (name == "Write" || name == "Send") {
			t.Errorf("wrong cache effect on %s: %+v", name, p)
		}
	}
}
