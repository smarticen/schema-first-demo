package sfapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

// Invoke an installed ecosystem plugin with the linked API, not the original
// resource declarations. Never mix stdout from child processes into our response.
func runPlugin(name string, req *pluginpb.CodeGeneratorRequest) (*pluginpb.CodeGeneratorResponse, error) {
	return invokePlugin(exec.Command(name), req)
}

func invokePlugin(cmd *exec.Cmd, req *pluginpb.CodeGeneratorRequest) (*pluginpb.CodeGeneratorResponse, error) {
	name := cmd.Path
	// Protobuf-ES embeds serialized options in fileDesc. Stable map ordering
	// keeps identical inputs byte-for-byte equal across plugin invocations.
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(req)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	resp := new(pluginpb.CodeGeneratorResponse)
	if err := proto.Unmarshal(data, resp); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", name, err)
	}
	if resp.GetError() != "" {
		return nil, fmt.Errorf("%s: %s", name, resp.GetError())
	}
	return resp, nil
}

func validName(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00") && filepath.IsLocal(name)
}

func writeFile(root, name string, body []byte) error {
	if !validName(name) {
		return fmt.Errorf("invalid plugin output path %q", name)
	}
	dest := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("create generated file %s: %w", name, err)
	}
	if _, err := f.Write(body); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeFiles(root, prefix string, resp *pluginpb.CodeGeneratorResponse) error {
	if resp.GetError() != "" {
		return fmt.Errorf("generation failed: %s", resp.GetError())
	}
	for _, f := range resp.GetFile() {
		if !validName(f.GetName()) || f.GetInsertionPoint() != "" {
			return fmt.Errorf("expected a complete generated file, got %q at %q", f.GetName(), f.GetInsertionPoint())
		}
		if err := writeFile(root, path.Join(prefix, f.GetName()), []byte(f.GetContent())); err != nil {
			return err
		}
	}
	return nil
}

// The staging directory belongs to one request. Only complete text sources
// are returned, in filename order. Buf alone publishes the output directory.
func emitProject(gen *protogen.Plugin, root string, cfg Config) error {
	moduleOnly := cfg.moduleOnly
	state := projectStateFile{Version: 1, Target: cfg.Target, Files: map[string]string{}}
	err := walkProject(root, moduleOnly, func(name string, raw []byte) error {
		f := gen.NewGeneratedFile(name, "")
		if _, err := f.Write(raw); err != nil {
			return err
		}
		if moduleOnly {
			// protogen formats Go source before publishing it.
			body, err := f.Content()
			if err != nil {
				return err
			}
			state.Files[name] = digest(body)
		}
		return nil
	})
	if err != nil || !moduleOnly {
		return err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	_, err = gen.NewGeneratedFile(projectState, "").Write(append(raw, '\n'))
	return err
}

// Module builds consume schemas, templates, migration history and sqlc inputs
// privately. Only generated packages, runtime configuration and reports ship.
func moduleFile(name string) bool {
	if !ownedPath(name) || strings.HasSuffix(name, ".proto") {
		return false
	}
	if strings.HasPrefix(name, sqlRoot+"/") {
		return strings.HasPrefix(name, sqlRoot+"/snapshot/") || strings.HasPrefix(name, sqlRoot+"/sqlite/migrations/") || strings.HasPrefix(name, sqlRoot+"/postgres/migrations/")
	}
	if strings.HasPrefix(name, "web/") {
		return strings.HasSuffix(name, ".ts") || strings.HasPrefix(name, "web/pages/") && strings.HasSuffix(name, ".tsx")
	}
	return !strings.HasPrefix(name, "proto/")
}

func walkProject(root string, moduleOnly bool, visit func(string, []byte) error) error {
	tree := os.DirFS(root)
	return fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if moduleOnly && !moduleFile(name) {
			return nil
		}
		if !d.Type().IsRegular() || !validName(name) {
			return fmt.Errorf("invalid project artifact %q", name)
		}
		raw, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		if !utf8.Valid(raw) {
			return fmt.Errorf("non-text artifact %s cannot be emitted via protoc", name)
		}
		return visit(name, raw)
	})
}
