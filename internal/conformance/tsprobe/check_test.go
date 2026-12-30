package tsprobe

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Pin every identity in the fixture, including each occurrence of a repeated
// permission. A valid token with no grants is distinct from no token at all.
func checkAccessTrials(t *testing.T, got []semantics.AccessTrial) {
	t.Helper()
	var want []semantics.AccessTrial
	add := func(service, method string, auth bool, permissions, roles []string, validations, code int, reason string) {
		want = append(want, semantics.AccessTrial{
			Service: service, Method: method, Authenticated: auth, Permissions: permissions, Roles: roles,
			Validations: validations, Code: code, Reason: reason,
		})
	}
	const extra, todo = "extra.v1.ExtraService", "todo.v1.TodoService"
	// Occupy the first two candidate names across both lists. Replacing a
	// repeated permission must preserve the count and replace all copies.
	const other = "sf_probe_other__"
	all := []string{"box:read", "sf_probe_other", "box:read"}
	roles := []string{"sf_probe_other_", "admin"}
	// admin would restore both permissions via reader. Keep the other alternative.
	remaining := roles[:1]
	add(extra, "Class", false, nil, nil, 1, 3, "VALIDATOR")
	add(extra, "Echo", false, nil, nil, 0, 16, "UNAUTHENTICATED")
	add(extra, "Echo", true, []string{"sf_probe_other"}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, []string{other, "sf_probe_other", other}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, []string{"box:read", "box:read"}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, []string{"box:read", other, "box:read"}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, []string{"sf_probe_other"}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, []string{other, "sf_probe_other", other}, remaining, 0, 7, "PERMISSION_DENIED")
	add(extra, "Echo", true, all, nil, 0, 7, "ROLE_DENIED")
	add(extra, "Echo", true, all, []string{other}, 0, 7, "ROLE_DENIED")
	add(extra, "Echo", true, all, []string{"sf_probe_other_"}, 1, 3, "VALIDATOR")
	add(extra, "Echo", true, all, []string{"admin"}, 1, 3, "VALIDATOR")
	add(extra, "Echo", true, nil, []string{"admin"}, 1, 3, "VALIDATOR")
	add(extra, "Echo", true, nil, []string{"reader"}, 0, 7, "ROLE_DENIED")
	add(extra, "Echo", true, nil, []string{"sf_probe_other_"}, 0, 7, "PERMISSION_DENIED")
	add(extra, "Upload", false, nil, nil, 0, 16, "UNAUTHENTICATED")
	add(extra, "Upload", true, nil, nil, 1, 3, "VALIDATOR")
	declared := []string{"admin", "reader", "sf_probe_other_"}
	for _, role := range declared {
		add(extra, "Upload", true, nil, []string{role}, 1, 3, "VALIDATOR")
	}
	for _, method := range []string{"CreateTodo", "DeleteTodo", "GetTodo", "ListTodos", "SyncTodos", "UpdateTodo", "WatchTodos"} {
		if method == "ListTodos" || method == "WatchTodos" {
			add(todo, method, false, nil, nil, 1, 3, "VALIDATOR")
			continue
		}
		permission := "todo:write"
		if method == "GetTodo" {
			permission = "todo:read"
		}
		add(todo, method, false, nil, nil, 0, 16, "UNAUTHENTICATED")
		add(todo, method, true, nil, nil, 0, 7, "PERMISSION_DENIED")
		add(todo, method, true, []string{"sf_probe_other"}, nil, 0, 7, "PERMISSION_DENIED")
		add(todo, method, true, []string{permission}, nil, 1, 3, "VALIDATOR")
		for _, role := range declared {
			add(todo, method, true, nil, []string{role}, 0, 7, "PERMISSION_DENIED")
		}
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d access trials, observed %d", len(want), len(got))
	}
	for i, w := range want {
		g := got[i]
		if g.Service != w.Service || g.Method != w.Method || g.Authenticated != w.Authenticated ||
			!slices.Equal(g.Permissions, w.Permissions) || !slices.Equal(g.Roles, w.Roles) ||
			g.Validations != w.Validations || g.Code != w.Code || g.Reason != w.Reason {
			t.Fatalf("access trial %d: want %+v, got %+v", i, w, g)
		}
	}
}

