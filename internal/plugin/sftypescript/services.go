package sftypescript

import (
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// ServicePlan selects the declarations emitted by Protobuf-ES, the SDK,
// the local backend and the browser console from the same application graph.
type ServicePlan struct {
	Excluded      []string
	HasBrowserRPC bool
	hosted        map[string]bool // SDK membership by key, local routing by value.
}

func PlanServices(files []*descriptorpb.FileDescriptorProto, arch *archir.Architecture, lang v2.TargetLanguage) ServicePlan {
	plan := ServicePlan{hosted: make(map[string]bool)}
	for _, file := range files {
		pkg := protoreflect.FullName(file.GetPackage())
		for _, svc := range file.GetService() {
			name := string(pkg.Append(protoreflect.Name(svc.GetName())))
			cell := arch.CellByFullName[name]
			if cell == nil || cell.Internal {
				// Exclude just the service. Other files may use its message types.
				plan.Excluded = append(plan.Excluded, name)
				continue
			}
			if !cell.IsInput() {
				// Linked remote dependencies supply descriptors only.
				continue
			}
			local := cell.Deployment.Language == lang
			plan.hosted[name] = local
			if local && !plan.HasBrowserRPC {
				// Fetch supports unary and server-streaming RPCs only.
				plan.HasBrowserRPC = slices.ContainsFunc(svc.GetMethod(), func(m *descriptorpb.MethodDescriptorProto) bool {
					return !m.GetClientStreaming()
				})
			}
		}
	}
	slices.Sort(plan.Excluded)
	return plan
}
