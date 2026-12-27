package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestSDKHostedServicesMatchDeployment(t *testing.T) {
	req := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, nil).Request
	f := req.ProtoFile[0]
	proto.GetExtension(f.Service[0].Options, v2.E_Cell).(*v2.CellOptions).Deployment.Unit = "node"
	for name, lang := range map[string]v2.TargetLanguage{
		"Auto": 0,
		"Go":   v2.TargetLanguage_TARGET_LANGUAGE_GO,
		"Node": v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
	} {
		opts := &descriptorpb.ServiceOptions{}
		if lang != 0 {
			proto.SetExtension(opts, v2.E_Cell, &v2.CellOptions{Deployment: &v2.DeploymentSpec{Language: lang, Unit: strings.ToLower(name)}})
		}
		f.Service = append(f.Service, &descriptorpb.ServiceDescriptorProto{
			Name: proto.String(name), Options: opts,
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name: proto.String("Echo"), InputType: proto.String(".mesh.v1.State"), OutputType: proto.String(".mesh.v1.State"),
			}},
		})
	}
	for _, node := range []bool{false, true} {
		gen, err := (protogen.Options{}).New(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := generate(gen, "", node); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for _, file := range gen.Response().File {
			files[file.GetName()] = file.GetContent()
		}
		sdk := files["sdk.ts"]
		if !strings.Contains(sdk, `"mesh.v1.Go": service1`) || !strings.Contains(sdk, `"mesh.v1.Node": service2`) ||
			strings.Contains(sdk, "WorkerService") {
			t.Fatalf("SDK should expose all public declarations: %s", sdk)
		}
		want := "service0,service1,"
		if node {
			want = "service0,service2,"
			registry := files["__sf_node/gen/registry.ts"]
			if strings.Contains(registry, "mesh.v1.Go") || !strings.Contains(registry, "mesh.v1.Node") ||
				!strings.Contains(registry, "mesh.v1.Auto") {
				t.Fatalf("wrong Node registry: %s", registry)
			}
		}
		_, rest, _ := strings.Cut(sdk, "hostedServices: readonly DescService[] = [")
		list, _, _ := strings.Cut(rest, "];")
		if got := strings.Join(strings.Fields(list), ""); got != want {
			t.Errorf("node=%t: hosted %q, want %q", node, got, want)
		}
	}
}
