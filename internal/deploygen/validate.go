package deploygen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/ir"

	"go.yaml.in/yaml/v3"
)

// Validate structurally checks generated Schema IR, Dockerfiles, docker-compose.yml,
// and Kustomize Kubernetes manifests without requiring a local Docker daemon or cluster.
func Validate(projectDir string, schemaIR *ir.SchemaIR) error {
	// 1. Validate gen/ir/schema-ir.json
	irPath := filepath.Join(projectDir, "gen", "ir", "schema-ir.json")
	rawIR, err := os.ReadFile(irPath)
	if err != nil {
		return fmt.Errorf("missing %s: %w", irPath, err)
	}
	var parsedIR ir.SchemaIR
	if err := json.Unmarshal(rawIR, &parsedIR); err != nil {
		return fmt.Errorf("invalid %s: %w", irPath, err)
	}

	deployOut := filepath.Join(projectDir, filepath.FromSlash(schemaIR.Deploy.OutDir))

	// 2. Validate Dockerfiles
	dockerfiles := []string{"docker/Dockerfile.backend"}
	if schemaIR.Targets.TSEnabled {
		dockerfiles = append(dockerfiles, "docker/Dockerfile.web")
	}
	if schemaIR.Targets.PortalEnabled {
		dockerfiles = append(dockerfiles, "docker/Dockerfile.docs")
	}
	for _, rel := range dockerfiles {
		p := filepath.Join(deployOut, filepath.FromSlash(rel))
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("missing %s: %w", p, err)
		}
		text := string(data)
		for _, tok := range []string{"FROM ", "WORKDIR ", "EXPOSE "} {
			if !strings.Contains(text, tok) {
				return fmt.Errorf("%s missing required instruction %q", p, tok)
			}
		}
		if !strings.Contains(text, "ENTRYPOINT ") && !strings.Contains(text, "CMD ") {
			return fmt.Errorf("%s missing ENTRYPOINT or CMD instruction", p)
		}
	}

	// 3. Validate docker-compose.yml
	composePath := filepath.Join(deployOut, "docker-compose.yml")
	composeRaw, err := os.ReadFile(composePath)
	if err != nil {
		return fmt.Errorf("missing %s: %w", composePath, err)
	}
	var compose map[string]any
	if err := yaml.Unmarshal(composeRaw, &compose); err != nil {
		return fmt.Errorf("invalid YAML in %s: %w", composePath, err)
	}
	svcs, ok := compose["services"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s missing top-level services map", composePath)
	}
	requiredSvcs := []string{"backend"}
	if schemaIR.Targets.TSEnabled {
		requiredSvcs = append(requiredSvcs, "web")
	}
	if schemaIR.Targets.PortalEnabled {
		requiredSvcs = append(requiredSvcs, "docs")
	}
	for _, s := range requiredSvcs {
		if _, exists := svcs[s]; !exists {
			return fmt.Errorf("%s missing expected service %q", composePath, s)
		}
	}

	// 4. Validate all K8s YAML files and Kustomization resource references
	k8sDir := filepath.Join(deployOut, "k8s")
	if err := validateK8sDir(k8sDir); err != nil {
		return err
	}
	return nil
}

func validateK8sDir(k8sDir string) error {
	return filepath.WalkDir(k8sDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ext := filepath.Ext(p); ext != ".yaml" && ext != ".yml" {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		docCount := 0
		for {
			var doc map[string]any
			err := dec.Decode(&doc)
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("invalid YAML in %s: %w", p, err)
			}
			if len(doc) == 0 {
				continue
			}
			docCount++
			apiVersion, _ := doc["apiVersion"].(string)
			kind, _ := doc["kind"].(string)
			if apiVersion == "" || kind == "" {
				return fmt.Errorf("%s document #%d missing apiVersion or kind", p, docCount)
			}
			if kind == "Kustomization" {
				resList, ok := doc["resources"].([]any)
				if !ok || len(resList) == 0 {
					return fmt.Errorf("%s Kustomization has no resources", p)
				}
				for _, r := range resList {
					resStr, _ := r.(string)
					if resStr == "" {
						continue
					}
					target := filepath.Join(filepath.Dir(p), filepath.FromSlash(resStr))
					if _, err := os.Stat(target); err != nil {
						return fmt.Errorf("%s references missing resource %q (%s)", p, resStr, target)
					}
				}
				continue
			}
			metaMap, _ := doc["metadata"].(map[string]any)
			name, _ := metaMap["name"].(string)
			if name == "" {
				return fmt.Errorf("%s document #%d (%s) missing metadata.name", p, docCount, kind)
			}
		}
		if docCount == 0 {
			return fmt.Errorf("%s contains no YAML documents", p)
		}
		return nil
	})
}
