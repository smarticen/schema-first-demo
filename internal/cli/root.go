package cli

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin/sfcrud"
	"schema-first-demo/internal/plugin/sferrors"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sfpolicy"
	"schema-first-demo/internal/plugin/sftemplate"
	"schema-first-demo/internal/plugin/sftopology"
	"schema-first-demo/internal/plugin/sftypescript"

	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "sf",
		Short: "Schema-first Go and TypeScript scaffolding & protoc plugins",
		Long:  "Model APIs and services with Protobuf. Generate independent Go (Kratos), TypeScript (Connect) and full-stack applications using Buf, protoc plugins and overridable templates.",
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
		newProveCmd(),
		newGenerateCmd(),
		newQualityCmd(),
		newDevCmd(),
		newVerifyCmd(),
		newPluginCmd(),
	)
	return root
}

// Both the direct protoc entry and Cobra use this registry.
var builtinPlugins = map[string]func() error{
	"crud":       sfcrud.Run,
	"errors":     sferrors.Run,
	"go":         sfgo.Run,
	"policy":     sfpolicy.Run,
	"topology":   sftopology.Run,
	"typescript": sftypescript.Run,
	"template":   sftemplate.Run,
}

func runPlugin(name string) error {
	run := builtinPlugins[name]
	if run == nil {
		return fmt.Errorf("unknown internal plugin %q (expected %s)", name, strings.Join(slices.Sorted(maps.Keys(builtinPlugins)), ", "))
	}
	return run()
}

func Execute() {
	// Keep Cobra usage and diagnostics off the binary response stream.
	if len(os.Args) >= 2 && os.Args[1] == "_plugin" {
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "expected sf _plugin <name>, pass plugin options via CodeGeneratorRequest.parameter")
			os.Exit(1)
		}
		target := os.Args[2]
		os.Args = os.Args[:1] // protogen.Options.Run requires no flags.
		if err := runPlugin(target); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Cobra already reports command errors.
	if err := NewRootCommand().Execute(); err != nil {
		os.Exit(1)
	}
}

func newDoctorCmd() *cobra.Command {
	var strictQuality bool
	var target, dir, database string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check installed ecosystem CLI tools and optional quality tools",
		RunE: func(*cobra.Command, []string) error {
			lang, db, err := requestedTools(dir, target, database)
			if err != nil {
				return err
			}
			return runDoctorWithOptions(strictQuality, lang, db)
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "read the project target from sf.yaml")
	cmd.Flags().StringVar(&target, "target", "", "check go, fullstack or typescript before creating a project")
	cmd.Flags().StringVar(&database, "db", "", "database for tool checks")
	cmd.Flags().BoolVar(&strictQuality, "strict-quality", false, "exit non-zero if optional quality shift-left tools are missing")
	return cmd
}

func newToolsCmd() *cobra.Command {
	var installQuality bool
	var target, dir, database string
	tools := &cobra.Command{Use: "tools", Short: "Manage external open-source CLI tools"}
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install missing Buf and code generation tools for the selected target",
		RunE: func(*cobra.Command, []string) error {
			lang, db, err := requestedTools(dir, target, database)
			if err != nil {
				return err
			}
			if err := runToolsInstall(lang, db); err != nil {
				return err
			}
			if installQuality {
				return runQualityToolsInstall(lang)
			}
			return nil
		},
	}
	installCmd.Flags().StringVarP(&dir, "dir", "d", ".", "read the project target from sf.yaml")
	installCmd.Flags().StringVar(&target, "target", "", "go, fullstack, or typescript")
	installCmd.Flags().StringVar(&database, "db", "", "database for tool installation")
	installCmd.Flags().BoolVar(&installQuality, "quality", false, "also install Go quality shift-left tools (golangci-lint, deadcode, lefthook) and print hints for others")
	tools.AddCommand(installCmd)
	return tools
}

