package sfapp

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sftopology"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

func Run() error {
	var cfg Config
	var flags flag.FlagSet
	flags.StringVar(&cfg.Name, "name", "", "project name")
	flags.StringVar(&cfg.GoModule, "go_module", "", "application Go module")
	flags.StringVar(&cfg.Target, "target", backend.FullStack, "go, fullstack or typescript")
	flags.StringVar(&cfg.DB, "db", "", "none, sqlite, postgres or mysql")
	flags.StringVar(&cfg.TemplateDir, "dir", "", "template override directory")
	flags.StringVar(&cfg.Source, "source", "", "read application inputs from a local schema directory")
	flags.Func("project", "manage an application subdirectory of the working directory", func(value string) error {
		if value == "" || cfg.Project != "" {
			return fmt.Errorf("expected a single non-empty project path")
		}
		cfg.Project = value
		return nil
	})
	flags.Func("model", "resource input file or directory, or . for all inputs", func(value string) error {
		cfg.Models = append(cfg.Models, strings.TrimSuffix(value, "/"))
		return nil
	})
	return plugin.RunPortable(protogen.Options{ParamFunc: flags.Set}, func(gen *protogen.Plugin) error {
		return Generate(gen, cfg)
	})
}

// Generate always builds privately. Only an explicit local project may
// contribute prior migrations and receive a reconciled file set.
func Generate(gen *protogen.Plugin, cfg Config) error {
	if err := cfg.defaults(); err != nil {
		return err
	}
	if err := plugin.ValidateSchemas(gen); err != nil {
		return err
	}
	api, err := prepareAPI(gen, cfg)
	if err != nil {
		return err
	}
	if cfg.Project != "" {
		return withProject(cfg, func(p *project) error {
			return buildProject(gen, cfg, api, p)
		})
	}
	return buildProject(gen, cfg, api, nil)
}

func buildProject(gen *protogen.Plugin, cfg Config, api *contracts, p *project) error {
	root, err := os.MkdirTemp("", "protoc-gen-sf-app-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	for name, src := range api.sources {
		if err := writeFile(root, "proto/api/"+name, []byte(src)); err != nil {
			return err
		}
	}
	graph, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		ProtoFile: proto.CloneOf(api.set).File, FileToGenerate: api.inputs,
	})
	if err != nil {
		return err
	}
	if err := sftopology.GenerateForLanguage(graph, cfg.plan.Language); err != nil {
		return err
	}
	if err := writeFiles(root, "", graph.Response()); err != nil {
		return err
	}
	if err := cfg.plan.Generate(backend.Adapters{
		backend.TypeScriptPackage: func() error {
			if err := renderWeb(root, cfg, api.set, api.inputs); err != nil {
				return fmt.Errorf("web: %w", err)
			}
			return nil
		},
		backend.GoModule: func() error {
			if err := renderGo(root, cfg, api.set, api.inputs); err != nil {
				return fmt.Errorf("render Go: %w", err)
			}
			return nil
		},
	}, nil); err != nil {
		return err
	}
	if p != nil {
		return p.publish(root, cfg)
	}
	return emitProject(gen, root, cfg)
}
