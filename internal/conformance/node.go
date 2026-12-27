package conformance

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/semantics"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Check the implementations behind the probed Node factories. A correct
// openCells route would otherwise hide a changed queue or validator.
func NodeRuntime(web string, s *semantics.Source, hasWorkers bool) error {
	reg, err := protodesc.NewFiles(s.Descriptors)
	if err != nil {
		return err
	}
	model := struct {
		FieldBehavior                      bool
		BehaviorModule, BehaviorEnumModule string
		MaskedUpdates                      map[string]string
	}{MaskedUpdates: map[string]string{}}
	desc, _ := reg.FindDescriptorByName(annotations.E_FieldBehavior.TypeDescriptor().FullName())
	if behavior, ok := desc.(protoreflect.ExtensionDescriptor); ok && behavior.IsExtension() {
		model.FieldBehavior = true
		model.BehaviorModule = "../../src/gen/" + strings.TrimSuffix(behavior.ParentFile().Path(), ".proto") + "_pb.js"
		model.BehaviorEnumModule = "../../src/gen/" + strings.TrimSuffix(behavior.Enum().ParentFile().Path(), ".proto") + "_pb.js"
	}
	for _, cell := range s.Cells {
		if !cell.LocalFile || cell.Internal {
			continue
		}
		for _, m := range cell.Descriptor.Method {
			name := strings.TrimPrefix(m.GetInputType(), ".")
			desc, err := reg.FindDescriptorByName(protoreflect.FullName(name))
			if err != nil {
				return err
			}
			if field := codegen.MaskedResource(desc.(protoreflect.MessageDescriptor)); field != "" {
				model.MaskedUpdates[name] = field
			}
		}
	}
	required := []string{"validation"}
	if len(s.Routes) > 0 {
		required = append(required, "pipeline")
	}
	if hasWorkers || len(s.Routes) > 0 {
		required = append(required, "cell_runtime")
	}
	for _, component := range required {
		path := filepath.Join(web, "server", "gen", component+".ts")
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		want, err := codegen.RenderTemplate("", "node_"+component+".ts.tmpl", model)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, want) {
			return fmt.Errorf("%s differs from the checked built-in Node runtime", path)
		}
	}
	return nil
}
