package cli

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestProofAPIModuleRoots(t *testing.T) {
	for _, layout := range []protoLayout{standardProto, legacyApp, legacySchema} {
		t.Run(layout.api, func(t *testing.T) {
			root := t.TempDir()
			for _, file := range []string{"a.proto", "a/nested.proto", ".hidden/only_messages.proto", "notes.md", "v1/app.pb.go"} {
				putFixture(t, root, layout.api+"/"+file, "")
			}
			putFixture(t, root, layout.deps+"/lib/v1/types.proto", "")
			putFixture(t, root, layout.conf+"/conf.proto", "")
			got, err := proofAPIFiles(root)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, []string{".hidden/only_messages.proto", "a.proto", "a/nested.proto"}) {
				t.Fatalf("wrong API roots: %q", got)
			}
		})
	}
}

func TestProofRejectSkippedDirectoryLink(t *testing.T) {
	root := t.TempDir()
	putFixture(t, root, "proto/api/main.proto", "")
	putFixture(t, root, "shared/v1/additional.proto", "")
	if err := os.Symlink(filepath.Join(root, "shared"), filepath.Join(root, "proto/api/link")); err != nil {
		t.Skipf("requires directory symlinks: %v", err)
	}
	if _, err := proofAPIFiles(root); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("silently skipped the linked API: %v", err)
	}
}

func TestProofDetectsExcludedAPIFile(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	root := t.TempDir()
	putFixture(t, root, "sf.yaml", "name: app\ntarget: typescript\n")
	putFixture(t, root, "proto/third_party/shared/v1/types.proto", `syntax = "proto3"; package shared.v1;
message Row {}
service RemoteService { rpc Fetch(Row) returns (Row); }
`)
	putFixture(t, root, "proto/api/visible/v1/main.proto", `syntax = "proto3"; package visible.v1;
import "shared/v1/types.proto";
service AppService { rpc Read(shared.v1.Row) returns (shared.v1.Row); }
`)
	putFixture(t, root, "proto/api/hidden/v1/second.proto", `syntax = "proto3"; package hidden.v1;
message Record {}
service SecondService { rpc Read(Record) returns (Record); }
`)
	putFixture(t, root, "proto/api/dto/v1/message.proto", `syntax = "proto3"; package dto.v1; message State {}`)
	const standard = "version: v2\nmodules:\n  - path: proto/third_party\n  - path: proto/api\n"
	putFixture(t, root, "buf.yaml", standard)
	opts := proveOptions{dir: root}
	p, _, err := opts.projection()
	if err != nil {
		t.Fatal(err)
	}
	roots := []string{"dto/v1/message.proto", "hidden/v1/second.proto", "visible/v1/main.proto"}
	if got := slices.Sorted(maps.Keys(p.Contract.Files)); !slices.Equal(got, roots) || p.Cells != 2 {
		t.Fatalf("expected API roots and two services, got %q and %d", got, p.Cells)
	}
	// Buf still produces a well-formed descriptor set with a valid service
	// in both cases. Iterating only that set cannot reveal either omission.
	for _, dir := range []string{"hidden", "dto"} {
		putFixture(t, root, "buf.yaml", standard+"    excludes: [proto/api/"+dir+"]\n")
		_, _, err := opts.projection()
		if err == nil || !strings.Contains(err.Error(), dir+"/v1/") || !strings.Contains(err.Error(), "descriptor set") {
			t.Fatalf("missing %s was not reported: %v", dir, err)
		}
	}
	// The missing file's name can reappear in the FDS as an import,
	// this time with only a message and no SecondService.
	putFixture(t, root, "buf.yaml", standard+"    excludes: [proto/api/hidden]\n")
	putFixture(t, root, "proto/third_party/hidden/v1/second.proto", `syntax = "proto3"; package hidden.v1; message Record {}`)
	putFixture(t, root, "proto/api/visible/v1/main.proto", `syntax = "proto3"; package visible.v1;
import "hidden/v1/second.proto";
service AppService { rpc Read(hidden.v1.Record) returns (hidden.v1.Record); }
`)
	if _, _, err := opts.projection(); err == nil || !strings.Contains(err.Error(), "missing direct Buf API input \"hidden/v1/second.proto\"") {
		t.Fatalf("a dependency took the place of an excluded source: %v", err)
	}
}

