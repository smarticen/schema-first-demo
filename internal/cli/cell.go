package cli

import (
	"fmt"
	"path/filepath"

	"schema-first-demo/internal/codegen"

	"github.com/spf13/cobra"
)

type cellSpec struct {
	Name, Type, Paradigm, Module, Language string
	Capacity, Shards, Workers              uint32
}

func newAddCellCmd() *cobra.Command {
	var dir string
	spec := cellSpec{}
	cmd := &cobra.Command{
		Use:   "cell <name>",
		Short: "Model an internal actor, shard group, ring buffer, pipeline or CRDT replica",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			spec.Name = args[0]
			for flag, kind := range map[string]string{"shards": "sharded", "workers": "pipeline", "capacity": "ringbuf"} {
				if cmd.Flags().Changed(flag) && spec.Paradigm != kind {
					return fmt.Errorf("--%s requires --paradigm %s", flag, kind)
				}
			}
			return addCell(dir, spec)
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVar(&spec.Paradigm, "paradigm", "actor", "actor | sharded | ringbuf | pipeline | crdt")
	cmd.Flags().Uint32Var(&spec.Shards, "shards", 4, "shard count for sharded")
	cmd.Flags().Uint32Var(&spec.Workers, "workers", 1, "worker count for pipeline")
	cmd.Flags().Uint32Var(&spec.Capacity, "capacity", 1024, "power-of-two capacity for ringbuf")
	return cmd
}

func addCell(dir string, spec cellSpec) error {
	if !validDomain(spec.Name) {
		return fmt.Errorf("invalid cell name %q: use a lowercase identifier", spec.Name)
	}
	switch spec.Paradigm {
	case "actor", "crdt":
	case "sharded":
		if spec.Shards == 0 {
			return fmt.Errorf("--shards must be positive")
		}
	case "pipeline":
		if spec.Workers == 0 {
			return fmt.Errorf("--workers must be positive")
		}
	case "ringbuf":
		if spec.Capacity < 2 || spec.Capacity&(spec.Capacity-1) != 0 {
			return fmt.Errorf("--capacity must be a power of two >= 2")
		}
	default:
		return fmt.Errorf("unknown paradigm %q", spec.Paradigm)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return err
	}
	spec.Type, spec.Module = codegen.PascalName(spec.Name), cfg.GoModule
	spec.Language = "GO"
	if cfg.Target == targetTypeScript {
		spec.Language = "TYPESCRIPT"
	}
	override := modelTemplateDir(root, cfg)
	raw, err := codegen.RenderTemplate(override, "cell.proto.tmpl", spec)
	if err != nil {
		return err
	}
	path := filepath.Join(apiRoot(root), spec.Name, "v1", spec.Name+".proto")
	if err := createResourceFiles(root, []resourceFile{{path, raw}}); err != nil {
		return err
	}
	if cfg.Target == targetTypeScript {
		if spec.Paradigm == "ringbuf" || spec.Paradigm == "crdt" {
			fmt.Println("Node models this cell in topology only. Provide a compatible worker or use the Go target.")
		} else {
			fmt.Printf("Run sf generate, then edit the kernel in %s/server/cells/%s.v1.%sService.ts\n", cfg.Web.Dir, spec.Name, spec.Type)
		}
	}
	return nil
}
