package codegen

import (
	"fmt"
	"go/token"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type effectPlan struct {
	Package     string
	Consumers   []effectConsumer
	Imports     []RequestPackageModel
	Embeddings  bool
	HasTimeout  bool
	HasRequests bool
	HasGRPC     bool
	Parallel    bool
	AIP         bool
}

type effectConsumer struct {
	Name       string
	Embeddings bool
	Calls      []effectCall
	Queries    []effectQuery
}

type effectQuery struct {
	Name, Input, Result string
	Parallelism         uint32
	Join                bool
	Steps               []queryStep
}

type queryStep struct {
	Name, Output, Field, Setter string
}

type effectCall struct {
	Name, RPCName, FullName, Input, Output string
	Writer                                 bool
	GRPCClient                             bool
	TimeoutMS                              uint32
}

// Project only the methods requested by a consumer. The handler can come
// from an existing library, an application-owned port or a test double.
func (p *ProjectModel) goEffects() (effectPlan, error) {
	plan := effectPlan{Package: p.Package(), AIP: p.PipelineFieldBehavior}
	aliases := map[protogen.GoImportPath]string{}
	qualifier := func(path protogen.GoImportPath) string {
		if aliases[path] == "" {
			alias := fmt.Sprintf("effectpb%d", len(aliases))
			plan.Imports = append(plan.Imports, RequestPackageModel{PkgAlias: alias, PkgImportPath: string(path)})
			aliases[path] = alias
		}
		return aliases[path] + "."
	}
	typeOf := func(msg *protogen.Message) string {
		return "*" + qualifier(msg.GoIdent.GoImportPath) + msg.GoIdent.GoName
	}
	claimed := map[string]bool{}
	for _, s := range p.Services {
		if s.Cell == nil || s.Cell.Needs == nil {
			continue
		}
		if !token.IsIdentifier(s.Resource+"Effects") || claimed[s.Resource] {
			return plan, fmt.Errorf("%s: invalid or duplicate Go effect type %q", s.FullName, s.Resource+"Effects")
		}
		claimed[s.Resource] = true
		if b := p.Bindings; b != nil {
			name := s.Resource + "Effects"
			if b.Application == name || (b.TransactionEffect != "" && (name == "TransactionEffects" || name == "BindTransactionEffects")) {
				return plan, fmt.Errorf("%s: %s conflicts with application bindings", s.FullName, name)
			}
		}
		consumer := effectConsumer{Name: s.Resource, Embeddings: s.Cell.Needs.Embeddings}
		plan.Embeddings = plan.Embeddings || consumer.Embeddings
		seen := map[string]bool{"Embed": consumer.Embeddings, "EmbeddingHandler": consumer.Embeddings}
		// Distinct providers often share a method name such as Get. Only
		// qualify those collisions, and preserve the actual gRPC method.
		methods := make(map[string]*protogen.Method)
		count := make(map[string]int)
		for _, full := range s.Cell.Needs.Rpc {
			binding := s.Cell.Effects[full]
			md := binding.Method
			if md == nil || p.effectFiles[md.ParentFile().Path()] == nil {
				return plan, fmt.Errorf("%s: missing Go effect %q", s.FullName, full)
			}
			// Use the exact protogen identifiers, including import mappings,
			// for both locally generated and externally supplied clients.
			file := p.effectFiles[md.ParentFile().Path()]
			method := file.Services[md.Parent().Index()].Methods[md.Index()]
			methods[full] = method
			count[method.GoName]++
		}
		calls := make(map[string]effectCall)
		for _, full := range s.Cell.Needs.Rpc {
			binding, method := s.Cell.Effects[full], methods[full]
			call := effectCall{Name: method.GoName, RPCName: method.GoName, FullName: full, Input: typeOf(method.Input), Writer: binding.Writer, TimeoutMS: binding.TimeoutMS}
			if count[method.GoName] > 1 {
				call.Name = method.Parent.GoName + method.GoName
			}
			names := []string{call.Name, call.Name + "Handler"}
			if binding.GRPCChannel != "" {
				// Import-only service files may provide message bindings without
				// any generated client. Depend only on the chosen method.
				plan.HasGRPC, call.GRPCClient = true, true
				names = append(names, "Bind"+call.Name+"GRPC")
			}
			for _, name := range names {
				if !token.IsExported(name) || seen[name] {
					return plan, fmt.Errorf("%s: missing or conflicting Go effect %q", s.FullName, full)
				}
				seen[name] = true
			}
			plan.HasTimeout = plan.HasTimeout || call.TimeoutMS > 0
			if !call.Writer {
				call.Output = typeOf(method.Output)
				plan.HasRequests = true
			}
			consumer.Calls = append(consumer.Calls, call)
			calls[full] = call
		}
		if len(s.Cell.Queries) != 0 {
			if s.Cell.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
				return plan, fmt.Errorf("%s: cannot compose a fully custom implementation", s.FullName)
			}
			provider := "Provide" + s.Resource + "Effects"
			if seen[provider] {
				return plan, fmt.Errorf("%s: effect conflicts with %s", s.FullName, provider)
			}
			for _, m := range s.Methods {
				q := m.Composition
				if q == nil {
					continue
				}
				if s.IsCRUD && m.CRUDRole != "" {
					return plan, fmt.Errorf("%s.%s: compose conflicts with generated CRUD", s.FullName, m.ProtoName)
				}
				name := "Compose" + m.GoName
				if seen[name] {
					return plan, fmt.Errorf("%s: effect conflicts with %s", s.FullName, name)
				}
				seen[name] = true
				plan.Parallel = plan.Parallel || q.Parallelism > 1
				query := effectQuery{Name: name, Input: typeOf(m.Input), Result: strings.TrimPrefix(typeOf(m.Output), "*"), Parallelism: q.Parallelism, Join: q.Shape == "join"}
				for _, spec := range q.Calls {
					call := calls[spec.RPC]
					step := queryStep{Name: call.Name, Output: call.Output}
					if spec.Field != "" {
						field := m.Output.Fields[m.Output.Desc.Fields().ByName(protoreflect.Name(spec.Field)).Index()]
						step.Field = field.GoName
						step.Setter, _ = field.MethodName("Set")
					}
					query.Steps = append(query.Steps, step)
				}
				consumer.Queries = append(consumer.Queries, query)
			}
		}
		plan.Consumers = append(plan.Consumers, consumer)
	}
	return plan, nil
}