func TestProofMaterializedInputs(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	const (
		files    = "version: v2\nmodules:\n  - path: proto/api\n"
		withDeps = "version: v2\nmodules:\n  - path: proto/third_party\n  - path: proto/api\n"
		shared   = "shared/v1/types.proto"
		row      = `syntax = "proto3"; package shared.v1; message Row { string text = 1; }`
	)
	project := func(t *testing.T, target string) string {
		t.Helper()
		dir := t.TempDir()
		putFixture(t, dir, "sf.yaml", "name: app\ntarget: "+target+"\ngo_module: example.com/app\ndb: none\n")
		putFixture(t, dir, "buf.yaml", files)
		putFixture(t, dir, "proto/api/"+shared, row)
		putFixture(t, dir, "proto/api/app/v1/main.proto", `syntax = "proto3"; package app.v1;
import "shared/v1/types.proto";
service MainService { rpc Read(shared.v1.Row) returns (shared.v1.Row); }
`)
		return dir
	}
	p, _, err := (proveOptions{dir: project(t, targetTypeScript)}).projection()
	if err != nil {
		t.Fatal(err)
	}
	peer, err := p.Retarget((&ProjectConfig{Target: targetGo}).language())
	if err != nil {
		t.Fatal(err)
	}
	// A mismatch must stop the shared --generated / --peer / verify --prove
	// path before it reads topology or executes any application code.
	t.Run("excluded extra local service", func(t *testing.T) {
		dir := project(t, targetTypeScript)
		putFixture(t, dir, "proto/api/hidden/v1/extra.proto", `syntax = "proto3"; package hidden.v1;
message Item {}
service ExtraService { rpc Read(Item) returns (Item); }`)
		putFixture(t, dir, "buf.yaml", files+"    excludes: [proto/api/hidden]\n")
		if _, err := bindGenerated(t.Context(), dir, targetTypeScript, p); err == nil || !strings.Contains(err.Error(), `materialized model: API input "hidden/v1/extra.proto"`) {
			t.Fatalf("an excluded service escaped the input check: %v", err)
		}
	})
	t.Run("excluded local file replaced by import on peer", func(t *testing.T) {
		dir := project(t, targetGo)
		putFixture(t, dir, "proto/api/"+shared, `syntax = "proto3"; package shared.v1; message Row { bool changed = 1; }`)
		putFixture(t, dir, "proto/third_party/"+shared, row)
		putFixture(t, dir, "buf.yaml", withDeps+"    excludes: [proto/api/shared]\n")
		if _, err := bindGenerated(t.Context(), dir, targetGo, peer); err == nil || !strings.Contains(err.Error(), `materialized model: missing direct Buf API input "shared/v1/types.proto"`) {
			t.Fatalf("a dependency masqueraded as an API root: %v", err)
		}
	})
	t.Run("message-only input moved to dependency", func(t *testing.T) {
		dir := project(t, targetTypeScript)
		if err := os.Remove(filepath.Join(dir, "proto/api", shared)); err != nil {
			t.Fatal(err)
		}
		putFixture(t, dir, "proto/third_party/"+shared, row)
		putFixture(t, dir, "buf.yaml", withDeps)
		if _, err := bindGenerated(t.Context(), dir, targetTypeScript, p); err == nil || !strings.Contains(err.Error(), "materialized model: FileToGenerate mismatch") {
			t.Fatalf("a changed root set escaped the input check: %v", err)
		}
	})
}

