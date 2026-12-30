package sftypescript

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"
)

type viewPlan struct {
	Views, Commands []viewBinding
}

type viewBinding struct {
	Service, Method, Key string
	Fields               []viewField
	Invalidates          []string
}

type viewField struct {
	Name, Oneof, Case string
}

func (plan *Plan) bindViews() (viewPlan, error) {
	var result viewPlan
	if plan.node {
		return result, nil
	}
	ids := make(map[string]bool)
	for _, op := range plan.Arch.InputOperations() {
		binding := viewBinding{Service: op.Service, Method: esMethod(op.Method)}
		if op.Kind == "command" {
			binding.Key = "/" + op.Service + "/" + op.Method
			binding.Invalidates = op.Invalidates
			result.Commands = append(result.Commands, binding)
			continue
		}
		if op.View == "" {
			continue
		}
		binding.Key = op.View
		ids[op.View] = true
		svc := plan.Arch.CellByFullName[op.Service].Descriptor()
		fields := svc.Methods().ByName(protoreflect.Name(op.Method)).Output().Fields()
		for _, name := range op.Projection {
			field := viewField{Name: esProperty(name)}
			if group := fields.ByName(protoreflect.Name(name)).ContainingOneof(); group != nil && !group.IsSynthetic() {
				field.Oneof, field.Case = esProperty(string(group.Name())), protoCamelCase(name)
			}
			binding.Fields = append(binding.Fields, field)
		}
		result.Views = append(result.Views, binding)
	}
	for _, cmd := range result.Commands {
		for _, id := range cmd.Invalidates {
			if !ids[id] {
				return result, fmt.Errorf("%s invalidates view %q outside the generated SDK", cmd.Key, id)
			}
		}
	}
	return result, nil
}
