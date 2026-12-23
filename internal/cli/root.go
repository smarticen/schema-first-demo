package cli

import (
	"fmt"
	"os"
	"strings"

	"schema-first-demo/internal/plugin/sfdocs"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sfts"
	"schema-first-demo/internal/tmplpack"
	"schema-first-demo/templates"

	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "sf",
		Short: "Schema-First Framework CLI (pure open-source ecosystem orchestrator)",
		Long:  "Single-binary Schema-First layout generator, linter, multicall protoc plugin, and project verifier.",
	}

	root.AddCommand(
		&cobra.Command{
			Use:   "doctor",
			Short: "Check installed ecosystem tools and version compatibility",
			RunE:  func(*cobra.Command, []string) error { return runDoctor() },
		},
		newToolsCmd(),
		newNewCmd(),
		newTemplateCmd(),
		newAddCmd(),
		newLintCmd(),
		newGenerateCmd(),
		newScaffoldCmd(),
		newDevCmd(),
		newVerifyCmd(),
		newUpgradeCmd(),
		newPluginCmd(),
	)
	return root
}

func Execute() {
	// Intercept multicall plugin invocations before Cobra parses flags so protogen sees clean os.Args.
	if len(os.Args) >= 3 && os.Args[1] == "_plugin" {
		target := os.Args[2]
		os.Args = []string{os.Args[0]}
		var err error
		switch target {
		case "go":
			err = sfgo.Run()
		case "ts":
			err = sfts.Run()
		case "docs":
			err = sfdocs.Run()
		default:
			err = fmt.Errorf("unknown internal plugin: %s", target)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := NewRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newToolsCmd() *cobra.Command {
	tools := &cobra.Command{Use: "tools", Short: "Manage external open-source CLI tools"}
	tools.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Install buf, sqlc, tbls, task, protoc-gen-*, goverter, and atlas",
		RunE:  func(*cobra.Command, []string) error { return runToolsInstall() },
	})
	return tools
}

func newNewCmd() *cobra.Command {
	var name, module, tmpl, db, modulesCSV string
	var varPairs []string
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Scaffold a standalone Schema-First project from presets, modules, local dirs, or git URLs",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			var modules []string
			if modulesCSV != "" {
				for _, m := range strings.Split(modulesCSV, ",") {
					if m = strings.TrimSpace(m); m != "" {
						modules = append(modules, m)
					}
				}
			}
			vars := map[string]string{}
			for _, kv := range varPairs {
				k, v, ok := strings.Cut(kv, "=")
				if !ok || strings.TrimSpace(k) == "" {
					return fmt.Errorf("invalid --var %q (expected key=value)", kv)
				}
				vars[strings.TrimSpace(k)] = v
			}
			return NewWithOptions(NewOptions{
				TargetDir: args[0],
				Name:      name,
				GoModule:  module,
				Template:  tmpl,
				Modules:   modules,
				DB:        db,
				Vars:      vars,
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "project name (defaults to directory name)")
	cmd.Flags().StringVar(&module, "module", "", "Go module path (e.g. example.com/myapp)")
	cmd.Flags().StringVar(&tmpl, "template", "fullstack", "preset name (fullstack|api-only|review-worker|go-review), local dir, or git URL")
	cmd.Flags().StringVar(&modulesCSV, "modules", "", "comma-separated composable module list (e.g. base,backend-go,docs-starlight)")
	cmd.Flags().StringVar(&db, "db", "sqlite", "database engine: sqlite | postgres")
	cmd.Flags().StringArrayVar(&varPairs, "var", nil, "custom template variable (key=value, repeatable)")
	return cmd
}

func newTemplateCmd() *cobra.Command {
	tcmd := &cobra.Command{
		Use:   "template",
		Short: "List, scaffold, and export customizable layout and deployment templates",
	}
	tcmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List built-in presets, composable modules, and ~/.sf/templates packs",
		RunE:  func(*cobra.Command, []string) error { return runTemplateList() },
	})
	var initName string
	initCmd := &cobra.Command{
		Use:   "init <dir>",
		Short: "Create a starter custom template pack directory with template.yaml",
		Args:  cobra.ExactArgs(1),
		RunE:  func(_ *cobra.Command, args []string) error { return tmplpack.InitPack(args[0], initName) },
	}
	initCmd.Flags().StringVar(&initName, "name", "", "template pack name (defaults to directory name)")
	tcmd.AddCommand(initCmd)

	tcmd.AddCommand(&cobra.Command{
		Use:   "export <name|deploy|snippets> <dir>",
		Short: "Export a built-in preset, module, deploy templates, or snippets for customization",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := tmplpack.ExportPack(templates.FS, args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("Exported template pack %q to %s\n", args[0], args[1])
			return nil
		},
	})
	return tcmd
}

func newAddCmd() *cobra.Command {
	add := &cobra.Command{Use: "add", Short: "Add schema-first building blocks to an existing project"}
	var dir string
	dom := &cobra.Command{
		Use:   "domain <name>",
		Short: "Generate starter <name>.proto and <name>.sql query files",
		Args:  cobra.ExactArgs(1),
		RunE:  func(_ *cobra.Command, args []string) error { return AddDomain(dir, args[0]) },
	}
	dom.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	add.AddCommand(dom)
	for _, kind := range []string{"service", "module"} {
		cmd := &cobra.Command{
			Use:   kind + " <name>",
			Short: "Add a unary " + kind + " contract without SQL",
			Args:  cobra.ExactArgs(1),
			RunE:  func(_ *cobra.Command, args []string) error { return addContract(dir, args[0], kind) }}
		cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
		add.AddCommand(cmd)
	}
	return add
}

func newLintCmd() *cobra.Command {
	var dir string
	var breaking bool
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Run buf lint, optional buf breaking, and SQLite-backed cross-schema lint",
		RunE:  func(*cobra.Command, []string) error { return Lint(dir, breaking) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	cmd.Flags().BoolVar(&breaking, "breaking", false, "run buf breaking against git HEAD")
	return cmd
}

func newGenerateCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Run full generation pipeline (Go, TS, OpenAPI, Atlas, sqlc, goverter, tbls, LikeC4, Starlight)",
		RunE:  func(*cobra.Command, []string) error { return Generate(dir) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	return cmd
}

func newScaffoldCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "scaffold",
		Short: "Safely generate missing internal/biz method stubs",
		RunE:  func(*cobra.Command, []string) error { return Scaffold(dir) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	return cmd
}

func newDevCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Concurrently start server, web app, and docs portal",
		RunE:  func(*cobra.Command, []string) error { return Dev(dir) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	return cmd
}

func newVerifyCmd() *cobra.Command {
	var dir string
	var checkDrift bool
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Run lint, generate, optional drift check, Go tests, and TS/docs builds",
		RunE:  func(*cobra.Command, []string) error { return Verify(dir, checkDrift) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	cmd.Flags().BoolVar(&checkDrift, "check-drift", false, "fail on staged, unstaged or untracked changes under gen/")
	return cmd
}

func newUpgradeCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Sync latest embedded .sf-proto schemas and missing governance files",
		RunE:  func(*cobra.Command, []string) error { return Upgrade(dir) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	return cmd
}

func newPluginCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "_plugin <go|ts|docs>",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			switch args[0] {
			case "go":
				return sfgo.Run()
			case "ts":
				return sfts.Run()
			case "docs":
				return sfdocs.Run()
			default:
				return fmt.Errorf("unknown internal plugin: %s", args[0])
			}
		},
	}
}