func TestProofMaterializedOptionImport(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	dir := t.TempDir()
	putFixture(t, dir, "sf.yaml", "name: app\ntarget: typescript\n")
	putFixture(t, dir, "buf.yaml", "version: v2\nmodules:\n  - path: proto/third_party\n  - path: proto/api\n")
	putFixture(t, dir, "proto/api/app/v1/main.proto", `edition = "2024";
package app.v1;
import option "defs/v1/meta.proto";
message Record {}
service AppService {
  option (defs.v1.doc) = "description";
  rpc Get(Record) returns (Record);
}`)
	const path = "proto/third_party/defs/v1/meta.proto"
	const option = `syntax = "proto2";
package defs.v1;
import "google/protobuf/descriptor.proto";
extend google.protobuf.ServiceOptions { optional string doc = 50999 [default = "original"]; }`
	putFixture(t, dir, path, option)
	p, _, err := (proveOptions{dir: dir}).projection()
	if err != nil {
		t.Fatal(err)
	}
	check := func() error {
		fds, _, err := proofDescriptors(dir, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return checkMaterialized(p, fds, dir)
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	// Edition 2024 keeps this import out of the ordinary dependency list.
	// The explicit option value and the entire API descriptor stay unchanged.
	putFixture(t, dir, path, strings.Replace(option, "original", "changed", 1))
	if err := check(); err == nil || !strings.Contains(err.Error(), "defs/v1/meta.proto") {
		t.Fatalf("option-only dependency change went undetected: %v", err)
	}
}

func TestRequireBindingsRejectsUnwiredProject(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	dir := t.TempDir()
	putFixture(t, dir, "sf.yaml", "name: app\ntarget: typescript\n")
	// A numeric key is valid for a custom partitioner, but does not receive
	// the generated string-keyed mailbox.
	const schema = `syntax = "proto3";
package probe.v1;
import "sf/arch/v2/arch.proto";
message Command { uint64 id = 1; }
message State { uint32 count = 1; }
service BoxService {
  option (sf.arch.v2.cell) = {
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE state_message: "probe.v1.State" }
    concurrency: { model: CONCURRENCY_MODEL_PARTITIONED_SHARDED partition_key_expr: "msg.id" shard_count: 8 }
    ports: [{ port_name: "in" direction: PORT_DIRECTION_IN message_type: "probe.v1.Command" interaction: INTERACTION_KIND_ASYNC_MESSAGE }]
  };
}`
	const path = "proto/api/probe/v1/box.proto"
	putFixture(t, dir, path, schema)
	cmd := newProveCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs([]string{"--dir", dir, "--require-bindings"})
	if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "without a generated RPC or typed worker binding: probe.v1.BoxService") {
		t.Fatalf("expected the unbound cell to be rejected: %v", err)
	}
	putFixture(t, dir, path, strings.Replace(schema, "uint64 id", "string id", 1))
	opts := proveOptions{dir: dir, requireBindings: true}
	p, _, err := opts.projection()
	if err != nil {
		t.Fatal(err)
	}
	if err := opts.checkBindings(p, "model"); err != nil || len(p.Actors) != 1 {
		t.Fatalf("expected a typed mailbox after changing the key to string, got %d: %v", len(p.Actors), err)
	}
}

func TestProofProjectInputLayouts(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	for _, layout := range []protoLayout{standardProto, legacySchema, legacyApp} {
		t.Run(layout.api, func(t *testing.T) {
			dir := t.TempDir()
			putFixture(t, dir, "sf.yaml", "name: source\ntarget: typescript\n")
			if layout == legacyApp {
				putFixture(t, dir, "buf.yaml", "version: v2\nmodules:\n  - path: api\n")
			}
			const entry = "notes/v1/read.proto"
			putFixture(t, dir, layout.api+"/"+entry, `syntax = "proto3"; package notes.v1;
message Note {}
service NoteService { rpc Read(Note) returns (Note); }
`)
			p, _, err := (proveOptions{dir: dir}).projection()
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(p.Contract.Files, map[string]bool{entry: true}) {
				t.Fatalf("wrong module roots: %v", p.Contract.Files)
			}
		})
	}
}

func TestProofExplicitAndDefaultDescriptorInputs(t *testing.T) {
	fds := &descriptorpb.FileDescriptorSet{}
	for _, pkg := range []string{"lib", "local", "types"} {
		fd := &descriptorpb.FileDescriptorProto{
			Name: proto.String(pkg + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Row")}},
		}
		if pkg != "types" {
			fd.Service = []*descriptorpb.ServiceDescriptorProto{{
				Name: proto.String("LookupService"), Method: []*descriptorpb.MethodDescriptorProto{{
					Name: proto.String("Read"), InputType: proto.String("." + pkg + ".Row"), OutputType: proto.String("." + pkg + ".Row"),
				}},
			}}
		}
		fds.File = append(fds.File, fd)
	}
	data, err := proto.Marshal(fds)
	if err != nil {
		t.Fatal(err)
	}
	input := putFixture(t, t.TempDir(), "api.binpb", string(data))
	for _, tc := range []struct {
		flags, roots []string
		cells        int
	}{
		{nil, []string{"lib.proto", "local.proto", "types.proto"}, 2},
		{[]string{"types.proto", "local.proto"}, []string{"local.proto", "types.proto"}, 1},
	} {
		opts := proveOptions{input: input, files: tc.flags}
		p, _, err := opts.projection()
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(p.Contract.Files)); !slices.Equal(got, tc.roots) || p.Cells != tc.cells {
			t.Fatalf("flags %q produced roots %q and %d services", tc.flags, got, p.Cells)
		}
		// An omitted DTO-only input does not change the service count.
		delete(p.Contract.Files, "types.proto")
		if err := p.SetInputs(tc.roots); err == nil || !strings.Contains(err.Error(), "types.proto") {
			t.Fatalf("semantic reader omission went undetected: %v", err)
		}
	}
}
