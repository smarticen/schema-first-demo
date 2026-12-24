package cli

import (
	"fmt"
	"os"

	"schema-first-demo/internal/plugin/sferrors"
	"schema-first-demo/internal/plugin/sfpolicy"
	"schema-first-demo/internal/plugin/sftemplate"
	"schema-first-demo/internal/plugin/sftopology"

	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "sf",
		Short: "Schema-First Kratos Layout v3 CLI & protoc plugin suite",
		Long:  "Single-binary CLI built on go-kratos/kratos-layout v3 (SQL + sqlc + Atlas + Wire) with sf.v1 Protobuf extensions, composable protoc plugins (errors, policy, topology, template), custom layouts (-r/-b), and overridable templates.",
	}

	root.AddCommand(
		newDoctorCmd(),
		newToolsCmd(),
		newNewCmd(),
		newTemplateCmd(),
		newAddCmd(),
		newMigrateCmd(),
		newDocsCmd(),
		newLintCmd(),
		newGenerateCmd(),
		newQualityCmd(),
		newDevCmd(),
		newVerifyCmd(),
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
		case "errors":
			err = sferrors.Run()
		case "policy":
			err = sfpolicy.Run()
		case "topology":
			err = sftopology.Run()
		case "template":
			err = sftemplate.Run()
		default:
			err = fmt.Errorf("unknown internal plugin: %s (expected errors, policy, topology, or template)", target)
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

func newDoctorCmd() *cobra.Command {
	var strictQuality bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check installed ecosystem CLI tools and optional quality tools",
		RunE:  func(*cobra.Command, []string) error { return runDoctorWithOptions(strictQuality) },
	}
	cmd.Flags().BoolVar(&strictQuality, "strict-quality", false, "exit non-zero if optional quality shift-left tools are missing")
	return cmd
}

func newToolsCmd() *cobra.Command {
	var installQuality bool
	tools := &cobra.Command{Use: "tools", Short: "Manage external open-source CLI tools"}
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install buf, sqlc, wire, protoc-gen-go, protoc-gen-go-grpc, protoc-gen-go-http, protoc-gen-openapi, and atlas",
		RunE: func(*cobra.Command, []string) error {
			if err := runToolsInstall(); err != nil {
				return err
			}
			if installQuality {
				return runQualityToolsInstall()
			}
			return nil
		},
	}
	installCmd.Flags().BoolVar(&installQuality, "quality", false, "also install Go quality shift-left tools (golangci-lint, deadcode, lefthook) and print hints for others")
	tools.AddCommand(installCmd)
	return tools
}

func newNewCmd() *cobra.Command {
	var name, module, db, repo, branch string
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Scaffold a standalone project from the built-in kratos-layout v3 or a custom layout repo (-r/-b)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return NewWithOptions(NewOptions{
				TargetDir: args[0],
				Name:      name,
				GoModule:  module,
				DB:        db,
				Repo:      repo,
				Branch:    branch,
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "project name (defaults to directory name)")
	cmd.Flags().StringVar(&module, "module", "", "Go module path (e.g. example.com/myapp)")
	cmd.Flags().StringVar(&db, "db", "sqlite", "database engine: sqlite | postgres | mysql")
	cmd.Flags().StringVarP(&repo, "repo", "r", "", "custom layout Git URL or local directory (Kratos-style)")
	cmd.Flags().StringVarP(&branch, "branch", "b", "", "branch or tag for custom Git layout repo")
	return cmd
}

func newTemplateCmd() *cobra.Command {
	tcmd := &cobra.Command{
		Use:   "template",
		Short: "Export built-in codegen/layout templates or initialize custom template dirs",
	}

	var layout bool
	exportCmd := &cobra.Command{
		Use:   "export [dir]",
		Short: "Export built-in codegen templates (default .sf/templates) or the full project layout (--layout)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			out := ".sf/templates"
			if layout {
				out = "./custom-layout"
			}
			if len(args) == 1 {
				out = args[0]
			}
			return ExportTemplates(out, layout)
		},
	}
	exportCmd.Flags().BoolVar(&layout, "layout", false, "export the built-in kratos-layout project template instead of codegen templates")
	tcmd.AddCommand(exportCmd)

	tcmd.AddCommand(&cobra.Command{
		Use:   "init <dir>",
		Short: "Scaffold a starter custom template directory driven by Protobuf descriptors and sf.v1 options",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return InitCustomTemplate(args[0])
		},
	})
	return tcmd
}

func newAddCmd() *cobra.Command {
	add := &cobra.Command{Use: "add", Short: "Add API resources to a kratos-layout project"}
	var dir, fields string
	var noSoftDelete bool
	res := &cobra.Command{
		Use:     "resource <name>",
		Aliases: []string{"domain"},
		Short:   "Generate api/<name>/v1/<name>.proto and error_reason.proto with sf.v1 options",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return AddResource(dir, args[0], fields, !noSoftDelete)
		},
	}
	res.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	res.Flags().StringVar(&fields, "fields", "title:string,content:string", "comma-separated field definitions (name:type)")
	res.Flags().BoolVar(&noSoftDelete, "no-soft-delete", false, "omit Status enum / soft-delete support")
	add.AddCommand(res)
	return add
}

func newLintCmd() *cobra.Command {
	var dir string
	var breaking bool
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Run buf lint, optional buf breaking, SQLite migration replay, and Clean Architecture layer lint",
		RunE:  func(*cobra.Command, []string) error { return Lint(dir, breaking) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	cmd.Flags().BoolVar(&breaking, "breaking", false, "run buf breaking against git HEAD")
	return cmd
}

func newGenerateCmd() *cobra.Command {
	var dir, out string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate proto stubs, errors, policy middleware, SQL, layers, custom templates, Atlas, sqlc & Wire",
		RunE:  func(*cobra.Command, []string) error { return GenerateTo(dir, out) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVarP(&out, "out", "o", "", "output directory for schema-only sources (default ./out/<name>)")
	return cmd
}

func newDevCmd() *cobra.Command {
	var dir, out string
	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Apply pending migrations and start the Kratos HTTP/gRPC server (go run ./cmd/server -conf ./configs)",
		RunE:  func(*cobra.Command, []string) error { return DevTo(dir, out) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVarP(&out, "out", "o", "", "output directory for schema-only sources (default ./out/<name>)")
	return cmd
}

func newVerifyCmd() *cobra.Command {
	var dir, out string
	var checkDrift, noQuality, strictTools bool
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Run lint, generate, optional drift check, quality check, go vet, go test, and go build",
		RunE: func(*cobra.Command, []string) error {
			return VerifyWithOptions(VerifyOptions{
				ProjectDir:  dir,
				OutDir:      out,
				CheckDrift:  checkDrift,
				NoQuality:   noQuality,
				StrictTools: strictTools,
			})
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVarP(&out, "out", "o", "", "keep generated app in this directory when verifying a schema-only source")
	cmd.Flags().BoolVar(&checkDrift, "check-drift", false, "fail on modified or untracked generated files")
	cmd.Flags().BoolVar(&noQuality, "no-quality", false, "skip quality shift-left checks")
	cmd.Flags().BoolVar(&strictTools, "strict-tools", false, "fail if optional external quality tools are missing")
	return cmd
}

func newPluginCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "_plugin <errors|policy|topology|template>",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			switch args[0] {
			case "errors":
				return sferrors.Run()
			case "policy":
				return sfpolicy.Run()
			case "topology":
				return sftopology.Run()
			case "template":
				return sftemplate.Run()
			default:
				return fmt.Errorf("unknown internal plugin: %s", args[0])
			}
		},
	}
}
