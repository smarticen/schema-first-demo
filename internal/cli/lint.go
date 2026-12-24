package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/lint"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Lint runs buf lint (optional breaking check), SQLite migration replay,
// Protobuf topology/dependency validation, docs/site.yaml reference checks, and Clean Architecture import boundary checks.
func Lint(projectDir string, checkBreaking bool) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	origDir := absDir
	cfg, err := LoadConfig(absDir)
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
		checkBreaking = false
	}
	env := buildToolEnv()

	fmt.Printf("[%s] Running buf lint...\n", cfg.Name)
	if fileExists(filepath.Join(absDir, "buf.yaml")) && !fileExists(filepath.Join(absDir, "third_party", "sf", "v1", "options.proto")) {
		if err := SyncSFOptionsProto(absDir, cfg.GoModule); err != nil {
			return err
		}
	}
	if !fileExists(filepath.Join(absDir, "buf.lock")) {
		if err := runCmd(absDir, env, "buf", "dep", "update"); err != nil {
			return err
		}
	}
	if err := runCmd(absDir, env, "buf", "lint"); err != nil {
		return err
	}
	if checkBreaking {
		fmt.Printf("[%s] Running buf breaking...\n", cfg.Name)
		if err := runCmd(absDir, env, "buf", "breaking", "api", "--against", ".git#ref=HEAD,subdir=api"); err != nil {
			return err
		}
	}

	var dbTables map[string]bool
	dir := migrationDir(absDir)
	if dirExists(filepath.Dir(dir)) {
		_, metadata, err := inspectHistory(dir, cfg)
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

	if dirExists(filepath.Join(absDir, "api")) {
		fmt.Printf("[%s] Checking Protobuf topology, dependencies & events...\n", cfg.Name)
		sfTmp := filepath.Join(absDir, ".sf")
		if err := os.MkdirAll(sfTmp, 0o755); err != nil {
			return err
		}
		descPath := filepath.Join(sfTmp, "api.binpb")
		if err := runCmd(absDir, env, "buf", "build", "api", "-o", descPath); err != nil {
			return err
		}
		rawDesc, err := os.ReadFile(descPath)
		if err != nil {
			return err
		}
		var fds descriptorpb.FileDescriptorSet
		if err := proto.Unmarshal(rawDesc, &fds); err != nil {
			return fmt.Errorf("unmarshal api.binpb: %w", err)
		}
		topoViolations, err := lint.CheckTopology(&fds, dbTables)
		if err != nil {
			return err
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
			docViolations, err := lint.CheckProductDocRefs(&fds, refs)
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
	}

	fmt.Printf("[%s] Checking Clean Architecture layer boundaries...\n", cfg.Name)
	violations, err := lint.CheckLayers(absDir, cfg.GoModule)
	if err != nil {
		return err
	}
	if len(violations) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "[%s] layer lint FAILED:\n", cfg.Name)
		for _, v := range violations {
			fmt.Fprintf(&b, "  - %s\n", v.String())
		}
		return fmt.Errorf("%s", b.String())
	}

	fmt.Printf("[%s] sf lint PASSED!\n", cfg.Name)
	return nil
}
