package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestArchitectureOwnershipAndRemoval(t *testing.T) {
	root := t.TempDir()
	cell := &archir.Cell{Concurrency: archir.ConcurrencySpec{
		Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER,
	}}
	proj := &ProjectModel{Services: []*ServiceModel{{Cell: cell, Resource: "Audit", Slug: "audit"}}}
	if err := proj.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "biz")
	runtimePath := filepath.Join(dir, "arch_runtime_gen.go")
	raw, err := os.ReadFile(runtimePath)
	if err != nil || !strings.Contains(string(raw), "func NewAuditSupervisor") || strings.Contains(string(raw), "go-streams") {
		t.Fatalf("unexpected single-writer projection: %v\n%s", err, raw)
	}
	owned := []string{"arch_lifecycle_gen.go", "arch_contract_gen_test.go"}
	for _, name := range owned {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	const custom = "package biz\n// Custom architecture.\n"
	if err := os.WriteFile(runtimePath, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := proj.generateArchitecture(GoOutput{Root: root}, ""); err == nil || !strings.Contains(err.Error(), runtimePath) {
		t.Fatalf("expected ownership conflict, got %v", err)
	}
	cell.Concurrency = archir.ConcurrencySpec{}
	if err := proj.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range owned {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("obsolete %s retained: %v", name, err)
		}
	}
	if raw, err := os.ReadFile(runtimePath); err != nil || string(raw) != custom {
		t.Fatalf("custom file changed: %v\n%s", err, raw)
	}
}

func TestGeneratedActorPortPolicies(t *testing.T) {
	input := func(kind sfarchv2.BackpressureKind, capacity uint32) archir.PortDecl {
		return archir.PortDecl{
			Direction: sfarchv2.PortDirection_PORT_DIRECTION_IN, Interaction: sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
			Backpressure: archir.BackpressureSpec{Kind: kind, Capacity: capacity},
		}
	}
	drop := input(sfarchv2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, 1)
	block := input(sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, 3)
	output, rpc := block, block
	output.Direction = sfarchv2.PortDirection_PORT_DIRECTION_OUT
	rpc.RPC = "Submit"
	model := &ProjectModel{Services: []*ServiceModel{
		{Resource: "Books", Cell: &archir.Cell{
			Concurrency: archir.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED},
			Ports:       []archir.PortDecl{output, drop, rpc},
		}},
		{Resource: "Audit", Cell: &archir.Cell{
			Concurrency: archir.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
			Ports:       []archir.PortDecl{block},
		}},
	}}
	root := t.TempDir()
	if err := model.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(root, "internal/biz/arch_runtime_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mailboxCapacity = 1", "mailboxCapacity = 3", "newShardedRuntime(sup, 4, mailboxCapacity, true", "rt.dropNewest = false"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestArchitectureRingConstructorNames(t *testing.T) {
	bp := archir.BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC, Capacity: 16}
	proj := &ProjectModel{Arch: &archir.Architecture{Channels: []*archir.Channel{
		{ID: "reports-ready", Backpressure: bp},
		{ID: "reports.ready", Backpressure: bp},
	}}}
	if err := proj.validateRingConstructors(); err == nil || !strings.Contains(err.Error(), "NewReportsReadyRingBuffer") {
		t.Fatalf("expected constructor collision, got %v", err)
	}
	proj.Arch.Channels[1].ID = "reports:ready"
	if err := proj.validateRingConstructors(); err == nil {
		t.Fatal("expected invalid identifier error")
	}
}

func mixedApplication(lang sfarchv2.TargetLanguage) *descriptorpb.FileDescriptorSet {
	fds := syntheticArticleFDS()
	for _, fd := range fds.File {
		if len(fd.Service) == 0 {
			continue
		}
		if fd.Service[0].GetName() == "AuditService" {
			proto.SetExtension(fd.Service[0].Options, sfarchv2.E_Cell, &sfarchv2.CellOptions{
				Deployment:  &sfarchv2.DeploymentSpec{Unit: "audit", Language: lang},
				Concurrency: &sfarchv2.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
			})
		} else {
			proto.SetExtension(fd.Options, sfarchv2.E_FileArch, &sfarchv2.FileArchOptions{Manifest: &sfarchv2.ArchitectureManifest{
				Topology: &sfarchv2.TopologySpec{Channels: []*sfarchv2.ChannelSpec{
					{
						Id: "rpc", Src: &sfarchv2.EndpointRef{Cell: "article.v1.ArticleService", Port: "audit_call"},
						Dst:         &sfarchv2.EndpointRef{Cell: "audit.v1.AuditService", Port: "Record"},
						Interaction: sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC,
						Transport:   sfarchv2.WireTransport_WIRE_TRANSPORT_GRPC,
					},
					{
						Id: "incoming", Src: &sfarchv2.EndpointRef{Cell: "external", Port: "events"},
						Dst:          &sfarchv2.EndpointRef{Cell: "audit.v1.AuditService", Port: "Record"},
						Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
						Transport:    sfarchv2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER,
						Backpressure: &sfarchv2.BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC, Capacity: 8},
					},
				}},
			}})
		}
	}
	return fds
}

func TestGoProjectionRespectsRemoteClients(t *testing.T) {
	const goLang = sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO
	const tsLang = sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	for _, lang := range []sfarchv2.TargetLanguage{goLang, tsLang} {
		t.Run(lang.String(), func(t *testing.T) {
			fds := mixedApplication(lang)
			opts := Options{GoModule: "example.com/demo"}
			all, err := ParseDescriptors(opts, fds)
			if err != nil {
				t.Fatal(err)
			}
			if len(all.Services) != 2 || !all.NeedsSuture() || !all.NeedsDisruptor() {
				t.Fatalf("custom templates lost architecture metadata: %+v", all)
			}

			opts.GoOnly = true
			app, err := ParseDescriptors(opts, fds)
			if err != nil {
				t.Fatal(err)
			}
			localAudit := lang == goLang
			if (len(app.Services) == 2) != localAudit || app.NeedsSuture() != localAudit || app.NeedsDisruptor() != localAudit {
				t.Fatalf("unexpected Go artifacts for %s: %+v", lang, app)
			}
			if len(app.RemoteRPCs) != 1 || app.RemoteRPCs[0].ID != "rpc" {
				t.Fatalf("missing remote client requirement: %+v", app.RemoteRPCs)
			}
			svc := app.PublicServices()[0]
			if len(svc.ServiceDeps) != 0 || len(svc.ExternalDeps) != 1 || svc.ExternalDeps[0] != "audit.v1.AuditService" {
				t.Fatalf("remote dependency wired locally: %+v", svc)
			}

			root := t.TempDir()
			opts.GoOnly = false // Generate must select the Go projection on its own.
			if err := Generate(root, opts, fds); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"audit.go", "arch_runtime_gen.go", "arch_lifecycle_gen.go"} {
				if fileExists(filepath.Join(root, "internal/biz", name)) != localAudit {
					t.Errorf("unexpected generated %s for %s", name, lang)
				}
			}
			src, err := os.ReadFile(filepath.Join(root, "internal/biz/article.go"))
			if err != nil || strings.Contains(string(src), "*AuditUsecase") {
				t.Fatalf("remote service injected directly: %v\n%s", err, src)
			}
		})
	}
}
