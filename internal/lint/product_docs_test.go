package lint

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestCheckProductDocRefs(t *testing.T) {
	fds := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("todo/v1/todo.proto"),
				Package: proto.String("todo.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("Req")},
					{Name: proto.String("Resp")},
					{Name: proto.String("TodoCreated")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name: proto.String("TodoService"),
						Method: []*descriptorpb.MethodDescriptorProto{
							{
								Name:       proto.String("CreateTodo"),
								InputType:  proto.String(".todo.v1.Req"),
								OutputType: proto.String(".todo.v1.Resp"),
							},
						},
					},
				},
			},
		},
	}

	okRefs := ProductDocRefs{
		ModuleServices: map[string][]string{"todo": {"todo.v1.TodoService"}},
		WorkflowRPCs:   map[string][]string{"create": {"todo.v1.TodoService.CreateTodo"}},
		WorkflowEvents: map[string][]string{"create": {"todo.v1.TodoCreated"}},
	}
	v, err := CheckProductDocRefs(fds, okRefs)
	if err != nil || len(v) != 0 {
		t.Fatalf("expected no violations for valid refs, got v=%v err=%v", v, err)
	}

	badRefs := ProductDocRefs{
		ModuleServices: map[string][]string{"todo": {"todo.v1.GhostService"}},
		WorkflowRPCs:   map[string][]string{"create": {"todo.v1.TodoService.GhostRPC"}},
		WorkflowEvents: map[string][]string{"create": {"todo.v1.GhostEvent"}},
	}
	v, err = CheckProductDocRefs(fds, badRefs)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 {
		t.Fatalf("expected 3 violations, got %v", v)
	}
	joined := v[0].String() + v[1].String() + v[2].String()
	for _, code := range []string{"DOC_UNKNOWN_SERVICE", "DOC_UNKNOWN_RPC", "DOC_UNKNOWN_EVENT"} {
		if !strings.Contains(joined, code) {
			t.Errorf("missing expected code %s in %s", code, joined)
		}
	}
}
