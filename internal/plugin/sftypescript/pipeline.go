package sftypescript

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// A missing Protobuf-ES module invalidates the entire route. Never silently
// expose the remaining suffix as a standalone worker.
func nodePipelines(arch *archir.Architecture, services map[string]protoreflect.ServiceDescriptor, messages map[string]protoreflect.MessageDescriptor, symbols exports) ([]nodeCell, map[string]bool, []string) {
	plans, warnings := arch.LocalPipelines(v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
	claimed := make(map[string]bool)
	var cells []nodeCell
	for _, plan := range plans {
		entry := nodeCell{FullName: plan.Name}
		for _, stage := range plan.Stages {
			name := stage.Cell.FullName
			claimed[name] = true
			in := messages[strings.TrimPrefix(stage.Input.MessageType, ".")]
			out := messages[strings.TrimPrefix(stage.Output.MessageType, ".")]
			if services[name] == nil || in == nil || out == nil {
				warnings = append(warnings, fmt.Sprintf("[WARN] Node pipeline %s is topology only: %s needs generated Protobuf-ES descriptors for the service, %s and %s", plan.Name, name, stage.Input.MessageType, stage.Output.MessageType))
				continue
			}
			entry.Stages = append(entry.Stages, nodeCell{
				FullName: name, Command: symbols.message(in), Output: symbols.message(out),
				Capacity: stage.Capacity, Parallelism: stage.Parallelism, Block: true,
			})
		}
		if len(entry.Stages) == len(plan.Stages) {
			cells = append(cells, entry)
		}
	}
	return cells, claimed, warnings
}
