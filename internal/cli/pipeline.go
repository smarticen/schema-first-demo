package cli

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"schema-first-demo/internal/codegen"

	"github.com/spf13/cobra"
)

type pipelineSpec struct {
	Coordinator bool
	Name, Type  string
	Capacity    uint32
	Stages      []pipelineStage
}

type pipelineStage struct {
	Name, Service, Previous string
	Workers                 uint32
}

// A channel describes the handoff between two operators. The first stage
// receives work directly and therefore owns its own input queue.
func pipelineDefinition(name, stages string, capacity uint32) (pipelineSpec, error) {
	spec := pipelineSpec{Name: name, Capacity: capacity}
	if !validDomain(name) {
		return spec, fmt.Errorf("invalid pipeline name %q", name)
	}
	if capacity == 0 || capacity > math.MaxInt32 {
		return spec, fmt.Errorf("--capacity must be between 1 and %d", math.MaxInt32)
	}
	spec.Type = codegen.PascalName(name)
	seen := map[string]bool{}
	previous := ""
	for _, entry := range strings.Split(stages, ",") {
		label, n, has := strings.Cut(strings.TrimSpace(entry), ":")
		if !validModelName(label) {
			return spec, fmt.Errorf("invalid stage %q (expected name[:workers])", entry)
		}
		service := spec.Type + codegen.PascalName(label) + "Service"
		if seen[service] {
			return spec, fmt.Errorf("duplicate stage %q", label)
		}
		seen[service] = true
		workers := uint64(1)
		if has {
			parsed, err := strconv.ParseUint(n, 10, 31)
			if err != nil || parsed == 0 {
				return spec, fmt.Errorf("invalid worker count %q for stage %q", n, label)
			}
			workers = parsed
		}
		spec.Stages = append(spec.Stages, pipelineStage{Name: label, Service: service, Previous: previous, Workers: uint32(workers)})
		previous = service
	}
	if len(spec.Stages) < 2 {
		return spec, fmt.Errorf("a pipeline requires at least two stages, use sf add cell --paradigm pipeline for one stage")
	}
	return spec, nil
}

func newAddPipelineCmd() *cobra.Command {
	var dir, stages string
	var capacity uint32
	var coordinator bool
	cmd := &cobra.Command{
		Use:   "pipeline <name>",
		Short: "Create a bounded in-process pipeline over references to resident batches",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			steps := stages
			if coordinator && !cmd.Flags().Changed("stages") {
				// A superseded computation can still finish. Publishing belongs
				// after the actor has accepted a result for its current generation.
				steps = "inspect:2,compute:4"
			}
			spec, err := pipelineDefinition(args[0], steps, capacity)
			if err != nil {
				return err
			}
			root, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			cfg, err := LoadConfig(root)
			if err != nil {
				return err
			}
			if coordinator {
				if !cfg.plan().GoModule() {
					return fmt.Errorf("--coordinator requires a Go backend")
				}
				for _, stage := range spec.Stages {
					if stage.Service == spec.Type+"CoordinatorService" {
						return fmt.Errorf("stage %q conflicts with the generated coordinator", stage.Name)
					}
				}
				spec.Coordinator = true
			}
			raw, err := codegen.RenderTemplate(modelTemplateDir(root, cfg), "proto/pipeline.proto.tmpl", spec)
			if err != nil {
				return err
			}
			path := filepath.Join(apiRoot(root), spec.Name, "v1", spec.Name+".proto")
			if err := createResourceFiles(root, []resourceFile{{path, raw}}); err != nil {
				return err
			}
			entry := spec.Stages[0].Service
			if cfg.plan().NodeServer() {
				fmt.Printf("Run sf generate, edit %s/server/cells/ and call options.cells[%q].send(ref, signal).\n", cfg.Web.Dir, spec.Name+".v1."+entry)
			} else if coordinator {
				fmt.Printf("Run sf generate and pass your kernels to biz.New%sCoordinatorDispatch to get Proto.Actor props and a shared pipeline.\n", spec.Type)
			} else {
				fmt.Printf("Run sf generate and pass your kernels to biz.New%sLocalPipeline in RegisterArchitecture.\n", strings.TrimSuffix(entry, "Service"))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVar(&stages, "stages", "inspect:2,compute:4,publish:1", "ordered stages with optional worker counts (coordinator default inspect:2,compute:4)")
	cmd.Flags().BoolVar(&coordinator, "coordinator", false, "generate a Proto.Actor coordinator and state machine for the latest request (Go)")
	cmd.Flags().Uint32Var(&capacity, "capacity", 64, "maximum number of waiting batches at each input")
	return cmd
}
