package sfopts

import (
	"testing"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestDecodeCellPolicyAndContracts(t *testing.T) {
	svcOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(svcOpts, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		Domain:  "cms",
		Owner:   "team-cms",
		Summary: "Article management",
		State: &sfarchv2.StateSpec{
			StateMessage: "cms.v1.Article",
			AccessMode:   sfarchv2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE,
			Durability:   &sfarchv2.DurabilitySpec{StorageRef: "db:cms_articles"},
			ScopeField:   "space_id",
			VersionField: "version",
		},
		DependsOn:      []string{"audit.v1.AuditService", "db:cms_articles"},
		Deployment:     &sfarchv2.DeploymentSpec{Unit: "cms-api"},
		Internal:       true,
		ConsumesEvents: []string{"cms.v1.ArticlePublished"},
		Meta:           map[string]string{"tier": "core"},
	})

	mtdOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(mtdOpts, sfarchv2.E_Port, &sfarchv2.PortOptions{
		Policy: &sfarchv2.PolicySpec{
			Auth: &sfarchv2.AuthPolicySpec{
				Permissions: []string{"article:write"},
				Roles:       []string{"editor"},
				ScopeField:  "space_id",
			},
			RateLimit:   &sfarchv2.RateLimitPolicySpec{RequestsPerMinute: 120, Scope: "user"},
			Cache:       &sfarchv2.CachePolicySpec{TtlSeconds: 30, KeyFields: []string{"id"}},
			Idempotent:  true,
			AuditLog:    true,
			TimeoutMs:   2500,
			Transaction: "required",
		},
		EmitsEvents: []string{"cms.v1.ArticleCreated"},
		Meta:        map[string]string{"mcp_tool": "cms_create"},
	})
	proto.SetExtension(mtdOpts, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{Post: "/v1/articles"},
		Body:    "article",
	})

	fldOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(fldOpts, sfarchv2.E_FieldContract, &sfarchv2.FieldContractOptions{
		Pii:        true,
		Filterable: true,
		Sortable:   true,
		Immutable:  true,
		Column:     "author_email",
		SqlType:    "VARCHAR(128)",
		Unique:     true,
		Index:      true,
		Json:       true,
		Meta:       map[string]string{"ui": "email"},
	})

	errOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(errOpts, sfarchv2.E_ErrorContract, &sfarchv2.ErrorContractOptions{
		StatusCode: 409,
		Message:    "already exists",
		Retryable:  true,
		I18NKey:    "err.article.exists",
	})

	fdp := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("cms/v1/article.proto"),
		Package: proto.String("cms.v1"),
		Syntax:  proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("ErrorReason"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("EXISTS"), Number: proto.Int32(1), Options: errOpts},
				},
			},
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Article"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("email"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: fldOpts},
				},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("ArticleService"),
				Options: svcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Create"), InputType: proto.String(".cms.v1.Article"), OutputType: proto.String(".cms.v1.Article"), Options: mtdOpts},
				},
			},
		},
	}

	fd, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatal(err)
	}

	so, ok := GetCellOptions(fd.Services().Get(0))
	if !ok || so.Domain != "cms" || so.Owner != "team-cms" || so.State.GetStateMessage() != "cms.v1.Article" || so.State.GetDurability().GetStorageRef() != "db:cms_articles" ||
		so.State.ScopeField != "space_id" || so.State.VersionField != "version" ||
		len(so.DependsOn) != 2 || so.DependsOn[0] != "audit.v1.AuditService" || so.DependsOn[1] != "db:cms_articles" ||
		so.Deployment.GetUnit() != "cms-api" || !so.Internal ||
		len(so.ConsumesEvents) != 1 || so.ConsumesEvents[0] != "cms.v1.ArticlePublished" ||
		so.Meta["tier"] != "core" {
		t.Fatalf("unexpected service options: ok=%t %+v", ok, so)
	}
	port, ok := GetPortOptions(fd.Services().Get(0).Methods().Get(0))
	mo := port.GetPolicy()
	if !ok || mo == nil || mo.Auth == nil || len(mo.Auth.Permissions) != 1 || mo.Auth.Roles[0] != "editor" || mo.Auth.ScopeField != "space_id" ||
		mo.RateLimit.RequestsPerMinute != 120 || mo.Cache.TtlSeconds != 30 || !mo.Idempotent || !mo.AuditLog || mo.TimeoutMs != 2500 || mo.Transaction != "required" ||
		len(port.EmitsEvents) != 1 || port.EmitsEvents[0] != "cms.v1.ArticleCreated" ||
		port.Meta["mcp_tool"] != "cms_create" {
		t.Fatalf("unexpected method options: ok=%t %+v", ok, mo)
	}
	hr, ok := GetHTTPRule(fd.Services().Get(0).Methods().Get(0))
	if !ok || hr.Method != "POST" || hr.Path != "/v1/articles" || hr.Body != "article" {
		t.Fatalf("unexpected HTTP rule: ok=%t %+v", ok, hr)
	}
	fo, ok := GetFieldContractOptions(fd.Messages().Get(0).Fields().Get(0))
	if !ok || !fo.Pii || !fo.Filterable || !fo.Sortable || !fo.Immutable || fo.Column != "author_email" || fo.SqlType != "VARCHAR(128)" || !fo.Unique || !fo.Index || !fo.Json || fo.Meta["ui"] != "email" {
		t.Fatalf("unexpected field options: ok=%t %+v", ok, fo)
	}
	eo, ok := GetErrorContractOptions(fd.Enums().Get(0).Values().Get(1))
	if !ok || eo.StatusCode != 409 || eo.Message != "already exists" || !eo.Retryable || eo.I18NKey != "err.article.exists" {
		t.Fatalf("unexpected error options: ok=%t %+v", ok, eo)
	}
}

