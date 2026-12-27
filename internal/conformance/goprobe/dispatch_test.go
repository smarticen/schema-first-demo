package goprobe

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"text/template"
)

// Exercise the same collector that the overlay compiles into the application,
// using grpc-go's reference service and no custom generated fixture.
func TestCompiledDispatch(t *testing.T) {
	var src bytes.Buffer
	src.WriteString(`package probe
import (
	"reflect"
	"runtime"
	"slices"
	"testing"
	grpcgo "google.golang.org/grpc"
	pb "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/protobuf/proto"
)
`)
	if err := template.Must(template.New("probe").Parse(observer)).ExecuteTemplate(&src, "dispatch", nil); err != nil {
		t.Fatal(err)
	}
	src.WriteString(`
func TestProbe(t *testing.T) {
	normal := dispatchTable{}
	pb.RegisterTestServiceServer(normal, nil)
	const service = "/grpc.testing.TestService/"
	for _, test := range []struct{name, input, output string}{
		{"UnaryCall", "SimpleRequest", "SimpleResponse"},
		{"StreamingInputCall", "StreamingInputCallRequest", "StreamingInputCallResponse"},
		{"StreamingOutputCall", "StreamingOutputCallRequest", "StreamingOutputCallResponse"},
		{"FullDuplexCall", "StreamingOutputCallRequest", "StreamingOutputCallResponse"},
	} {
		got := normal[service + test.name]
		if got.Input != "grpc.testing." + test.input || got.Output != "grpc.testing." + test.output || got.Handler == "" {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
	// Mutating the live handler table leaves the public service info,
	// raw descriptors, and identical request/response types unchanged.
	base := pb.TestService_ServiceDesc.Methods
	m := slices.Clone(base)
	pb.TestService_ServiceDesc.Methods = m
	first := slices.IndexFunc(m, func(v grpcgo.MethodDesc) bool { return v.MethodName == "UnaryCall" })
	other := slices.IndexFunc(m, func(v grpcgo.MethodDesc) bool { return v.MethodName == "CacheableUnaryCall" })
	m[first].Handler, m[other].Handler = m[other].Handler, m[first].Handler
	server := grpcgo.NewServer()
	defer server.Stop()
	var observer recordingRegistrar
	pb.RegisterTestServiceServer(observer.wrap(server), nil)
	pb.TestService_ServiceDesc.Methods = base
	replayed := dispatchTable{}
	pb.RegisterTestServiceServer(replayed, nil)
	if !reflect.DeepEqual(replayed, normal) { t.Fatal("control did not restore the global descriptor") }
	swapped := observer.snapshot(server)
	if got := swapped[service+"UnaryCall"]; got == normal[service+"UnaryCall"] || got != normal[service+"CacheableUnaryCall"] {
		t.Fatalf("did not observe changed handler: %+v", got)
	}
}
`)
	path := filepath.Join(t.TempDir(), "dispatch_test.go")
	if err := os.WriteFile(path, src.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-mod=readonly", "-count=1", path)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compiled dispatch observation: %v\n%s", err, out)
	}
}
