package archir

import (
	"fmt"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Start with services and manifests in the application inputs. An imported
// manifest must not redefine deployment units or channels of this application.
func (arch *Architecture) collectInputs(files []protoreflect.FileDescriptor, include func(string) bool) ([]*v2.ArchitectureManifest, error) {
	var manifests []*v2.ArchitectureManifest
	var pending []string
	var owned []protoreflect.FileDescriptor
	services := make(map[string]protoreflect.ServiceDescriptor)
	inputs := make(map[string]bool)
	for _, f := range files {
		// Service ownership is determined by FileToGenerate. An application's
		// package can legitimately share a prefix with an imported schema.
		input := include == nil || include(f.Path())
		inputs[f.Path()] = input
		for i := range f.Services().Len() {
			svc := f.Services().Get(i)
			name := string(svc.FullName())
			if services[name] != nil {
				return nil, fmt.Errorf("duplicate cell %q", name)
			}
			services[name] = svc
			if input {
				pending = append(pending, name)
			}
		}
		if !input {
			continue
		}
		owned = append(owned, f)
		opts, _ := sfopts.GetFileArchOptions(f)
		manifest := opts.GetManifest()
		if manifest == nil {
			continue
		}
		manifests = append(manifests, manifest)
		for _, unit := range manifest.GetTopology().GetUnits() {
			pending = append(pending, unit.Cells...)
		}
		for _, ch := range manifest.GetTopology().GetChannels() {
			pending = append(pending, ch.GetSrc().GetCell(), ch.GetDst().GetCell())
		}
	}

	roles, err := CollectRoles(owned)
	if err != nil {
		return nil, err
	}
	arch.RoleSet = roles

	// Follow service-level references, leaving unresolved names for the
	// existing unit, channel and dependency diagnostics.
	for i := 0; i < len(pending); i++ {
		name := pending[i]
		svc := services[name]
		if svc == nil || arch.CellByFullName[name] != nil {
			continue
		}
		if name == "external" {
			return nil, fmt.Errorf("cell %q conflicts with the external boundary", name)
		}
		for j := range svc.Methods().Len() {
			if err := sfopts.ValidateMethodPolicy(svc.Methods().Get(j)); err != nil {
				return nil, err
			}
		}
		c, err := buildCell(svc)
		if err != nil {
			return nil, err
		}
		if path := svc.ParentFile().Path(); !inputs[path] {
			c.importedFrom = path
		} else if err := c.collectQueries(); err != nil {
			return nil, err
		}
		c.inferEffectDependencies()
		slices.Sort(c.DependsOn)
		arch.Cells = append(arch.Cells, c)
		arch.CellByFullName[name] = c
		pending = append(pending, c.DependsOn...)
		pending = append(pending, c.Supervision.SupervisorCell)
		if c.IsInput() && c.PipelineDispatch != nil {
			pending = append(pending, c.PipelineDispatch.Pipeline)
		}
	}
	return manifests, nil
}

// A service linked only for its descriptor has no local provider. Check after
// channel synthesis so a declared remote transport can satisfy depends_on.
func (arch *Architecture) checkImportedBindings() error {
	for _, c := range arch.Cells {
		parent := arch.CellByFullName[c.Supervision.SupervisorCell]
		if c.importedFrom == "" && parent != nil && parent.importedFrom != "" {
			return fmt.Errorf("%s: supervisor %s is import-only, include %s in application inputs", c.FullName, parent.FullName, parent.importedFrom)
		}
	}
	for _, ch := range arch.Channels {
		src, dst := arch.CellByFullName[ch.Src.Cell], arch.CellByFullName[ch.Dst.Cell]
		if !ch.InProcess() || src == nil || dst == nil {
			continue
		}
		local, dep := src, dst
		if local.importedFrom != "" {
			local, dep = dep, local
		}
		if local.importedFrom == "" && dep.importedFrom != "" {
			return fmt.Errorf("%s: channel %q cannot bind import-only service %s in process, include %s in application inputs or declare a remote transport", local.FullName, ch.ID, dep.FullName, dep.importedFrom)
		}
	}
	return nil
}