func TestDecodeArchV2Extensions(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, sfarchv2.E_FileArch, &sfarchv2.FileArchOptions{
		Manifest: &sfarchv2.ArchitectureManifest{
			ArchId:  "iot-actors",
			Version: "2.0.0",
			Topology: &sfarchv2.TopologySpec{
				Name:        "mesh",
				Combinators: []sfarchv2.CompositionCombinator{sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_FEEDBACK},
				Channels: []*sfarchv2.ChannelSpec{
					{
						Id:           "twin-in",
						Src:          &sfarchv2.EndpointRef{Cell: "external", Port: "telemetry"},
						Dst:          &sfarchv2.EndpointRef{Cell: "iot.v1.TwinActor", Port: "on_telemetry"},
						Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
						Backpressure: &sfarchv2.BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC, Capacity: 1024},
						Locality:     sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA,
					},
				},
			},
		},
	})

	svcOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(svcOpts, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		CellId:   "twin",
		Domain:   "iot",
		Internal: true,
		State: &sfarchv2.StateSpec{
			StateMessage: "iot.v1.TwinState",
			AccessMode:   sfarchv2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE,
		},
		Concurrency: &sfarchv2.ConcurrencySpec{
			Model:            sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER,
			PartitionKeyExpr: "msg.device_id",
		},
		Supervision: &sfarchv2.SupervisionSpec{
			Strategy:      sfarchv2.SupervisionStrategy_SUPERVISION_STRATEGY_ONE_FOR_ONE,
			MaxRestarts:   5,
			WindowSeconds: 60,
		},
		Deployment: &sfarchv2.DeploymentSpec{
			Unit:         "edge",
			Language:     sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO,
			LocalityZone: "zone-a",
		},
	})

	mtdOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(mtdOpts, sfarchv2.E_Port, &sfarchv2.PortOptions{
		PortName:    "on_telemetry",
		Interaction: sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
		Policy: &sfarchv2.PolicySpec{
			Idempotent: true,
			AuditLog:   true,
			Auth:       &sfarchv2.AuthPolicySpec{Permissions: []string{"iot:write"}},
		},
	})

	msgOpts := &descriptorpb.MessageOptions{}
	proto.SetExtension(msgOpts, sfarchv2.E_TypeContract, &sfarchv2.TypeContractOptions{
		AlgebraKind: sfarchv2.TypeAlgebraKind_TYPE_ALGEBRA_KIND_CRDT_STATE,
		CrdtJoin:    sfarchv2.CrdtJoinSemantics_CRDT_JOIN_SEMANTICS_LWW_REGISTER,
	})

	fldOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(fldOpts, sfarchv2.E_FieldContract, &sfarchv2.FieldContractOptions{
		Pii:          true,
		PartitionKey: true,
	})

	errOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(errOpts, sfarchv2.E_ErrorContract, &sfarchv2.ErrorContractOptions{
		StatusCode: 500,
		Retryable:  true,
		FaultClass: sfarchv2.FaultClass_FAULT_CLASS_FATAL_RESTART_ACTOR,
	})

	fdp := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("iot/v1/twin.proto"),
		Package: proto.String("iot.v1"),
		Syntax:  proto.String("proto3"),
		Options: fileOpts,
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("TwinFault"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("TWIN_FAULT_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("TWIN_FAULT_PANIC"), Number: proto.Int32(1), Options: errOpts},
				},
			},
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:    proto.String("TwinState"),
				Options: msgOpts,
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("device_id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: fldOpts},
				},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("TwinActor"),
				Options: svcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("OnTelemetry"), InputType: proto.String(".iot.v1.TwinState"), OutputType: proto.String(".iot.v1.TwinState"), Options: mtdOpts},
				},
			},
		},
	}

	fd, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatal(err)
	}

	fa, ok := GetFileArchOptions(fd)
	if !ok || fa.Manifest.ArchId != "iot-actors" || len(fa.Manifest.Topology.Channels) != 1 || fa.Manifest.Topology.Channels[0].Backpressure.Capacity != 1024 {
		t.Fatalf("unexpected file arch options: ok=%t %+v", ok, fa)
	}
	co, ok := GetCellOptions(fd.Services().Get(0))
	if !ok || co.CellId != "twin" || co.Concurrency.Model != sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER || co.Deployment.LocalityZone != "zone-a" {
		t.Fatalf("unexpected cell options: ok=%t %+v", ok, co)
	}
	po, ok := GetPortOptions(fd.Services().Get(0).Methods().Get(0))
	if !ok || po.PortName != "on_telemetry" || !po.Policy.Idempotent {
		t.Fatalf("unexpected port options: ok=%t %+v", ok, po)
	}
	mo := po.GetPolicy()
	if mo == nil || !mo.Idempotent || !mo.AuditLog || mo.Auth == nil || mo.Auth.Permissions[0] != "iot:write" {
		t.Fatalf("unexpected effective method options: ok=%t %+v", ok, mo)
	}
	tc, ok := GetTypeContractOptions(fd.Messages().Get(0))
	if !ok || tc.AlgebraKind != sfarchv2.TypeAlgebraKind_TYPE_ALGEBRA_KIND_CRDT_STATE {
		t.Fatalf("unexpected type contract options: ok=%t %+v", ok, tc)
	}
	fc, ok := GetFieldContractOptions(fd.Messages().Get(0).Fields().Get(0))
	if !ok || !fc.Pii || !fc.PartitionKey || !IsFieldPII(fd.Messages().Get(0).Fields().Get(0)) {
		t.Fatalf("unexpected field contract options: ok=%t %+v", ok, fc)
	}
	ec, ok := GetErrorContractOptions(fd.Enums().Get(0).Values().Get(1))
	if !ok || ec.FaultClass != sfarchv2.FaultClass_FAULT_CLASS_FATAL_RESTART_ACTOR || !ec.Retryable {
		t.Fatalf("unexpected error contract options: ok=%t %+v", ok, ec)
	}
}

