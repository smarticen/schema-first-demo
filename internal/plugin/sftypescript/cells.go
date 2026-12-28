package sftypescript

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A registry entry is either a command kernel or a pipeline keyed by its head.
// The latter's individual kernels are never callable through the registry.
type nodeCell struct {
	FullName                      string
	Command, State, Output        messageRef
	Capacity, Parallelism, Shards uint32
	Block, Counter                bool
	KeyField                      string
	Stages                        []nodeCell
	Index                         int
}

type messageRef struct{ Module, Symbol string }

func (c nodeCell) ReverseStages() []nodeCell {
	stages := slices.Clone(c.Stages)
	slices.Reverse(stages)
	return stages
}

// Kernel indices make imports collision-free across packages, even for two
// pipelines using identical short service and message names.
func (m *model) indexKernels() {
	for i := range m.Cells {
		entry := &m.Cells[i]
		entry.Index = len(m.Kernels)
		if len(entry.Stages) == 0 {
			m.Kernels = append(m.Kernels, *entry)
			continue
		}
		m.Pipelines = true
		for j := range entry.Stages {
			step := &entry.Stages[j]
			step.Index = len(m.Kernels)
			m.Kernels = append(m.Kernels, *step)
		}
	}
}

// Imported state messages are emitted by protoc-gen-es with include_imports.
// Index declarations independently of RPC outputs so an incorrectly typed
// response cannot silently hide an opted-in state message.
func messageIndex(files []*protogen.File) map[string]protoreflect.MessageDescriptor {
	messages := make(map[string]protoreflect.MessageDescriptor)
	var index func(protoreflect.MessageDescriptors)
	index = func(list protoreflect.MessageDescriptors) {
		for i := 0; i < list.Len(); i++ {
			m := list.Get(i)
			if !m.IsMapEntry() {
				messages[string(m.FullName())] = m
			}
			index(m.Messages())
		}
	}
	for _, f := range files {
		index(f.Desc.Messages())
	}
	return messages
}

func nodeCells(files []*protogen.File, arch *archir.Architecture) ([]nodeCell, []string) {
	messages := messageIndex(files)
	services := make(map[string]protoreflect.ServiceDescriptor)
	for _, f := range files {
		// Only services explicitly requested here may acquire a Node handler.
		if f.Generate {
			for _, svc := range f.Services {
				services[string(svc.Desc.FullName())] = svc.Desc
			}
		}
	}

	symbols := make(exports)
	cells, claimed, warnings := nodePipelines(arch, services, messages, symbols)
	for _, cell := range arch.Cells {
		if claimed[cell.FullName] || services[cell.FullName] == nil || !cell.Internal || !cell.HasArchV2 ||
			cell.Deployment.Language != v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT {
			continue
		}
		model, err := localCell(cell, arch.Channels, messages, symbols)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("[WARN] Node cell %s is topology only: %v", cell.FullName, err))
			continue
		}
		if cell.Supervision != (archir.SupervisionSpec{}) {
			warnings = append(warnings, fmt.Sprintf("[WARN] Node cell %s isolates command errors, supervision/restart policies are topology only", cell.FullName))
		}
		cells = append(cells, model)
	}
	sort.Slice(cells, func(i, j int) bool { return cells[i].FullName < cells[j].FullName })
	sort.Strings(warnings)
	return cells, warnings
}

func localCell(c *archir.Cell, channels []*archir.Channel, messages map[string]protoreflect.MessageDescriptor, symbols exports) (nodeCell, error) {
	co := c.Concurrency
	model := nodeCell{FullName: c.FullName, Parallelism: 1}
	mailbox, err := c.LocalWorker()
	if err != nil {
		return model, err
	}
	port := c.Ports[0]
	for _, ch := range channels {
		if ch.Synthetic || (ch.Dst.Cell != c.FullName && ch.Src.Cell != c.FullName) {
			continue
		}
		if ch.Backpressure.IsRingBuffer() || ch.Transport == v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER {
			return model, fmt.Errorf("ring buffer transport requires an application worker or Go target")
		}
		return model, fmt.Errorf("explicit channel %q requires application routing", ch.ID)
	}
	model.Block, model.Capacity = !mailbox.DropNewest, mailbox.Capacity
	cmd := messages[strings.TrimPrefix(port.MessageType, ".")]
	if cmd == nil {
		return model, fmt.Errorf("command %q needs a generated Protobuf-ES descriptor", port.MessageType)
	}
	model.Command = symbols.message(cmd)
	// Only the starter's exact message shape gets the runnable arithmetic
	// example. Don't infer business rules from a random field named value.
	base := strings.TrimSuffix(c.ShortName, "Service")
	key := cmd.Fields().ByName("key")
	model.Counter = string(cmd.Name()) == base+"Command" && cmd.Fields().Len() == 2 &&
		key != nil && key.Kind() == protoreflect.StringKind && !key.IsList() && hasCounter(cmd)
	switch co.Model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE:
		model.Parallelism = max(co.Parallelism, 1)
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER, v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED:
		state := messages[strings.TrimPrefix(c.State.StateMessage, ".")]
		if state == nil {
			return model, fmt.Errorf("state_message %q needs a generated Protobuf-ES descriptor", c.State.StateMessage)
		}
		model.State = symbols.message(state)
		model.Counter = model.Counter && string(state.Name()) == base+"State" && state.Fields().Len() == 1 && hasCounter(state)
		if co.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED {
			model.Shards = co.EffectiveShardCount()
			model.KeyField = strings.TrimPrefix(co.PartitionKeyExpr, "msg.")
			field := cmd.Fields().ByName(protoreflect.Name(model.KeyField))
			if field == nil || field.IsList() || field.IsMap() || field.Kind() != protoreflect.StringKind {
				return model, fmt.Errorf("sharding requires a singular string field in msg.<field>")
			}
		}
	}
	return model, nil
}

func hasCounter(m protoreflect.MessageDescriptor) bool {
	v := m.Fields().ByName("value")
	return v != nil && v.Kind() == protoreflect.Uint64Kind && !v.IsList() && !v.HasPresence() &&
		v.Options().(*descriptorpb.FieldOptions).GetJstype() != descriptorpb.FieldOptions_JS_STRING
}
