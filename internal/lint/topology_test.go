package lint

import (
	"strings"
	"testing"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func svcOpt(internal bool, deps, consumes []string) *descriptorpb.ServiceOptions {
	var body []byte
	for _, d := range deps {
		body = protowire.AppendTag(body, 5, protowire.BytesType)
		body = protowire.AppendString(body, d)
	}
	if internal {
		body = protowire.AppendTag(body, 7, protowire.VarintType)
		body = protowire.AppendVarint(body, 1)
	}
	for _, c := range consumes {
		body = protowire.AppendTag(body, 8, protowire.BytesType)
		body = protowire.AppendString(body, c)
	}
	var wrap []byte
	wrap = protowire.AppendTag(wrap, sfopts.ExtService, protowire.BytesType)
	wrap = protowire.AppendBytes(wrap, body)
	out := &descriptorpb.ServiceOptions{}
	_ = proto.Unmarshal(wrap, out)
	return out
}

func mtdOpt(emits []string, httpGet string) *descriptorpb.MethodOptions {
	var out descriptorpb.MethodOptions
	var wrap []byte
	if len(emits) > 0 {
		var body []byte
		for _, e := range emits {
			body = protowire.AppendTag(body, 8, protowire.BytesType)
			body = protowire.AppendString(body, e)
		}
		wrap = protowire.AppendTag(wrap, sfopts.ExtMethod, protowire.BytesType)
		wrap = protowire.AppendBytes(wrap, body)
	}
	if httpGet != "" {
		var hbody []byte
		hbody = protowire.AppendTag(hbody, 2, protowire.BytesType)
		hbody = protowire.AppendString(hbody, httpGet)
		wrap = protowire.AppendTag(wrap, sfopts.ExtHTTPRule, protowire.BytesType)
		wrap = protowire.AppendBytes(wrap, hbody)
	}
	_ = proto.Unmarshal(wrap, &out)
	return &out
}

func hasCode(vs []TopologyViolation, code string) bool {
	for _, v := range vs {
		if v.Code == code {
			return true
		}
	}
	return false
}

func TestCheckTopologyValidAndViolations(t *testing.T) {
	// Valid graph: OrderService -> AuditService (internal), db:orders, cache:redis, emits OrderCreated consumed by AuditService
	validFDS := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("audit/v1/audit.proto"),
				Package: proto.String("audit.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("Req")},
					{Name: proto.String("Resp")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("AuditService"),
						Options: svcOpt(true, nil, []string{"order.v1.OrderCreated"}),
						Method: []*descriptorpb.MethodDescriptorProto{
							{Name: proto.String("Record"), InputType: proto.String(".audit.v1.Req"), OutputType: proto.String(".audit.v1.Resp")},
						},
					},
				},
			},
			{
				Name:    proto.String("order/v1/order.proto"),
				Package: proto.String("order.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("OrderCreated")},
					{Name: proto.String("CreateReq")},
					{Name: proto.String("CreateResp")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("OrderService"),
						Options: svcOpt(false, []string{"audit.v1.AuditService", "db:orders", "cache:redis"}, nil),
						Method: []*descriptorpb.MethodDescriptorProto{
							{
								Name:       proto.String("Create"),
								InputType:  proto.String(".order.v1.CreateReq"),
								OutputType: proto.String(".order.v1.CreateResp"),
								Options:    mtdOpt([]string{"order.v1.OrderCreated"}, "/v1/orders"),
							},
						},
					},
				},
			},
		},
	}

	vs, err := CheckTopology(validFDS, map[string]bool{"orders": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("expected 0 violations, got %v", vs)
	}

	// Invalid graph covering all 6 violation codes
	invalidFDS := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("a/v1/a.proto"),
				Package: proto.String("a.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("AService"),
						Options: svcOpt(true, []string{"b.v1.BService", "missing.v1.Ghost", "db:missing_tbl"}, []string{"no.such.Event"}),
						Method: []*descriptorpb.MethodDescriptorProto{
							{
								Name:       proto.String("Call"),
								InputType:  proto.String(".a.v1.M"),
								OutputType: proto.String(".a.v1.M"),
								Options:    mtdOpt([]string{"no.such.Emitted"}, "/v1/a"),
							},
						},
					},
				},
			},
			{
				Name:    proto.String("b/v1/b.proto"),
				Package: proto.String("b.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("BService"),
						Options: svcOpt(false, []string{"a.v1.AService"}, nil),
						Method: []*descriptorpb.MethodDescriptorProto{
							{Name: proto.String("Call"), InputType: proto.String(".b.v1.M"), OutputType: proto.String(".b.v1.M")},
						},
					},
				},
			},
		},
	}

	vs, err = CheckTopology(invalidFDS, map[string]bool{"orders": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		"INTERNAL_HTTP_BINDING",
		"INTERNAL_DEP_ON_PUBLIC",
		"UNKNOWN_SERVICE_DEP",
		"UNKNOWN_DB_DEP",
		"UNKNOWN_EVENT",
		"DEPENDENCY_CYCLE",
	} {
		if !hasCode(vs, code) {
			var lines []string
			for _, v := range vs {
				lines = append(lines, v.String())
			}
			t.Errorf("expected violation %s, got:\n%s", code, strings.Join(lines, "\n"))
		}
	}
}