func TestScopeFieldHasCrossLanguageIdentifier(t *testing.T) {
	for _, tc := range []struct {
		kind  descriptorpb.FieldDescriptorProto_Type
		valid bool
	}{
		{descriptorpb.FieldDescriptorProto_TYPE_STRING, true},
		{descriptorpb.FieldDescriptorProto_TYPE_INT64, true},
		{descriptorpb.FieldDescriptorProto_TYPE_UINT32, true},
		{descriptorpb.FieldDescriptorProto_TYPE_BOOL, true},
		{descriptorpb.FieldDescriptorProto_TYPE_FLOAT, false},
		{descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, false},
		{descriptorpb.FieldDescriptorProto_TYPE_BYTES, false},
	} {
		t.Run(tc.kind.String(), func(t *testing.T) {
			options := &descriptorpb.MethodOptions{}
			proto.SetExtension(options, sfarchv2.E_Port, &sfarchv2.PortOptions{Policy: &sfarchv2.PolicySpec{Auth: &sfarchv2.AuthPolicySpec{ScopeField: "account"}}})
			fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
				Name: proto.String("test.proto"), Package: proto.String("test.v1"), Syntax: proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Request"), Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("account"), Number: proto.Int32(1), Type: tc.kind.Enum()}}}},
				Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("TestService"), Method: []*descriptorpb.MethodDescriptorProto{{
					Name: proto.String("Read"), InputType: proto.String(".test.v1.Request"), OutputType: proto.String(".test.v1.Request"), Options: options,
				}}}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateMethodPolicy(fd.Services().Get(0).Methods().Get(0)); (err == nil) != tc.valid {
				t.Errorf("want valid %v: %v", tc.valid, err)
			}
		})
	}
}
