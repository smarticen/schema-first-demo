package cli_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestArchV2MultiParadigmGoGenerationAndRace(t *testing.T) {
	sfBin := buildTestSF(t)
	model, projDir := t.TempDir(), t.TempDir()
	meshProto := `syntax = "proto3";

package mesh.v1;

import "sf/arch/v2/arch.proto";

option go_package = "example.com/multiparadigm/api/mesh/v1;meshv1";

option (sf.arch.v2.file_arch) = {
  manifest: {
    arch_id: "multi-paradigm-go"
    version: "2.0.0"
    summary: "Exercises actor feedback, disruptor ring buffer, near-data pipeline, and CRDT in one Go app."
    topology: {
      name: "mesh"
      combinators: [
        COMPOSITION_COMBINATOR_FEEDBACK,
        COMPOSITION_COMBINATOR_PIPELINE,
        COMPOSITION_COMBINATOR_SHARDED
      ]
      units: [
        {
          id: "core-go"
          language: TARGET_LANGUAGE_GO
          locality_zone: "rack-0"
          runtime_profile: "sf-core-go"
          cells: [
            "mesh.v1.TwinActorService",
            "mesh.v1.CounterService",
            "mesh.v1.SupervisorActorService",
            "mesh.v1.ShardRouterService",
            "mesh.v1.StreamProcessorService",
            "mesh.v1.DocReplicaService"
          ]
        }
      ]
      channels: [
        {
          id: "twin-to-supervisor"
          src: { cell: "mesh.v1.TwinActorService" port: "alert_out" }
          dst: { cell: "mesh.v1.SupervisorActorService" port: "OnAlert" }
          message_type: "mesh.v1.Signal"
          interaction: INTERACTION_KIND_ASYNC_MESSAGE
          backpressure: { kind: BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC capacity: 1024 }
          locality: LOCALITY_MODE_ZERO_COPY_SHARED_MEM
          combinator: COMPOSITION_COMBINATOR_PIPELINE
        },
        {
          id: "supervisor-feedback"
          src: { cell: "mesh.v1.SupervisorActorService" port: "cmd_out" }
          dst: { cell: "mesh.v1.TwinActorService" port: "OnEvent" }
          message_type: "mesh.v1.Signal"
          interaction: INTERACTION_KIND_ASYNC_MESSAGE
          combinator: COMPOSITION_COMBINATOR_FEEDBACK
          locality: LOCALITY_MODE_MOVE_COMPUTE_TO_DATA
        }
      ]
    }
  }
};

message Signal {
  option (sf.arch.v2.type_contract) = { algebra_kind: TYPE_ALGEBRA_KIND_EVENT };
  string key = 1 [(sf.arch.v2.field_contract) = { partition_key: true }];
  int64 value = 2;
}

message DocState {
  option (sf.arch.v2.type_contract) = {
    algebra_kind: TYPE_ALGEBRA_KIND_CRDT_STATE
    crdt_join: CRDT_JOIN_SEMANTICS_LWW_REGISTER
  };
  int64 version = 1;
}

message Ack {
  bool ok = 1;
}

service CounterService {
  option (sf.arch.v2.cell) = {
    cell_id: "counter"
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE state_message: "mesh.v1.DocState" }
    concurrency: { model: CONCURRENCY_MODEL_SINGLE_WRITER }
    ports: [{port_name: "in" direction: PORT_DIRECTION_IN message_type: "mesh.v1.Signal" interaction: INTERACTION_KIND_ASYNC_MESSAGE}]
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
}

service TwinActorService {
  option (sf.arch.v2.cell) = {
    cell_id: "twin_actor"
    behavior: {
      states: ["idle", "running", "done"] initial: "idle" terminal: ["done"]
      transitions: [
        { source: "idle" event: "begin" target: "running" },
        { source: "running" event: "refresh" target: "running" },
        { source: "running" event: "finish" target: "idle" },
        { source: "running" event: "finish" target: "done" }
      ]
    }
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE }
    concurrency: { model: CONCURRENCY_MODEL_SINGLE_WRITER }
    supervision: { strategy: SUPERVISION_STRATEGY_ONE_FOR_ONE max_restarts: 5 window_seconds: 60 }
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
  rpc OnEvent (Signal) returns (Ack);
}

service SupervisorActorService {
  option (sf.arch.v2.cell) = {
    cell_id: "supervisor_actor"
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE }
    concurrency: { model: CONCURRENCY_MODEL_SINGLE_WRITER }
    supervision: { strategy: SUPERVISION_STRATEGY_ONE_FOR_ONE max_restarts: 3 window_seconds: 30 }
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
  rpc OnAlert (Signal) returns (Ack);
}

service ShardRouterService {
  option (sf.arch.v2.cell) = {
    cell_id: "shard_router"
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE }
    concurrency: { model: CONCURRENCY_MODEL_PARTITIONED_SHARDED partition_key_expr: "msg.key" shard_count: 4 }
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
  rpc Route (Signal) returns (Ack);
}

service StreamProcessorService {
  option (sf.arch.v2.cell) = {
    cell_id: "stream_processor"
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_SHARED_READ_VIEW }
    concurrency: { model: CONCURRENCY_MODEL_DATAFLOW_PIPELINE partition_key_expr: "msg.key" batch_size: 64 parallelism: 2 }
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
  rpc Process (Signal) returns (Ack);
}

service DocReplicaService {
  option (sf.arch.v2.cell) = {
    cell_id: "doc_replica"
    internal: true
    state: { state_message: "mesh.v1.DocState" access_mode: STATE_ACCESS_MODE_CRDT_REPLICATED }
    concurrency: { model: CONCURRENCY_MODEL_CRDT_CONCURRENT }
    deployment: { unit: "core-go" language: TARGET_LANGUAGE_GO locality_zone: "rack-0" }
  };
  rpc Merge (DocState) returns (Ack);
}
`
	writeEchoFile(t, model, "proto/api/mesh/v1/mesh.proto", meshProto)
	if out, err := runBin(model, sfBin, "generate", "--out", projDir); err != nil {
		t.Fatalf("sf generate failed: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(projDir, "internal/biz/lifecycle_probe.go"), []byte(lifecycleProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	probe, err := os.ReadFile("testdata/actor_pipeline_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "internal/biz/behavior_probe_test.go"), probe, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runBin(projDir, sfBin, "lint"); err != nil {
		t.Fatalf("sf lint failed (cyclic async Actor mesh must pass): %v\n%s", err, out)
	}

	// Ensure zero custom runtime lock-in and expected OSS ecosystem libraries wired into go.mod.
	goModRaw, err := os.ReadFile(filepath.Join(projDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := string(goModRaw)
	if strings.Contains(goMod, "schema-first-demo") || strings.Contains(goMod, "replace ") {
		t.Fatalf("generated go.mod must have zero lock-in:\n%s", goMod)
	}
	for _, wantMod := range []string{
		"github.com/asynkron/protoactor-go",
		"github.com/qmuntal/stateless",
		"github.com/smarty/go-disruptor",
		"github.com/reugn/go-streams",
	} {
		if !strings.Contains(goMod, wantMod) {
			t.Errorf("expected OSS dependency %s in go.mod:\n%s", wantMod, goMod)
		}
	}

	// Run generated contract tests with -race enabled.
	if out, err := runBin(projDir, "go", "vet", "./..."); err != nil {
		t.Fatalf("go vet failed: %v\n%s", err, out)
	}
	out, err := runBin(projDir, "go", "test", "-race", "-timeout", "1m", "-v", "./internal/biz/...")
	if err != nil {
		t.Fatalf("go test -race failed: %v\n%s", err, out)
	}
	for _, wantTest := range []string{
		"PASS: TestArchLifecycle",
		"PASS: TestTwinActorBehavior",
		"PASS: TestConcurrentSteps",
		"PASS: TestArchTypedRestartBudget",
		"PASS: TestActorPipeline",
		"PASS: TestActorDispatchCancellation",
		"PASS: TestArchSingleWriterIsolation",
		"PASS: TestArchRestartBudget",
		"PASS: TestArchBoundedCancellation",
		"PASS: TestArchShardedPartitionDeterminism",
		"PASS: TestShardedShutdownRetry",
		"PASS: TestArchRingBufferFIFO",
		"PASS: TestArchRingConcurrentShutdown",
		"PASS: TestArchPipelineFlow",
		"PASS: TestArchPipelineConcurrentRequests",
		"PASS: TestArchPipelineCancellation",
		"PASS: TestArchPipelineBatchResults",
		"PASS: TestArchPipelineInterruptedDrain",
		"PASS: TestArchPipelineReturnsInputAfterCancellation",
		"PASS: TestArchCRDTJoinSemilatticeLaws",
	} {
		if !strings.Contains(out, wantTest) {
			t.Errorf("expected contract test %q to execute and pass, got:\n%s", wantTest, out)
		}
	}
	server := filepath.Join(t.TempDir(), "srv")
	// Generated fixtures have no repository. Ignore VCS metadata in a parent of TMPDIR.
	if out, err := runBin(projDir, "go", "build", "-buildvcs=false", "-race", "-o", server, "./cmd/server"); err != nil {
		t.Fatalf("go build ./cmd/server failed: %v\n%s", err, out)
	}
	if runtime.GOOS != "windows" {
		for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
			t.Run(sig.String(), func(t *testing.T) {
				assertArchitectureShutdown(t, projDir, server, sig)
			})
		}
	}
}

// The worker is deliberately owned by an internal usecase that has no public
// dependants. Only Wire registration can instantiate it in the running app.
const lifecycleProbe = `package biz

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3"
)

type lifecycleProbe struct {
	root string
	value int
}

func (*TwinActorUsecase) RegisterArchitecture(rt *ArchRuntime) {
	root := os.Getenv("SF_ARCH_PROBE")
	if root == "" { return }
	p := &lifecycleProbe{root: root}
	rt.Add(p)
	sup, actor := NewTwinActorSupervisor(p, 1)
	rt.Supervise(sup, actor)
	stage := NewStreamProcessorPipeline(1, func(_ context.Context, v int) (int, error) { return v*2, nil })
	rt.Add(stage)
	ring, err := NewTwinToSupervisorRingBuffer(func(v int) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		value, err := stage.Call(ctx, v)
		if err != nil { panic(err) }
		if err := actor.Send(ctx, value); err != nil { panic(err) }
	})
	if err != nil { rt.Fail(err); return }
	rt.Add(ring)
	if err := ring.Publish(21); err != nil { rt.Fail(err) }
}

func (*lifecycleProbe) Init() int { return 0 }

func (p *lifecycleProbe) Handle(ctx context.Context, state, msg int) int {
	p.value = state + msg
	app, ok := kratos.FromContext(ctx)
	if !ok { panic("missing Kratos context") }
	for _, endpoint := range app.Endpoint() {
		if strings.HasPrefix(endpoint, "http://") {
			if err := os.WriteFile(filepath.Join(p.root, "ready"), []byte(endpoint), 0600); err != nil { panic(err) }
		}
	}
	return p.value
}

func (*lifecycleProbe) Launch(context.Context) {}

func (p *lifecycleProbe) Shutdown(context.Context) error {
	return os.WriteFile(filepath.Join(p.root, "drained"), []byte(fmt.Sprint(p.value)), 0600)
}
`

func assertArchitectureShutdown(t *testing.T, dir, server string, sig os.Signal) {
	t.Helper()
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	config := filepath.Join(root, "runtime.yaml")
	const localConfig = `server:
  http: {addr: "127.0.0.1:0", timeout: 5s}
  grpc: {addr: "127.0.0.1:0", timeout: 5s}
`
	if err := os.WriteFile(config, []byte(localConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, server, "-conf", config)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "SF_ARCH_PROBE="+root,
		"GORACE=atexit_sleep_ms=0")
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		close(done)
	}()
	defer func() {
		cancel()
		for range done {
		}
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	awaitArchitectureStartup(t, ctx, done, root)
	if err := cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("server stopped with error on %v: %v", sig, err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "drained")); err != nil || string(raw) != "42" {
		t.Fatalf("expected ring -> pipeline -> actor -> drain, got %q, %v", raw, err)
	}
}

func awaitArchitectureStartup(t *testing.T, ctx context.Context, done <-chan error, root string) {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for registered actor and HTTP server: %v", ctx.Err())
		case err := <-done:
			t.Fatalf("server exited during startup: %v", err)
		case <-tick.C:
		}
		endpoint, err := os.ReadFile(filepath.Join(root, "ready"))
		if err != nil || !strings.HasPrefix(string(endpoint), "http://127.0.0.1:") {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, string(endpoint)+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if res, err := client.Do(req); err == nil {
			_ = res.Body.Close()
			return
		}
	}
}