func newNewCmd() *cobra.Command {
	var name, module, db, repo, branch, target, resource, fields string
	var schemaOnly bool
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Create a blank Protobuf project, optionally with a resource or custom layout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if repo != "" && !cmd.Flags().Changed("target") {
				target = ""
			}
			return NewWithOptions(NewOptions{
				TargetDir:  args[0],
				SchemaOnly: schemaOnly,
				Resource:   resource,
				Fields:     fields,
				Target:     target,
				Name:       name,
				GoModule:   module,
				DB:         db,
				Repo:       repo,
				Branch:     branch,
			})
		},
	}
	cmd.Flags().StringVar(&target, "target", targetGo, "application target: go, fullstack (Go + TypeScript), or typescript (Node + browser)")
	cmd.Flags().BoolVar(&schemaOnly, "schema-only", false, "create only model sources, also when using --resource (default for blank projects)")
	cmd.Flags().StringVar(&resource, "resource", "", "explicitly scaffold an initial CRUD resource")
	cmd.Flags().StringVar(&fields, "fields", "", "fields for --resource, e.g. title:string,published:bool,views:int64")
	cmd.Flags().StringVar(&name, "name", "", "project name (defaults to directory name)")
	cmd.Flags().StringVar(&module, "module", "", "Go module path (e.g. example.com/myapp)")
	cmd.Flags().StringVar(&db, "db", "", "database engine: sqlite | postgres | mysql | none (inferred from the model by default)")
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
	var target string
	exportCmd := &cobra.Command{
		Use:   "export [dir]",
		Short: "Export built-in codegen templates (default .sf/templates) or the full project layout (--layout)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := ".sf/templates"
			if layout {
				out = "./custom-layout"
			}
			if len(args) == 1 {
				out = args[0]
			}
			if err := validateTarget(target); err != nil {
				return err
			}
			if !layout && cmd.Flags().Changed("target") {
				return fmt.Errorf("--target requires --layout")
			}
			if layout && backend.Lookup(target).TypeScript() {
				return exportWebLayout(out, target)
			}
			return ExportTemplates(out, layout)
		},
	}
	exportCmd.Flags().StringVar(&target, "target", targetGo, "go, fullstack or typescript layout")
	exportCmd.Flags().BoolVar(&layout, "layout", false, "export the built-in kratos-layout project template instead of codegen templates")
	tcmd.AddCommand(exportCmd)

	tcmd.AddCommand(&cobra.Command{
		Use:   "init <dir>",
		Short: "Scaffold a custom template directory driven by Protobuf descriptors and sf.arch.v2 options",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return InitCustomTemplate(args[0])
		},
	})
	return tcmd
}

func newAddCmd() *cobra.Command {
	add := &cobra.Command{Use: "add", Short: "Add an API resource, internal cell or local pipeline to the application model"}
	var dir, fields string
	var noSoftDelete, withMigration bool
	res := &cobra.Command{
		Use:     "resource <name>",
		Aliases: []string{"domain"},
		Short:   "Generate proto/api/<name>/v1/<name>.proto and error_reason.proto with sf.arch.v2 options",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return addResource(dir, args[0], fields, !noSoftDelete, withMigration)
		},
	}
	res.Flags().StringVarP(&dir, "dir", "d", ".", "project directory")
	res.Flags().StringVar(&fields, "fields", sfcrud.DefaultFields, "comma-separated field definitions (name:type)")
	res.Flags().BoolVar(&noSoftDelete, "no-soft-delete", false, "omit Status enum / soft-delete support")
	res.Flags().BoolVar(&withMigration, "with-migration", false, "draft a SQLite migration, or enable Atlas-managed CRUD on PostgreSQL and MySQL")
	add.AddCommand(res, newAddCellCmd(), newAddPipelineCmd())
	return add
}

func newLintCmd() *cobra.Command {
	var dir, target, db string
	var breaking, strictAuth bool
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Run buf lint, optional buf breaking, Atlas migration replay, and Clean Architecture layer lint",
		RunE:  func(*cobra.Command, []string) error { return lintTarget(dir, target, db, breaking, strictAuth) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "application or Protobuf source directory")
	schemaTargetFlag(cmd, &target, &db)
	cmd.Flags().BoolVar(&breaking, "breaking", false, "run buf breaking against git HEAD")
	cmd.Flags().BoolVar(&strictAuth, "strict-auth", false, "require an explicit access policy for every external application RPC")
	return cmd
}

