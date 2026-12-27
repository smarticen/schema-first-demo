package archir

import (
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Exercise the same extension decoding as a descriptor set sent by Buf.
func checkContractResult(t *testing.T, fds *descriptorpb.FileDescriptorSet, issue string) {
	t.Helper()
	data, err := proto.Marshal(fds)
	if err != nil {
		t.Fatal(err)
	}
	var decoded descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	_, err = Build(&decoded)
	if issue == "" && err != nil || issue != "" && (err == nil || !strings.Contains(err.Error(), issue)) {
		t.Fatalf("expected %q, got %v", issue, err)
	}
}

func TestWorkflowPolicyContracts(t *testing.T) {
	for _, tc := range []struct {
		name, compensation string
		retry              *v2.RetryBackoffSpec
		issue              string
	}{
		{"local method", "Undo", &v2.RetryBackoffSpec{MaxAttempts: 3, InitialBackoffMs: 50, MaxBackoffMs: 50}, ""},
		{"full method", "demo.Reader.Undo", &v2.RetryBackoffSpec{MaxAttempts: 1, InitialBackoffMs: 50}, ""},
		{"absolute method", ".demo.Reader.Undo", nil, ""},
		{"foreign service", "demo.Writer.Undo", nil, "compensation_method"},
		{"incomplete name", ".Undo", nil, "compensation_method"},
		{"port alias", "undo_task", nil, "compensation_method"},
		{"missing", "Missing", nil, "compensation_method"},
		{"self", "Run", nil, "itself"},
		{"qualified self", ".demo.Reader.Run", nil, "itself"},
		{"zero attempts", "", &v2.RetryBackoffSpec{}, "max_attempts"},
		{"inverted delays", "", &v2.RetryBackoffSpec{MaxAttempts: 3, InitialBackoffMs: 51, MaxBackoffMs: 50}, "max_backoff_ms"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds := deploymentFDS()
			fd := fds.File[0]
			fd.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}}
			method := func(name string, port *v2.PortOptions) *descriptorpb.MethodDescriptorProto {
				opts := new(descriptorpb.MethodOptions)
				proto.SetExtension(opts, v2.E_Port, port)
				return &descriptorpb.MethodDescriptorProto{
					Name: proto.String(name), InputType: proto.String(".demo.Msg"), OutputType: proto.String(".demo.Msg"), Options: opts,
				}
			}
			run := method("Run", &v2.PortOptions{Policy: &v2.PolicySpec{CompensationMethod: tc.compensation, Retry: tc.retry}})
			undo := method("Undo", &v2.PortOptions{PortName: "undo_task"})
			fd.Service[0].Method = []*descriptorpb.MethodDescriptorProto{run, undo}
			fd.Service[1].Method = []*descriptorpb.MethodDescriptorProto{proto.CloneOf(undo)}
			checkContractResult(t, fds, tc.issue)
		})
	}
}

func TestNestedContracts(t *testing.T) {
	for _, tc := range []struct{ name, issue string }{
		{"real oneof", ""}, {"missing oneof", "SUM_ONEOF"}, {"optional only", "SUM_ONEOF"},
		{"unknown field join", "crdt_join"}, {"invalid nested fault", "fault_class"}, {"invalid top-level fault", "fault_class"},
		{"inferred status", ""}, {"invalid status", "status"}, {"official status wins", ""}, {"v2 overrides v1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds := deploymentFDS()
			fd := fds.File[0]
			field := &descriptorpb.FieldDescriptorProto{
				Name: proto.String("value"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				Options: new(descriptorpb.FieldOptions),
			}
			opts := new(descriptorpb.EnumValueOptions)
			enum := &descriptorpb.EnumDescriptorProto{Name: proto.String("Fault"), Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("UNSPECIFIED"), Number: proto.Int32(0)},
				{Name: proto.String("INVALID_INPUT"), Number: proto.Int32(1), Options: opts},
			}}
			inner := &descriptorpb.DescriptorProto{
				Name: proto.String("Item"), Options: new(descriptorpb.MessageOptions),
				Field: []*descriptorpb.FieldDescriptorProto{field}, EnumType: []*descriptorpb.EnumDescriptorProto{enum},
			}
			fd.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Envelope"), NestedType: []*descriptorpb.DescriptorProto{inner}}}
			switch tc.name {
			case "real oneof", "missing oneof", "optional only":
				proto.SetExtension(inner.Options, v2.E_TypeContract, &v2.TypeContractOptions{AlgebraKind: v2.TypeAlgebraKind_TYPE_ALGEBRA_KIND_SUM_ONEOF})
				if tc.name != "missing oneof" {
					inner.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("_value")}}
					field.OneofIndex = proto.Int32(0)
					field.Proto3Optional = proto.Bool(tc.name == "optional only")
				}
			case "unknown field join":
				proto.SetExtension(field.Options, v2.E_FieldContract, &v2.FieldContractOptions{CrdtJoin: -1})
			case "invalid nested fault", "invalid top-level fault":
				proto.SetExtension(opts, v2.E_ErrorContract, &v2.ErrorContractOptions{FaultClass: 99})
				if tc.name == "invalid top-level fault" {
					fd.EnumType, inner.EnumType = inner.EnumType, nil
				}
			case "inferred status":
				proto.SetExtension(opts, v2.E_ErrorContract, &v2.ErrorContractOptions{Message: "invalid input"})
			case "invalid status", "official status wins":
				proto.SetExtension(opts, v2.E_ErrorContract, &v2.ErrorContractOptions{StatusCode: 900})
				if tc.name == "official status wins" {
					proto.SetExtension(opts, kerrors.E_Code, int32(422))
				}
			case "v2 overrides v1":
				proto.SetExtension(opts, v1.E_Error, &v1.ErrorOptions{HttpStatus: 300})
				proto.SetExtension(opts, v2.E_ErrorContract, &v2.ErrorContractOptions{StatusCode: 422})
			}
			checkContractResult(t, fds, tc.issue)
		})
	}
}
