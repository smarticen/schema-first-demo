package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/meta"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func Lint(projectDir string, checkBreaking bool) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	if cfg.Template == "go-review" {
		if err := runCmd(absDir, buildToolEnv(), "buf", "lint"); err != nil {
			return err
		}
		if checkBreaking {
			return runCmd(absDir, buildToolEnv(), "buf", "breaking", "--against", ".git#ref=HEAD")
		}
		return nil
	}
	if cfg.isReviewWorker() {
		env := buildToolEnv()
		if err := runCmd(absDir, env, "npm", "run", "lint"); err != nil {
			return err
		}
		if checkBreaking {
			return runCmd(absDir, env, "npm", "run", "breaking")
		}
		return nil
	}
	if err := SyncPlatformProtos(absDir, cfg); err != nil {
		return err
	}

	env := buildToolEnv()
	bufDir := filepath.Join(absDir, cfg.Schema.BufDir)
	sfTmp := filepath.Join(absDir, ".sf")
	if err := os.MkdirAll(sfTmp, 0o755); err != nil {
		return err
	}
	descPath := filepath.Join(sfTmp, "schema.binpb")

	fmt.Printf("[%s] Running buf lint...\n", cfg.Name)
	if !fileExists(filepath.Join(bufDir, "buf.lock")) {
		if err := runCmd(bufDir, env, "buf", "dep", "update"); err != nil {
			return err
		}
	}
	if err := runCmd(bufDir, env, "buf", "lint"); err != nil {
		return err
	}
	if checkBreaking {
		fmt.Printf("[%s] Running buf breaking...\n", cfg.Name)
		if err := runCmd(bufDir, env, "buf", "breaking", "--against", filepath.Join(absDir, ".git#subdir="+filepath.ToSlash(cfg.Schema.BufDir))); err != nil {
			return err
		}
	}
	if err := runCmd(bufDir, env, "buf", "build", "-o", descPath); err != nil {
		return err
	}

	sqlPath := filepath.Join(absDir, cfg.Schema.DBFile)
	return checkCrossSchema(cfg, descPath, sqlPath)
}

func checkCrossSchema(cfg *ProjectConfig, descPath, sqlPath string) error {
	raw, err := os.ReadFile(descPath)
	if err != nil {
		return fmt.Errorf("read descriptors: %w", err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		return fmt.Errorf("unmarshal FileDescriptorSet: %w", err)
	}
	if _, err := contracts(&fds); err != nil {
		return err
	}
	files, err := protodesc.NewFiles(&fds)
	if err != nil {
		return fmt.Errorf("build file registry: %w", err)
	}

	var tables map[string]map[string]bool
	if cfg.DB == "sqlite" {
		sc, err := dbsnapshot.IntrospectSQLFile(cfg.Name, sqlPath)
		if err != nil {
			return fmt.Errorf("introspect %s via SQLite: %w", sqlPath, err)
		}
		tables = sc.TableColumnMap()
	}

	knownMessages := map[string]bool{}
	knownServices := map[string]bool{}
	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		collectMessages(fd.Messages(), knownMessages)
		for i := 0; i < fd.Services().Len(); i++ {
			knownServices[string(fd.Services().Get(i).FullName())] = true
		}
		return true
	})

	var violations []string
	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		pkg := string(fd.Package())
		if strings.HasPrefix(pkg, "google.") || strings.HasPrefix(pkg, "buf.") || strings.HasPrefix(pkg, "meta.") || strings.HasPrefix(pkg, "common.") {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			svc := fd.Services().Get(i)
			sm, ok := meta.GetServiceMeta(svc)
			if !ok {
				violations = append(violations, fmt.Sprintf("[SERVICE_META_MISSING] %s must declare option (meta.v1.service)", svc.FullName()))
			} else {
				for _, dep := range sm.DependsOn {
					if strings.HasPrefix(dep, "db:") {
						if tables != nil {
							tbl := strings.TrimPrefix(dep, "db:")
							if _, exists := tables[tbl]; !exists {
								violations = append(violations, fmt.Sprintf("[DB_DEP_NOT_FOUND] %s depends_on %q, table missing in schema.sql", svc.FullName(), dep))
							}
						}
					} else if !knownServices[dep] {
						violations = append(violations, fmt.Sprintf("[SVC_DEP_NOT_FOUND] %s depends_on %q, service not declared", svc.FullName(), dep))
					}
				}
			}
			for j := 0; j < svc.Methods().Len(); j++ {
				mtd := svc.Methods().Get(j)
				mm, ok := meta.GetMethodMeta(mtd)
				if (sm == nil || !sm.Internal) && (!ok || mm.Auth == nil || (!mm.Auth.Public && len(mm.Auth.Permissions) == 0)) {
					violations = append(violations, fmt.Sprintf("[AUTH_POLICY_REQUIRED] %s.%s must declare auth.public=true or auth.permissions", svc.FullName(), mtd.Name()))
				}
				if ok {
					for _, ev := range mm.EmitsEvents {
						if !knownMessages[ev] {
							violations = append(violations, fmt.Sprintf("[EVENT_NOT_FOUND] %s.%s emits unknown event %q", svc.FullName(), mtd.Name(), ev))
						}
					}
				}
			}
		}
		if tables != nil {
			checkMessageFields(fd.Messages(), tables, &violations)
		}
		return true
	})

	if len(violations) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "[%s] sf lint FAILED:\n", cfg.Name)
		for _, v := range violations {
			fmt.Fprintf(&b, "  - %s\n", v)
		}
		return fmt.Errorf("%s", b.String())
	}
	if cfg.DB == "postgres" {
		fmt.Printf("[%s] sf lint PASSED (%d services verified, PostgreSQL column checks skipped)\n", cfg.Name, len(knownServices))
		return nil
	}
	fmt.Printf("[%s] sf lint PASSED (%d tables, %d services verified)\n", cfg.Name, len(tables), len(knownServices))
	return nil
}

func collectMessages(msgs protoreflect.MessageDescriptors, out map[string]bool) {
	for i := 0; i < msgs.Len(); i++ {
		m := msgs.Get(i)
		out[string(m.FullName())] = true
		collectMessages(m.Messages(), out)
	}
}

func checkMessageFields(msgs protoreflect.MessageDescriptors, tables map[string]map[string]bool, violations *[]string) {
	for i := 0; i < msgs.Len(); i++ {
		m := msgs.Get(i)
		for j := 0; j < m.Fields().Len(); j++ {
			fld := m.Fields().Get(j)
			fm, ok := meta.GetFieldMeta(fld)
			if !ok || fm.DBRef == "" {
				continue
			}
			parts := strings.Split(fm.DBRef, ".")
			if len(parts) != 2 {
				*violations = append(*violations, fmt.Sprintf("[DB_REF_FORMAT] %s.%s db_ref %q must be table.column", m.FullName(), fld.Name(), fm.DBRef))
				continue
			}
			cols, exists := tables[parts[0]]
			if !exists || !cols[parts[1]] {
				*violations = append(*violations, fmt.Sprintf("[DB_REF_MISSING] %s.%s db_ref %q not found in schema.sql", m.FullName(), fld.Name(), fm.DBRef))
			}
		}
		checkMessageFields(m.Messages(), tables, violations)
	}
}