// Exercise the actual TS compiler, Protobuf-ES and Connect. Change both
// source and output so a stale-build check alone cannot catch regressions.
func TestGeneratedTypeScript(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, npm and Node.js")
	}
	run := func(dir, tool string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), tool, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", tool, args, err, out)
		}
	}
	read := func(path string) string {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	tmp := t.TempDir()
	app, sf := filepath.Join(tmp, "app"), filepath.Join(tmp, "sf")
	out := filepath.Join(tmp, "out")
	web := filepath.Join(out, "web")
	run("../../..", "go", "build", "-o", sf, "./cmd/sf")
	run(tmp, sf, "new", app, "--target", "typescript")
	run(app, sf, "add", "resource", "todo", "--fields", "title:string")
	// Exercise public and authenticated calls, plus both response stream
	// shapes, on the temporary contract used by the dispatch probes.
	todo := filepath.Join(app, "proto/api/todo/v1/todo.proto")
	api := strings.Replace(read(todo), "idempotent: true", "idempotent: true timeout_ms: 5000", 1)
	api = strings.Replace(api, `permissions: ["todo:read"]`, "public: true", 1)
	write(todo, strings.Replace(api, "\n}", `
  rpc WatchTodos(ListTodosRequest) returns (stream Todo) {
    option (sf.arch.v2.port) = { policy: { auth: { public: true } } };
  }
  rpc SyncTodos(stream UpdateTodoRequest) returns (stream Todo) {
    option (sf.arch.v2.port) = { policy: { auth: { permissions: ["todo:write"] } } };
  }
}`, 1))
	write(filepath.Join(app, "proto/api/pipeline/v1/pipeline.proto"), read("../../../proto/testdata/pipeline/v1/pipeline.proto"))
	write(filepath.Join(app, "proto/third_party/acme/v1/box.proto"), `syntax = "proto3";
package acme.v1;
import "google/protobuf/struct.proto";
message Box {
  message Item { string sku = 1; }
  enum State {
    option allow_alias = true;
    STATE_UNSPECIFIED = 0;
    STATE_READY = 1;
    STATE_DEFAULT = 0;
  }
  enum Reserved { RESERVED_UNSPECIFIED = 0; }
  string label = 1;
  optional string note = 2;
  map<string, uint64> counts = 3;
  oneof value { string tag = 4; int32 flags = 5; }
  State status = 6;
  int64 revision = 7;
  repeated Item items = 8;
  google.protobuf.Struct metadata = 9;
  repeated float weights = 10;
  repeated sint64 deltas = 11 [packed = false];
  map<bool, double> values = 12;
  Reserved reserved_value = 13;
  repeated Reserved reserved_many = 14;
  map<string, Reserved> reserved_map = 15;
}
service PrivateService { rpc Put(Box) returns (Box); }
`)
	write(filepath.Join(app, "proto/api/extra/v1/extra.proto"), `syntax = "proto3";
package extra.v1;
import "acme/v1/box.proto";
import "errors/errors.proto";
import "sf/arch/v2/arch.proto";
option (sf.arch.v2.file_arch) = {
  roles: [
    { name: "admin" inherits: ["reader"] },
    { name: "reader" permissions: ["box:read", "sf_probe_other"] },
    { name: "sf_probe_other_" }
  ]
};
enum SdkFault {
  option allow_alias = true;
  SDK_FAULT_UNSPECIFIED = 0;
  TEMPORARY = 1 [(errors.code) = 503, (sf.arch.v2.error_contract) = {
    message: "retry later", retryable: true, i18n_key: "extra.retry", fault_class: FAULT_CLASS_TRANSIENT
  }];
  TEMPORARY_ALIAS = 1 [(errors.code) = 503];
  INTERNAL_FAILURE = 2 [(errors.code) = 500, (sf.arch.v2.error_contract) = {
    message: "private failure text", i18n_key: "非 ASCII"
  }];
  UNMAPPED = 3 [(errors.code) = 422, (sf.arch.v2.error_contract) = {
    message: "private failure text", i18n_key: " padded "
  }];
  IDEMPOTENCY_CONFLICT = 4 [(errors.code) = 409];
  KEY_ONLY = 5 [(errors.code) = 400, (sf.arch.v2.error_contract) = { i18n_key: "extra.invalid" }];
  RETRY_ONLY = 6 [(errors.code) = 429, (sf.arch.v2.error_contract) = { retryable: true }];
  CLASS_ONLY = 7 [(errors.code) = 503, (sf.arch.v2.error_contract) = { fault_class: FAULT_CLASS_TRANSIENT }];
}
service ExtraService {
  rpc Class(acme.v1.Box) returns (acme.v1.Box);
  rpc Echo(acme.v1.Box) returns (acme.v1.Box) {
    option (sf.arch.v2.port) = {
      policy: { auth: { roles: ["sf_probe_other_", "admin"], permissions: ["box:read", "sf_probe_other", "box:read"] } }
    };
  }
  rpc Upload(stream acme.v1.Box) returns (acme.v1.Box) {
    option (sf.arch.v2.port) = { policy: { auth: {} } };
  }
}
`)
	run(app, sf, "add", "cell", "queue", "--paradigm", "sharded", "--shards", "8")
	run(app, sf, "add", "cell", "session", "--paradigm", "actor")
	run(app, sf, "add", "cell", "scoring", "--paradigm", "pipeline", "--workers", "3")
	run(app, sf, "generate", "--out", out)

	contract := func(app string) *semantics.Source {
		t.Helper()
		var fds descriptorpb.FileDescriptorSet
		if err := proto.Unmarshal([]byte(read(filepath.Join(app, ".sf/api.binpb"))), &fds); err != nil {
			t.Fatal(err)
		}
		src, err := semantics.Read(&fds, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, func(name string) bool {
			_, err := os.Stat(filepath.Join(app, "proto/api", name))
			return err == nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	src := contract(out)

	// A user module must not be run, even if it has top-level effects.
	for _, path := range []string{"server/cells/pipeline.v1.ComputeService", "server/handlers/extra.v1.ExtraService"} {
		for _, file := range []string{filepath.Join(web, path+".ts"), filepath.Join(web, ".build", path+".js")} {
			write(file, read(file)+"throw new Error(\"probe ran user code\");\n")
		}
	}
	for _, node := range []bool{true, false} {
		got, err := Check(t.Context(), web, src.Descriptors, src, node)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.SDK) != 10 || len(got.Browser) != 8 || got.SDK[0].Input != "acme.v1.Box" || !got.SDK[0].Policy.Public {
			t.Fatalf("incorrect client surface: %+v", got)
		}
		// checkFiles consumes its map and checkEndpoints sorts methods. The
		// separate Lean reader must retain the process's original evidence.
		var raw observation
		if err := json.Unmarshal(got.Raw, &raw); err != nil {
			t.Fatal(err)
		}
		t.Run("wire", func(t *testing.T) {
			refs, err := src.ReferencedTypes()
			if err != nil {
				t.Fatal(err)
			}
			codec, err := samples(src, refs)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := json.Marshal(codec.input)
			if err != nil || !bytes.Equal(got.WireRaw, expected) || len(codec.input["acme.v1.Box"]) == 0 {
				t.Fatalf("missing original wire challenges: %v", err)
			}
			if err := codec.check(raw.Wire); err != nil {
				t.Fatal(err)
			}
			box := codec.want["acme.v1.Box"]
			for _, tag := range []protoreflect.FieldNumber{6, 13} {
				if box.Get(box.Descriptor().Fields().ByNumber(tag)).Enum() != 1 {
					t.Fatalf("enum field %d collapsed to its implicit default", tag)
				}
			}
		})
		if len(raw.Files["acme/v1/box.proto"]) == 0 || len(raw.SDK) != 10 ||
			raw.SDK[4].Method != "ListTodos" || got.SDK[4].Method != "DeleteTodo" {
			t.Fatal("lost original descriptors or declaration order in raw probe output")
		}
		if len(got.Faults) != 10 || len(got.Responses) != 10 || !slices.Contains(got.Faults, semantics.Fault{
			Enum: "extra.v1.SdkFault", Name: "TEMPORARY", Reason: "TEMPORARY", Number: 1,
			Status: 503, GRPCCode: 14, Message: "retry later", I18nKey: "extra.retry", Retryable: true, FaultClass: 2,
		}) || !slices.Contains(got.Faults, semantics.Fault{
			Enum: "extra.v1.SdkFault", Name: "TEMPORARY_ALIAS", Reason: "TEMPORARY", Number: 1,
			Status: 503, GRPCCode: 14,
		}) {
			t.Fatal("missing compiled error metadata or incorrect alias reason")
		}
		if !slices.ContainsFunc(got.Descriptors, func(f *descriptorpb.FileDescriptorProto) bool {
			return f.GetName() == "acme/v1/box.proto" && len(f.Service) == 0 && len(f.MessageType) == 1
		}) {
			t.Fatal("missing observed imported DTO or private service leaked into its descriptor")
		}
		var wkts []string
		for _, f := range got.Descriptors {
			if strings.HasPrefix(f.GetName(), "google/protobuf/") {
				wkts = append(wkts, filepath.Base(f.GetName()))
			}
		}
		slices.Sort(wkts)
		if !slices.Equal(wkts, []string{"empty.proto", "field_mask.proto", "struct.proto", "timestamp.proto"}) {
			t.Fatalf("expected direct and transitive WKTs only, got %v", wkts)
		}
		if node && (len(got.Registered) != 10 || len(got.Routes) != 1 || len(got.Routes[0].Stages) != 3) ||
			!node && (got.Registered != nil || got.Routes != nil || got.Workers != nil || got.Access != nil) {
			t.Fatalf("incorrect server surface: %+v", got)
		}
		if node {
			checkAccessTrials(t, got.Access)
		} else {
			t.Run("standalone browser SDK", func(t *testing.T) {
				// A separate business directory gets just the SDK sources. Its
				// application owns node_modules two directories above the SDK.
				dir := filepath.Join(web, ".sf-build-test", "web")
				if err := os.CopyFS(dir, os.DirFS(filepath.Join(web, "src/gen"))); err != nil {
					t.Fatal(err)
				}
				result, err := CheckBrowserSDK(t.Context(), dir, src.Descriptors, src)
				if err != nil {
					t.Fatal(err)
				}
				var standalone observation
				if err := json.Unmarshal(result.Raw, &standalone); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(raw, standalone) || !bytes.Equal(got.WireRaw, result.WireRaw) {
					t.Fatal("standalone SDK evidence differs from browser project")
				}
				if _, err := os.Stat(filepath.Join(dir, ".build")); !os.IsNotExist(err) {
					t.Fatal("the SDK probe must compile in memory")
				}
				for _, tc := range []struct{ path, from, to, diagnostic string }{
					{"sdk.ts", "useBinaryFormat: true, ...options", "useBinaryFormat: false, ...options", "incorrect browser transport options"},
					{"acme/v1/box_pb.ts", "label: string;", "label: number;", "box_pb.ts: public type declaration changed"},
				} {
					path := filepath.Join(dir, tc.path)
					original := read(path)
					write(path, strings.Replace(original, tc.from, tc.to, 1))
					_, err := CheckBrowserSDK(t.Context(), dir, src.Descriptors, src)
					write(path, original)
					if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
						t.Fatalf("expected %q, got %v", tc.diagnostic, err)
					}
				}
			})
		}
		if node && !slices.Equal(got.Workers, []semantics.Worker{
			{Service: "queue.v1.QueueService", Input: "queue.v1.QueueCommand", State: "queue.v1.QueueState", Capacity: 256, Parallelism: 1, Shards: 8, KeyField: "key"},
			{Service: "scoring.v1.ScoringService", Input: "scoring.v1.ScoringCommand", Capacity: 256, Parallelism: 3, Shards: 1},
			{Service: "session.v1.SessionService", Input: "session.v1.SessionCommand", State: "session.v1.SessionState", Capacity: 256, Parallelism: 1, Shards: 1},
		}) {
			t.Fatalf("incorrect workers: %+v", got.Workers)
		}
	}
	const sdk, cells, registry = "src/gen/sdk", "server/gen/cells", "server/gen/registry"
	const query = "src/gen/todo/v1/todo-TodoService_connectquery"
	const box = "src/gen/acme/v1/box_pb"
	// Each edit type-checks and leaves all emitted JavaScript (including
	// fileDesc) untouched. Only comparing the public declarations catches it.
	for _, tc := range []struct{ name, from, to string }{
		{"scalar", "label: string;", "label: number;"},
		{"optional", "note?: string", "note: string"},
		{"map", "[key: string]: bigint", "[key: string]: string"},
		{"oneof", `case: "tag";`, `case: "name";`},
		{"enum", "status: Box_State;", "status: number;"},
		{"int64", "revision: bigint;", "revision: number;"},
		{"nested", "sku: string;", "sku: boolean;"},
		{"repeated", "items: Box_Item[];", "items: Box_Item;"},
	} {
		t.Run("erased "+tc.name, func(t *testing.T) {
			path := filepath.Join(web, box+".ts")
			original := read(path)
			write(path, strings.Replace(original, tc.from, tc.to, 1))
			t.Cleanup(func() { write(path, original) })
			if _, err := Check(t.Context(), web, src.Descriptors, src, false); err == nil || !strings.Contains(err.Error(), "box_pb.ts: public type declaration changed") {
				t.Fatalf("expected %s declaration mismatch, got %v", tc.name, err)
			}
		})
	}
	// A same-length field rename leaves the JS shape and SDK RPC names
	// unchanged. Only the reflected imported descriptor reveals this drift.
	_, data, _ := strings.Cut(read(filepath.Join(web, box+".ts")), `fileDesc("`)
	encoded, _, _ := strings.Cut(data, `"`)
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil {
		t.Fatal(err)
	}
	changed := base64.RawStdEncoding.EncodeToString(bytes.Replace(raw, []byte("label"), []byte("title"), 1))
	var renumbered descriptorpb.FileDescriptorProto
	if err = proto.Unmarshal(raw, &renumbered); err != nil {
		t.Fatal(err)
	}
	renumbered.MessageType[0].Field[0].Number = proto.Int32(21)
	wrongTag, err := proto.Marshal(&renumbered)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, from, to, reason string }{
		{"stale build", sdk, "5000", "5001", "stale .build/"},
		{"type error", sdk, "5000", "true", "TS2322"},
		{"policy", sdk, "5000", "5001", "policy mismatch"},
		{"fault data type", sdk, "\"status\": 503", "\"status\": 503.5", "invalid SDK errorContracts"},
		{"fault reason collision", sdk, "contract.status === 409 && ", "", "unsafe rpcError reason collision"},
		{"unsafe fallback", sdk, "code === Code.Unknown ? \"internal server error\" : message", "false ? \"internal server error\" : message", "unsafe serviceError fallback"},
		{"fault conflict", sdk, "Code.AlreadyExists", "Code.Aborted", "incorrect rpcError code"},
		{"fault redaction", sdk, "\"internal server error\"", "contract.message", "incorrect rpcError message"},
		{"fault detail leak", sdk, `error.metadata.set("X-Error-Reason", contract.reason)`, `error.metadata.set("X-Error-Reason", (code === Code.Internal && error.details.push({ type: "google.protobuf.StringValue", value: new Uint8Array(), debug: contract.message }), contract.reason))`, "unexpected rpcError details"},
		{"fault extra service header", sdk, "return rpcError(fault)", `return Object.assign(rpcError(fault), { metadata: new Headers({ ...Object.fromEntries(rpcError(fault).metadata), "X-Debug": message }) })`, "unexpected serviceError metadata"},
		{"fault unmapped status", sdk, "code === Code.Unknown", "false", "incorrect rpcError message for extra.v1.SdkFault.UNMAPPED"},
		{"fault alias", sdk, "\"X-Error-Reason\", contract.reason", "\"X-Error-Reason\", contract.name", "incorrect rpcError X-Error-Reason"},
		{"fault unsafe key", sdk, "contract.i18nKey.trim() === contract.i18nKey", "true", "incorrect rpcError X-I18n-Key"},
		{"metadata-only fallback", sdk, `return rpcError(fault)`, `return rpcError(fault.i18nKey ? { ...fault, message: fault.message || message } : fault)`, "incorrect serviceError message"},
		{"bare status fallback", sdk, `return rpcError(fault)`, `return rpcError(!fault.i18nKey ? { ...fault, message: fault.message || message } : fault)`, "incorrect serviceError message"},
		{"fault retry", sdk, "\"X-Retryable\", \"true\"", "\"X-Retryable\", \"false\"", "incorrect rpcError X-Retryable"},
		{"fault class", sdk, "String(contract.faultClass)", "String(contract.faultClass + 1)", "incorrect rpcError X-Fault-Class"},
		{"fault lookup", sdk, "faultsByName.get(packageOf(service) + reason)", "faultsByName.get(reason)", "incorrect serviceError code"},
		{"fault package", sdk, `name.slice(0, name.lastIndexOf(".") + 1)`, "name", "incorrect serviceError code"},
		{"fault fallback", sdk, "\"X-Error-Reason\": reason", "\"X-Error-Other\": reason", "incorrect serviceError fallback"},
		{"browser stream", sdk, "Reflect.deleteProperty", "Reflect.has", "unexpected client methods"},
		{"browser type only", sdk, "? K : never", "? K : K", "declared client type"},
		{"browser transport URL", sdk, "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options, baseUrl: "https://wrong.invalid"`, "incorrect browser transport options"},
		{"browser drops unknown", sdk, "useBinaryFormat: true, ...options", "useBinaryFormat: true, ...options, binaryOptions: { writeUnknownFields: false }", "binary unknown fields disabled in browser transport"},
		{"browser interceptor changes binary", sdk, "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options, interceptors: [(next) => (req) => (Reflect.deleteProperty(req.message, "$unknown"), next(req))]`, "browser changed binary request"},
		{"dispatch changed stream path", sdk, "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options, interceptors: [(next) => (req) => next(req.stream ? { ...req, url: req.url.replace("/WatchTodos", "/ListTodos") } : req)]`, "unexpected browser request /todo.v1.TodoService/WatchTodos"},
		// With no declared fields, an incorrect type name on Empty does not
		// change the wire bytes. A comparison of only the payload misses it.
		{"dispatch wrong response type", sdk, "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options, interceptors: [(next) => (req) => next(req).then((res) => (res.method.name === "DeleteTodo" && Reflect.set(res.message, "$typeName", "probe.v1.Incorrect"), res))]`, "browser changed binary response /todo.v1.TodoService/DeleteTodo"},
		{"dispatch empty response stream", sdk, "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options, interceptors: [(next) => (req) => next(req).then((res) => res.stream ? { ...res, message: { [Symbol.asyncIterator]: () => ({ next: async () => ({ done: true, value: undefined }) }) } } : res)]`, "browser changed binary response /todo.v1.TodoService/WatchTodos"},
		{"dispatch rebound Echo", "server/app", "return rpc(req, res);", `return rpc(Object.assign(req, { url: req.url?.replace("/Echo", "/Class") }), res);`, "incorrect Connect dispatch /rpc/extra.v1.ExtraService/Echo"},
		{"Node interceptor changes binary", "server/policy", "validate(req.method.input, message);", "Reflect.deleteProperty(message, \"$unknown\");\n    validate(req.method.input, message);", "Node changed binary request"},
		{"adapter drops unknown", "server/app", "...createPolicy(options)", "...createPolicy(options),\n        binaryOptions: { readUnknownFields: false }", "binary unknown fields disabled in Node adapter"},
		{"service drops unknown", sdk, "router.service(service0, impl0)", "router.service(service0, impl0, { binaryOptions: { writeUnknownFields: false } })", "binary unknown fields disabled in extra.v1.ExtraService"},
		{"removed method", sdk, "router.service(service0, impl0)", `router.service(service0, (Reflect.deleteProperty(impl0, "echo"), impl0))`, "missing or rebound handler /extra.v1.ExtraService/Echo"},
		{"same signature handler", sdk, "router.service(service0, impl0)", "router.service(service0, Object.assign(impl0, { echo: impl0.class }))", "missing or rebound handler /extra.v1.ExtraService/Echo"},
		{"detached transport", sdk, "createClient(service0, transport)", "createClient(service0, { ...transport })", "incorrect client transport"},
		{"query reads instead of deleting", query, "deleteTodo = TodoService.method.deleteTodo", "deleteTodo = TodoService.method.getTodo", "incorrect Connect Query binding for todo.v1.TodoService/DeleteTodo"},
		{"query detached descriptor", "src/gen/extra/v1/extra-ExtraService_connectquery", "echo = ExtraService.method.echo", "echo = { ...ExtraService.method.echo }", "incorrect Connect Query binding for extra.v1.ExtraService/Echo"},
		{"wrong schema index", "src/gen/todo/v1/todo_pb", "messageDesc(file_todo_v1_todo, 0)", "messageDesc(file_todo_v1_todo, 1)", "todo_pb.ts: runtime binding changed"},
		{"wrong nested schema", box, "messageDesc(file_acme_v1_box, 0, 0)", "messageDesc(file_acme_v1_box, 0)", "box_pb.ts: runtime binding changed"},
		{"empty handler", registry, "handler0.service", "{}", "invalid handler registration"},
		{"disabled interceptor", "server/app", "...createPolicy(options)", "...createPolicy(options),\n        interceptors: []", "missing policy interceptor"},
		{"disabled request gate", "server/app", "...createPolicy(options)", "...createPolicy(options),\n        requestGate: undefined", "missing policy request gate"},
		{"skipped authorization", "server/policy", "await call.wait(() => authorize({ ...ctx, signal, timeoutMs }, policy, options));", "await call.wait(() => Promise.resolve());", "anonymous request not rejected"},
		{"bad token accepted", "server/auth", "timingSafeEqual(value, token)", "timingSafeEqual(token, token)", "invalid bearer accepted"},
		{"dropped inherited grants", sdk, "roleGrants.get(name)", "roleGrants.get('absent')", "incorrect roles for admin"},
		{"Node ignores CASL", "server/auth", "grantsMatch(ctx.method, user)", "user.id", "missing permission accepted"},
		{"missing permission", sdk, "$all: [...permissions]", "$exists: true", "missing permission accepted"},
		{"missing later permission", sdk, "$all: [...permissions]", "$all: permissions.slice(0, 1)", "missing permission accepted"},
		// Echo repeats a required permission. Role expansion deduplicates grants,
		// so counting raw entries rejects even a principal with all grants.
		{"raw permission count", sdk, "permissions: { $all: [...permissions] }", `["permissions." + (permissions.length - 1)]: { $exists: true }`, "validation failure not enforced for /extra.v1.ExtraService/Echo"},
		{"permission count only", sdk, "permissions: { $all: [...permissions] }", `["permissions." + (new Set(permissions).size - 1)]: { $exists: true }`, "missing permission accepted for /extra.v1.ExtraService/Echo"},
		{"any nonempty role", sdk, "roles: { $in: [...roles] }", `"roles.0": { $exists: true }`, "missing role accepted"},
		{"missing later role", sdk, "$in: [...roles]", "$in: roles.slice(0, 1)", "validation failure not enforced for /extra.v1.ExtraService/Echo"},
		{"lost permission reason", "server/auth", `"PERMISSION_DENIED"`, `"OTHER"`, "missing permission accepted"},
		{"lost role reason", "server/auth", `"ROLE_DENIED"`, `"OTHER"`, "missing role accepted"},
		{"lost auth reason", "server/auth", `"UNAUTHENTICATED"`, `"OTHER"`, "anonymous request not rejected"},
		{"lost validation reason", "server/gen/validation", `"VALIDATOR"`, `"OTHER"`, "validation failure not enforced"},
		{"missing role", sdk, "$in: [...roles]", "$exists: true", "missing role accepted"},
		{"skipped validation", "server/policy", "validate(req.method.input, message);", "void message;", "validation failure not enforced"},
		{"duplicate validation", "server/policy", "validate(req.method.input, message);", `try {
        validate(req.method.input, message);
    }
    catch {
        validate(req.method.input, message);
    }`, "incorrect validation order or count"},
		{"skipped upload validation", "server/policy", "check(stream, input, policy);", "void input;", "validation failure not enforced for /extra.v1.ExtraService/Upload"},
		{"cache recreated per request", "server/policy", "cacheFor(req.service)", "new ResponseCache()", "cache HIT after GET"},
		{"cache shared by principals", "server/policy", "[operation, principal,", "[operation, principal.slice(0, 0),", "cache principal isolation"},
		{"cache misses coalescing", "server/cache", "pending.get(key)", `pending.get(key + "!")`, "coalesced reads"},
		{"cache stale refill", "server/cache", "this.generation++;", "this.generation += 0;", "stale read refilled cache"},
		{"cache ignores committed replay write", "server/cache", "if (replay && policy.invalidatesCache)", "if (replay && !policy.invalidatesCache)", "idempotent write invalidation"},
		{"idempotency in flight conflict", "server/cache", "if (hit.hash !== hash)", `if (hit.hash !== hash && "bytes" in hit)`, "pending idempotency conflict"},
		{"idempotency failed key", "server/cache", "pending.delete(key);", `pending.delete(key + "!");`, "failed key cleanup"},
		{"idempotency key length", "server/cache", "Buffer.byteLength(replay) > 256", "Buffer.byteLength(replay) > 257", "oversized idempotency key"},
		{"ignored validation result", "server/gen/validation", "throw new ConnectError(\"validation error: \" + message, Code.InvalidArgument, validationHeaders, undefined, result.error);", "return;", "validation failure not enforced"},
		{"missing routes", "server/app", "registerServices(router, services.handlers)", "registerServices(router, {})", "missing or duplicate registrations"},
		{"wrong RPC prefix", "server/app", `requestPathPrefix: "/rpc"`, `requestPathPrefix: "/api"`, "incorrect Connect prefix"},
		{"imported descriptor", box, strings.TrimRight(encoded, "="), changed, "acme/v1/box.proto: message Box"},
		{"renumbered imported field", box, strings.TrimRight(encoded, "="), base64.RawStdEncoding.EncodeToString(wrongTag), "acme/v1/box.proto: message Box"},
		{"entry", cells, "send: step0.send", "send: step1.send", "invalid cell"},
		{"skipped stage", cells, "handle0, step1", "handle0, step2", "unreachable pipeline stage"},
		{"same-type kernel", cells, "handle1, step2", "handle0, step2", "stage 1"},
		{"parallelism", cells, "parallelism: 4", "parallelism: 3", "stage 1"},
		{"capacity", cells, "capacity: 16", "capacity: 15", "stage 2"},
		{"partition hash", cells, "size: 64", "size: 32", "incorrect partition hash"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := []string{filepath.Join(web, ".build", tc.path+".js"), filepath.Join(web, tc.path+".ts")}
			switch tc.name {
			case "stale build":
				files = files[:1]
			case "browser type only":
				files = files[1:]
			}
			for _, path := range files {
				original := read(path)
				mutated := strings.Replace(original, tc.from, tc.to, 1)
				if mutated == original {
					t.Fatalf("mutation did not apply to %s", path)
				}
				write(path, mutated)
				t.Cleanup(func() { write(path, original) })
			}
			if _, err := Check(t.Context(), web, src.Descriptors, src, true); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want %q, got %v", tc.reason, err)
			} else if strings.Contains(err.Error(), "private failure text") {
				t.Fatal("probe disclosed a private fault message")
			}
		})
	}
	// Isolate the generated binder and clients from startServer. Rebuild the
	// real SDK after introducing stream transforms, so the JS is fresh.
	for _, tc := range []struct{ name, from, to, reason string }{
		{"same signature", "router.service(service0, impl0)", "router.service(service0, { ...impl0, echo: impl0.class })", "SDK dispatched wrong RPC /extra.v1.ExtraService/Echo"},
		{"reversed upload", "router.service(service0, impl0)", `router.service(service0, impl0, {
          interceptors: [(next) => (req) => next(req.stream ? { ...req, message: reverseFrames(req.message) } : req)]
        })`, "SDK changed binary request /extra.v1.ExtraService/Upload"},
		{"reversed response", "useBinaryFormat: true, ...options", `useBinaryFormat: true, ...options,
          interceptors: [(next) => async (req) => {
            const res = await next(req);
            return res.stream ? { ...res, message: reverseFrames(res.message) } : res;
          }]`, "browser changed binary response /todo.v1.TodoService/WatchTodos"},
	} {
		t.Run("dispatch "+tc.name, func(t *testing.T) {
			srcPath, jsPath := filepath.Join(web, sdk+".ts"), filepath.Join(web, ".build", sdk+".js")
			ts, js := read(srcPath), read(jsPath)
			t.Cleanup(func() { write(srcPath, ts); write(jsPath, js) })
			write(srcPath, strings.Replace(ts, tc.from, tc.to, 1)+`
async function* reverseFrames<T>(messages: AsyncIterable<T>) {
  const frames: T[] = [];
  for await (const message of messages) frames.push(message);
  yield* frames.reverse();
}
`)
			run(web, filepath.Join(web, "node_modules", ".bin", "tsc"), "--project", "tsconfig.json")
			if _, err := Check(t.Context(), web, src.Descriptors, src, false); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want %q, got %v", tc.reason, err)
			}
		})
	}
	t.Run("fault observed message", func(t *testing.T) {
		// The constructor still agrees with its altered table. The caller
		// needs the emitted value, not a reconstruction from the .proto.
		for _, path := range []string{filepath.Join(web, ".build", sdk+".js"), filepath.Join(web, sdk+".ts")} {
			original := read(path)
			write(path, strings.Replace(original, "retry later", "wait briefly", 1))
			t.Cleanup(func() { write(path, original) })
		}
		got, err := Check(t.Context(), web, src.Descriptors, src, false)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Faults, func(f semantics.Fault) bool {
			return f.Enum == "extra.v1.SdkFault" && f.Name == "TEMPORARY" && f.Message == "wait briefly"
		}) {
			t.Fatal("lost the emitted error message")
		}
	})
	t.Run("observed shard count", func(t *testing.T) {
		// The comparison against the actor declaration belongs to the
		// caller. Evidence must reflect even a wrong compiled value.
		for _, path := range []string{filepath.Join(web, ".build", cells+".js"), filepath.Join(web, cells+".ts")} {
			original := read(path)
			write(path, strings.Replace(original, "shardIndex(String(ref.get(field)), 8)", "shardIndex(String(ref.get(field)), 17)", 1))
			t.Cleanup(func() { write(path, original) })
		}
		got, err := Check(t.Context(), web, src.Descriptors, src, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Workers) != 3 || got.Workers[0].Shards != 17 {
			t.Fatalf("lost compiled shard count: %+v", got.Workers)
		}
	})

	crud := filepath.Join(tmp, "inventory")
	run(tmp, sf, "new", crud, "--target", "typescript", "--resource", "article", "--fields", "title:string,published:bool,views:int64")
	run(crud, sf, "generate")
	model := contract(crud)
	client := filepath.Join(crud, "web")
	if _, err := Check(t.Context(), client, model.Descriptors, model, true); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to, reason string }{
		// Keep the declared Empty result so only the dispatch probe can
		// detect that a read was substituted for the delete.
		{"resource remove", "api.deleteArticle({ id }, options)", `api.getArticle({ id }, options).then(() => Object.freeze({ $typeName: "google.protobuf.Empty" }))`, "incorrect resource RPC for article.v1.ArticleService.remove"},
		{"resource mask", "updateMask: { paths }", "updateMask: { paths: [] }", "incorrect resource RPC for article.v1.ArticleService.update"},
		{"resource field", `kind: "int64"`, `kind: "int32"`, "incorrect resource field views"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, file := range []string{"src/gen/resource.ts", ".build/src/gen/resource.js"} {
				path := filepath.Join(client, file)
				original := read(path)
				write(path, strings.Replace(original, tc.from, tc.to, 1))
				t.Cleanup(func() { write(path, original) })
			}
			if _, err := Check(t.Context(), client, model.Descriptors, model, false); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestProbeTimeout(t *testing.T) {
	for input, want := range map[string]time.Duration{
		"": 2 * time.Minute, "90s": 90 * time.Second, "8m15s": 8*time.Minute + 15*time.Second,
	} {
		if got, err := probeTimeout(input); err != nil || got != want {
			t.Errorf("probeTimeout(%q) = %v, %v, want %v", input, got, err, want)
		}
	}
	for _, input := range []string{"0", "-1m", "600", "off", "1e30h"} {
		if _, err := probeTimeout(input); err == nil || !strings.Contains(err.Error(), "SF_TS_PROBE_TIMEOUT") {
			t.Errorf("invalid probe budget %q: %v", input, err)
		}
	}
}
