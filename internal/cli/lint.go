package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/lint"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Lint runs buf lint (optional breaking check), Atlas migration replay,
// Protobuf topology/dependency validation, docs/site.yaml reference checks, and Clean Architecture import boundary checks.
func Lint(projectDir string, checkBreaking bool) error {
	return lintProject(projectDir, checkBreaking, false)
}

func lintProject(projectDir string, checkBreaking, strictAuth bool) error {
	return lintTarget(projectDir, "", "", checkBreaking, strictAuth)
}

func lintTarget(projectDir, target, db string, checkBreaking, strictAuth bool) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	origDir := absDir
	cfg, err := loadBuildConfig(absDir, target, db)
	if err != nil {
		return err
	}
	if isSchemaOnlyDir(absDir) {
		tmpDir, err := os.MkdirTemp("", "sf-lint-"+cfg.Name+"-*")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		if err := materializeSchemaDir(absDir, tmpDir, cfg); err != nil {
			return err
		}
		absDir = tmpDir
	}
	env := buildToolEnv()

	fmt.Printf("[%s] Running buf lint...\n", cfg.Name)
	if err := prepareModelWorkspace(absDir, cfg, env); err != nil {
		return err
	}
	if err := runCmd(absDir, env, "buf", "lint"); err != nil {
		return err
	}
	if hasCRUDModels(absDir) {
		if err := runCmd(absDir, env, "buf", "lint", crudModels, "--config", modelConfig); err != nil {
			return err
		}
	}
	if checkBreaking {
		fmt.Printf("[%s] Running buf breaking...\n", cfg.Name)
		if err := checkAPIBreaking(origDir, absDir, cfg, env); err != nil {
			return err
		}
	}

	var fds *descriptorpb.FileDescriptorSet
	if dirExists(apiRoot(absDir)) {
		fds, err = buildAPIDescriptors(absDir, env)
		if err != nil {
			return err
		}
	}
	include := apiInputs(absDir)
	goPlan, err := appGoBufPlan(absDir, cfg, fds)
	if err != nil {
		return err
	}
	var arch *archir.Architecture
	var starters []*codegen.ResourceSpec
	if fds != nil {
		if cfg.Target == targetTypeScript {
			arch, err = archir.BuildForInputs(fds, cfg.language(), include)
			if err != nil {
				return err
			}
			starters, err = codegen.StarterResources(arch, cfg.language())
			if err != nil {
				return err
			}
			if !serverDB(cfg.DB) {
				starters = nil
			}
		} else {
			model, err := codegen.ParseDescriptors(codegen.Options{
				IncludeFile: include, GoMappings: goPlan.mappings, GoOnly: true, GoModule: cfg.GoModule, DB: cfg.DB,
			}, fds)
			if err != nil {
				return err
			}
			if cfg.DB == dbNone {
				if err := model.LoadBindings(absDir); err != nil {
					return err
				}
			}
			if starters, err = model.StarterStorage(); err != nil {
				return err
			}
			arch = model.Arch
		}
	}
	var dbTables map[string]bool
	dir := migrationDir(absDir)
	if len(starters) != 0 || dirExists(filepath.Dir(dir)) {
		_, metadata, err := inspectResourceHistory(absDir, cfg, starters, false)
		if err != nil {
			return fmt.Errorf("migration replay failed: %w", err)
		}
		// SQLite reports tables directly. Atlas groups server tables by schema.
		type table struct{ Name string }
		var catalog struct {
			Tables  []table
			Schemas []struct{ Tables []table }
		}
		if err := json.Unmarshal(metadata, &catalog); err != nil {
			return err
		}
		dbTables = map[string]bool{}
		for _, schema := range catalog.Schemas {
			catalog.Tables = append(catalog.Tables, schema.Tables...)
		}
		for _, tbl := range catalog.Tables {
			dbTables[tbl.Name] = true
		}
		fmt.Printf("  verified %d table(s)\n", len(dbTables))
	}

	if fds != nil {
		fmt.Printf("[%s] Checking Protobuf topology, dependencies & events...\n", cfg.Name)
		topoViolations := lint.CheckArchitecture(arch, dbTables)
		if strictAuth {
			auth, err := lint.CheckExplicitAuthInFiles(fds, cfg.language(), include)
			if err != nil {
				return err
			}
			topoViolations = append(topoViolations, auth...)
		}
		if siteCfg := filepath.Join(origDir, "docs", "site.yaml"); fileExists(siteCfg) {
			site, err := readSite(origDir, cfg.Name, false)
			if err != nil {
				return fmt.Errorf("parse %s: %w", siteCfg, err)
			}
			refs := lint.ProductDocRefs{
				ModuleServices: map[string][]string{},
				WorkflowRPCs:   map[string][]string{},
				WorkflowEvents: map[string][]string{},
			}
			for _, m := range site.Modules {
				refs.ModuleServices[m.ID] = append(refs.ModuleServices[m.ID], m.Services...)
			}
			for _, wf := range site.Workflows {
				for _, st := range wf.Steps {
					if st.RPC != "" {
						refs.WorkflowRPCs[wf.ID] = append(refs.WorkflowRPCs[wf.ID], st.RPC)
					}
					if st.Event != "" {
						refs.WorkflowEvents[wf.ID] = append(refs.WorkflowEvents[wf.ID], st.Event)
					}
				}
			}
			docViolations, err := lint.CheckProductDocRefs(fds, refs)
			if err != nil {
				return err
			}
			topoViolations = append(topoViolations, docViolations...)
		}
		if len(topoViolations) > 0 {
			var b strings.Builder
			fmt.Fprintf(&b, "[%s] topology lint FAILED:\n", cfg.Name)
			for _, v := range topoViolations {
				fmt.Fprintf(&b, "  - %s\n", v.String())
			}
			return fmt.Errorf("%s", b.String())
		}
		if _, err = semantics.Check(fds, cfg.language(), include, arch); err != nil {
			return err
		}
	}

	if cfg.Target == targetTypeScript {
		fmt.Printf("[%s] sf lint PASSED!\n", cfg.Name)
		return nil
	}
	fmt.Printf("[%s] Checking Clean Architecture layer boundaries...\n", cfg.Name)
	if err := checkLayerBoundaries(absDir, cfg.GoModule, env); err != nil {
		return fmt.Errorf("[%s] %w", cfg.Name, err)
	}

	fmt.Printf("[%s] sf lint PASSED!\n", cfg.Name)
	return nil
}
