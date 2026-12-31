package sftypescript

import (
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

type viewPlan struct {
	Views, Commands         []viewBinding
	Paged, Single, Presence bool
}

type viewBinding struct {
	Service, Method, Key, Collection, ScopeField string
	Fields                                       []viewField
	Invalidates                                  []string
	Inputs, Required                             []PageField
}

type viewField struct {
	Name, Oneof, Case string
	Presence          bool
}

func (plan *Plan) bindViews(ops []archir.Operation) viewPlan {
	var result viewPlan
	if plan.node {
		return result
	}
	for _, op := range ops {
		binding := viewBinding{Service: op.Service, Method: codegen.ESMethod(op.Method)}
		if op.Kind == "command" {
			binding.Key = "/" + op.Service + "/" + op.Method
			binding.Invalidates = op.Invalidates
			binding.ScopeField = op.ScopeField
			cell := plan.Arch.CellByFullName[op.Service]
			method := cell.Descriptor().Methods().ByName(protoreflect.Name(op.Method))
			binding.bindCommand(method.Input(), op.ScopeField, cell.State)
			result.Commands = append(result.Commands, binding)
			continue
		}
		if op.View == "" {
			continue
		}
		binding.Key = op.View
		svc := plan.Arch.CellByFullName[op.Service].Descriptor()
		method := svc.Methods().ByName(protoreflect.Name(op.Method))
		fields := method.Output().Fields()
		if len(op.Projection) == 1 && fields.ByName(protoreflect.Name(op.Projection[0])).IsList() &&
			pageToken(method.Input(), "page_token") && pageToken(method.Output(), "next_page_token") {
			binding.Collection = esProperty(op.Projection[0])
			result.Paged = true
		} else {
			result.Single = true
		}
		for _, name := range op.Projection {
			field := viewField{Name: esProperty(name)}
			desc := fields.ByName(protoreflect.Name(name))
			if group := desc.ContainingOneof(); group != nil && !group.IsSynthetic() {
				field.Oneof, field.Case = esProperty(string(group.Name())), protoCamelCase(name)
			} else if desc.HasPresence() && desc.Message() == nil {
				// Protobuf-ES can expose an absent scalar's default via its prototype.
				field.Presence, result.Presence = true, true
			}
			binding.Fields = append(binding.Fields, field)
		}
		result.Views = append(result.Views, binding)
	}
	return result
}

// Only aggregate an unambiguous, projected collection with plain AIP-158
// tokens in both directions. Other shapes retain a single response.
func pageToken(msg protoreflect.MessageDescriptor, name protoreflect.Name) bool {
	f := msg.Fields().ByName(name)
	return f != nil && !f.HasPresence() && !f.IsList() && f.Kind() == protoreflect.StringKind
}

// A command is opt-in twice: the schema declares the operation and its host
// picks a subset of these controls. Other arguments stay with the host.
func (b *viewBinding) bindCommand(input protoreflect.MessageDescriptor, scope string, state archir.StateSpec) {
	root, _, _ := strings.Cut(scope, ".")
	for i := range input.Fields().Len() {
		f := input.Fields().Get(i)
		field := pageField(f)
		if field.Required {
			b.Required = append(b.Required, field)
		}
		opts, _ := sfopts.GetFieldContractOptions(f)
		protected := func(key string) bool {
			return key != "" && (key == field.Name || key == opts.GetColumn())
		}
		if !singlePageField(f) || !codegen.ValidModelName(field.Name) || field.Kind == "custom" ||
			field.OutputOnly || field.Immutable || opts.GetPii() || protected(root) ||
			protected(state.ScopeField) || protected(state.VersionField) ||
			input.ParentFile().Package() == "google.protobuf" {
			continue
		}
		b.Inputs = append(b.Inputs, field)
	}
}