func schemaTargetFlag(cmd *cobra.Command, target, db *string) {
	cmd.Flags().StringVar(db, "db", "", "CRUD storage for Protobuf sources (sqlite, postgres or mysql)")
	cmd.Flags().StringVar(target, "target", "", "Protobuf source target (go, fullstack or typescript), leaves the source unchanged")
}

func newGenerateCmd() *cobra.Command {
	var dir, out, target, db string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate a Go, TypeScript or full-stack application from Protobuf",
		Long: `Generate a Go, TypeScript or full-stack application from Protobuf.

An optional buf.gen.custom.yaml in the source directory runs the application's
own protoc plugins. By default they receive the application API descriptors.
Set inputs in the Buf plan to compile additional schemas. Local commands run
from the source directory and write to the generated project.`,
		RunE: func(*cobra.Command, []string) error { return generateTarget(dir, out, target, db) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "application or Protobuf source directory")
	schemaTargetFlag(cmd, &target, &db)
	cmd.Flags().StringVarP(&out, "out", "o", "", "application output for Protobuf sources (default ./out/<name>)")
	return cmd
}

func newDevCmd() *cobra.Command {
	var dir, out, target, db string
	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Generate, migrate and run the Go or Node application locally",
		RunE:  func(*cobra.Command, []string) error { return devTarget(dir, out, target, db) },
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "application or Protobuf source directory")
	schemaTargetFlag(cmd, &target, &db)
	cmd.Flags().StringVarP(&out, "out", "o", "", "application output for Protobuf sources (default ./out/<name>)")
	return cmd
}

func newVerifyCmd() *cobra.Command {
	var opts VerifyOptions
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Run lint, generate, optional drift check, quality check, go vet, go test, and go build",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return verifyWithContext(cmd.Context(), opts)
		},
	}
	cmd.Flags().StringVarP(&opts.ProjectDir, "dir", "d", ".", "application or Protobuf source directory")
	schemaTargetFlag(cmd, &opts.Target, &opts.DB)
	cmd.Flags().StringVarP(&opts.OutDir, "out", "o", "", "keep the verified application here when starting from Protobuf sources")
	cmd.Flags().BoolVar(&opts.CheckDrift, "check-drift", false, "fail on modified or untracked generated files")
	cmd.Flags().BoolVar(&opts.NoQuality, "no-quality", false, "skip quality shift-left checks")
	cmd.Flags().BoolVar(&opts.Prove, "prove", false, "verify the model and inspect generated Go/TypeScript contracts with Lean")
	cmd.Flags().StringVar(&opts.ProofOut, "proof-out", "", "save the checked application module to a .lean file (implies --prove)")
	cmd.Flags().StringVar(&opts.EvidenceOut, "evidence-out", "", "save the proof and raw evidence to a new directory (implies --prove)")
	cmd.Flags().BoolVar(&opts.RequireBehavior, "require-behavior", false, "require a behavior contract for each input cell (implies --prove)")
	proofInputFlags(cmd, &opts.Refinement, &opts.CheckEvidence, &opts.Decisions)
	cmd.Flags().BoolVar(&opts.RequireTraces, "require-traces", false, "collect fresh execution traces from application tests via SF_BEHAVIOR_TRACES and verify all declared transitions in Lean (implies --prove)")
	cmd.Flags().BoolVar(&opts.RequireBindings, "require-bindings", false, "require generated bindings for all hosted API cells and local pipelines (implies --prove)")
	cmd.Flags().BoolVar(&opts.RequirePipeline, "require-pipeline", false, "require all local PIPELINE routes to be executable (implies --prove)")
	cmd.Flags().BoolVar(&opts.StrictTools, "strict-tools", false, "fail if optional external quality tools are missing")
	return cmd
}

func newPluginCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "_plugin <" + strings.Join(slices.Sorted(maps.Keys(builtinPlugins)), "|") + ">",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runPlugin(args[0])
		},
	}
}
