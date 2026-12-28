package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfcrud"
)

func validModelName(name string) bool { return codegen.ValidModelName(name) }

func validDomain(name string) bool { return sfcrud.ValidDomain(name) }

func modelTemplateDir(root string, cfg *ProjectConfig) string {
	if dir := filepath.Join(root, "schema", "templates"); dirExists(dir) && isSchemaOnlyDir(root) {
		return dir
	}
	return filepath.Join(root, cfg.Codegen.TemplateDir)
}

type resourceSpec = codegen.ResourceSpec
type resourceField = codegen.ResourceField

// AddResource creates proto/api/<name>/v1/<name>.proto and proto/api/<name>/v1/error_reason.proto
// with sf.arch.v2 declarative extensions following kratos-layout v3 AIP CRUD conventions.
func AddResource(projectDir, rawName, fieldsCSV string, softDelete bool) error {
	return addResource(projectDir, rawName, fieldsCSV, softDelete, false)
}

func addResource(projectDir, rawName, fieldsCSV string, softDelete, withMigration bool) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}

	if withMigration && cfg.inferredNoDB {
		// An explicit first migration makes an otherwise empty model SQLite-backed.
		cfg.DB = "sqlite"
	}
	serverStarter := withMigration && serverDB(cfg.DB)
	if serverStarter {
		if !softDelete {
			return fmt.Errorf("managed CRUD requires soft delete")
		}
		if dirExists(migrationDir(absDir)) && !fileExists(filepath.Join(filepath.Dir(migrationDir(absDir)), "crud-model.json")) {
			return fmt.Errorf("existing application-owned SQL requires a manual migration")
		}
	} else if withMigration && (cfg.Target == targetTypeScript || cfg.DB != "sqlite") {
		return fmt.Errorf("--with-migration requires target go or fullstack and db: sqlite (got target %s, db: %s)", cfg.Target, cfg.DB)
	}
	spec, err := makeResourceSpec(cfg, rawName, fieldsCSV, softDelete)
	if err != nil {
		return err
	}
	spec.Starter = serverStarter
	files, err := resourceContracts(absDir, cfg, spec)
	if err != nil {
		return err
	}
	name, typ := spec.Name, spec.Type
	var draft resourceFile
	if withMigration && !serverStarter {
		draft, err = resourceMigration(absDir, cfg, spec.Table, spec.Fields, softDelete)
		if err != nil {
			return err
		}
		files = append(files, draft)
	}
	if err := createResourceFiles(absDir, files); err != nil {
		return err
	}
	if serverStarter {
		fmt.Println("Run sf generate to plan the new resource with Atlas. Review the migration before applying it.")
	} else if cfg.Target == targetTypeScript {
		fmt.Println("Run sf generate, then implement the new methods in " + filepath.ToSlash(filepath.Join(cfg.Web.Dir, "server/handlers", name+".v1."+typ+"Service.ts")))
	} else if withMigration {
		fmt.Printf("Review %s, then run sf migrate hash, sf migrate validate and sf verify. No SQL was executed.\n", draft.path)
		fmt.Printf("Configure ServerOptions.Auth for %s:read and %s:write before using the API.\n", name, name)
	} else {
		fmt.Printf("Add the %s table with sf migrate new, review the SQL, run sf migrate hash, then sf generate.\n", spec.Table)
	}
	return nil
}

func makeResourceSpec(cfg *ProjectConfig, rawName, fieldsCSV string, softDelete bool) (resourceSpec, error) {
	name := strings.ToLower(strings.TrimSpace(rawName))
	spec, err := sfcrud.NewResource(name)
	if err != nil {
		return resourceSpec{}, err
	}
	spec.Fields, err = parseResourceFields(fieldsCSV)
	if err != nil {
		return resourceSpec{}, err
	}

	spec.Target, spec.SoftDelete = cfg.Target, softDelete
	if cfg.Target != targetTypeScript {
		spec.GoPackage = cfg.GoModule + "/api/" + name + "/v1;v1"
	}

	return *spec, nil
}

func resourceContracts(absDir string, cfg *ProjectConfig, spec resourceSpec) ([]resourceFile, error) {
	root := apiRoot(absDir)
	contracts, err := sfcrud.RenderContracts(&spec, modelTemplateDir(absDir, cfg), func(name string) bool {
		return fileExists(filepath.Join(root, filepath.FromSlash(name)))
	})
	if err != nil {
		return nil, err
	}
	files := make([]resourceFile, 0, len(contracts))
	for _, file := range contracts {
		files = append(files, resourceFile{filepath.Join(root, filepath.FromSlash(file.Path)), file.Body})
	}
	return files, nil
}

func parseResourceFields(csv string) ([]resourceField, error) {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var fields []resourceField
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, typ, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("invalid field spec %q (expected name:type)", part)
		}
		name = strings.ToLower(strings.TrimSpace(name))
		typ = strings.ToLower(strings.TrimSpace(typ))
		if !validModelName(name) {
			return nil, fmt.Errorf("invalid field name %q", name)
		}
		if seen[name] || sfcrud.IsSystemField(name) {
			return nil, fmt.Errorf("duplicate or reserved field name %q", name)
		}
		seen[name] = true
		field, ok := codegen.NewResourceField(name, typ)
		if !ok {
			return nil, fmt.Errorf("unsupported field type %q for %q (supported: string, bool, int32, int64, uint32, uint64, float, double, timestamp)", typ, name)
		}
		fields = append(fields, field)
	}
	return fields, nil
}
