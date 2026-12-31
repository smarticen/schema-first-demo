package codegen

import (
	"fmt"
	"strings"

	"schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
)

// GoPipeline references the actual protoc-gen-go message identifiers, including
// nested messages and imports from different packages with the same name.
type GoPipeline struct {
	Name, Input, Output string
	Capacity            uint32
	Steps               []GoPipelineStep
}

// PipelineDispatch binds a validated behavior to its complete typed plan.
type PipelineDispatch struct {
	Actor    *ServiceModel
	Pipeline GoPipeline
}

type GoPipelineStep struct {
	Name, Input, Output       string
	Parallelism, NextCapacity uint32
}

// Local pipelines and typed mailboxes can share an input package, including
// nested messages. Allocate each import alias once for the runtime file.
func (p *ProjectModel) projectLocalWorkers(files []*protogen.File) error {
	plans, warnings := p.Arch.LocalPipelines(sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
	p.PipelineWarnings = warnings
	for _, s := range p.Services {
		if s.Cell == nil {
			continue
		}
		sup := s.Cell.Supervision
		if !sup.OneForOne() {
			p.PipelineWarnings = append(p.PipelineWarnings, fmt.Sprintf("[WARN] Go cell %s: group supervision, parent links and circuit breakers need application wiring; Proto.Actor uses one-for-one restart limits", s.FullName))
		}
	}
	if !p.NeedsStreams() && !p.NeedsActors() {
		return nil
	}
	messages := make(map[string]*protogen.Message)
	var index func([]*protogen.Message)
	index = func(all []*protogen.Message) {
		for _, m := range all {
			if !m.Desc.IsMapEntry() {
				messages[string(m.Desc.FullName())] = m
				index(m.Messages)
			}
		}
	}
	for _, f := range files {
		index(f.Messages)
	}
	aliases := map[protogen.GoImportPath]string{}
	message := func(name string) (string, error) {
		m, ok := messages[strings.TrimPrefix(name, ".")]
		if !ok {
			return "", fmt.Errorf("unknown worker message %q", name)
		}
		id := m.GoIdent
		alias := aliases[id.GoImportPath]
		if alias == "" {
			alias = fmt.Sprintf("pipelinepb%d", len(aliases))
			aliases[id.GoImportPath] = alias
			p.PipelineImports = append(p.PipelineImports, RequestPackageModel{PkgAlias: alias, PkgImportPath: string(id.GoImportPath)})
		}
		return "*" + alias + "." + id.GoName, nil
	}
	names := make(map[string]string)
	resources := make(map[string]string)
	for _, s := range p.PipelineCells() {
		name := s.Resource + "Pipeline"
		if prev := names[name]; prev != "" {
			return fmt.Errorf("services %s and %s both generate New%s", prev, s.FullName, name)
		}
		names[name] = s.FullName
		resources[s.FullName] = s.Resource
	}
	for _, plan := range plans {
		entry := plan.Stages[0]
		resource, ok := resources[plan.Name]
		if !ok {
			return fmt.Errorf("no Go kernel for pipeline entry %s", plan.Name)
		}
		name := resource + "LocalPipeline"
		if prev := names[name]; prev != "" {
			return fmt.Errorf("services %s and %s both generate New%s", prev, plan.Name, name)
		}
		names[name] = plan.Name
		out := GoPipeline{Name: name, Capacity: entry.Capacity}
		for i, stage := range plan.Stages {
			input, err := message(stage.Input.MessageType)
			if err != nil {
				return err
			}
			output, err := message(stage.Output.MessageType)
			if err != nil {
				return err
			}
			step := GoPipelineStep{Name: stage.Cell.FullName, Input: input, Output: output, Parallelism: stage.Parallelism}
			if i+1 < len(plan.Stages) {
				step.NextCapacity = plan.Stages[i+1].Capacity
			}
			out.Steps = append(out.Steps, step)
		}
		out.Input = out.Steps[0].Input
		out.Output = out.Steps[len(out.Steps)-1].Output
		p.LocalPipelines = append(p.LocalPipelines, out)
		for _, owner := range p.SingleWriterCells() {
			if d := owner.Cell.PipelineDispatch; d != nil && d.Pipeline == plan.Name {
				p.LocalDispatches = append(p.LocalDispatches, PipelineDispatch{owner, out})
			}
		}
	}
	return p.projectActors(messages, message)
}
