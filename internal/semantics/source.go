// Package semantics reads a second view of the Protobuf contract for
// translation validation. It deliberately works on the original option
// messages, without the generator's reflection adapters, defaults or IR.
package semantics

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Source is limited to the application roots and their referenced services.
// Imported DTOs remain visible. Synthetic links have no user-supplied ID.
type Source struct {
	RoleFile    string
	Grants      []Grant
	Descriptors *descriptorpb.FileDescriptorSet
	Target      v2.TargetLanguage
	Files       map[string]bool
	Cells       []*Service
	ByName      map[string]*Service
	Links       []*v2.ChannelSpec
	Explicit    int
	Routes      []Route
	Uncovered   []string
}

type Service struct {
	Name, File, Unit         string
	Zone, Runtime, Storage   string
	StateMode                v2.StateAccessMode
	LocalFile, Internal      bool
	Language                 v2.TargetLanguage
	Descriptor               *descriptorpb.ServiceDescriptorProto
	Cell                     *v2.CellOptions
	Depends, Emits, Consumes []string
	legacyStore              bool
	PipelineInput            *v2.BackpressureSpec
}

func unique(groups ...[]string) []string {
	values := slices.Concat(groups...)
	slices.Sort(values)
	return slices.Compact(values)
}

// Read is called only on a linked, schema-checked descriptor set. Checking
// coverage again here catches losses in the descriptor -> IR translation.
func Read(fds *descriptorpb.FileDescriptorSet, lang v2.TargetLanguage, include func(string) bool) (*Source, error) {
	if lang == v2.TargetLanguage_TARGET_LANGUAGE_UNSPECIFIED {
		lang = v2.TargetLanguage_TARGET_LANGUAGE_GO
	}
	s := &Source{Descriptors: fds, Target: lang, Files: map[string]bool{}, ByName: map[string]*Service{}}
	declarations := map[string]*Service{}
	units := map[string]*v2.DeploymentUnitSpec{}
	member := map[string]string{}
	var roots []string
	var manifests []*v2.ArchitectureManifest
	files := slices.Clone(fds.GetFile())
	slices.SortFunc(files, func(a, b *descriptorpb.FileDescriptorProto) int { return cmp.Compare(a.GetName(), b.GetName()) })
	for _, f := range files {
		input := include == nil || include(f.GetName())
		if input {
			s.Files[f.GetName()] = true
			opt, _ := proto.GetExtension(f.GetOptions(), v2.E_FileArch).(*v2.FileArchOptions)
			if len(opt.GetRoles()) > 0 {
				if s.RoleFile != "" {
					return nil, fmt.Errorf("multiple role declarations: %s and %s", s.RoleFile, f.GetName())
				}
				grants, err := readGrants(opt.GetRoles())
				if err != nil {
					return nil, err
				}
				s.RoleFile, s.Grants = f.GetName(), grants
			}
			if m := opt.GetManifest(); m != nil {
				manifests = append(manifests, m)
			}
		}
		for _, desc := range f.GetService() {
			name := strings.TrimPrefix(f.GetPackage()+"."+desc.GetName(), ".")
			if declarations[name] != nil {
				return nil, fmt.Errorf("duplicate descriptor %s", name)
			}
			c := readService(name, desc)
			c.File, c.LocalFile = f.GetName(), input
			declarations[name] = c
			if input {
				roots = append(roots, name)
			}
		}
	}
	slices.SortStableFunc(manifests, func(a, b *v2.ArchitectureManifest) int { return cmp.Compare(a.GetArchId(), b.GetArchId()) })
	for _, m := range manifests {
		for _, u := range m.GetTopology().GetUnits() {
			units[u.GetId()] = u
			for _, name := range u.GetCells() {
				member[name] = u.GetId()
				roots = append(roots, name)
			}
		}
		for _, ch := range m.GetTopology().GetChannels() {
			s.Links = append(s.Links, ch)
			for _, end := range []*v2.EndpointRef{ch.GetSrc(), ch.GetDst()} {
				if end.GetCell() != "external" {
					roots = append(roots, end.GetCell())
				}
			}
		}
	}
	s.Explicit = len(s.Links)
	for len(roots) > 0 {
		i := len(roots) - 1
		name := roots[i]
		roots = roots[:i]
		if s.ByName[name] != nil {
			continue
		}
		c := declarations[name]
		if c == nil {
			return nil, fmt.Errorf("descriptor references unknown service %q", name)
		}
		c.Unit = cmp.Or(c.Unit, member[name], "monolith")
		c.Language = cmp.Or(c.Language, units[c.Unit].GetLanguage(), lang)
		c.Zone = cmp.Or(c.Cell.GetDeployment().GetLocalityZone(), units[c.Unit].GetLocalityZone())
		c.Runtime = units[c.Unit].GetRuntimeProfile()
		s.ByName[name] = c
		if parent := c.Cell.GetSupervision().GetSupervisorCell(); parent != "" {
			roots = append(roots, parent)
		}
		for _, dep := range c.Depends {
			if !isStore(dep) {
				roots = append(roots, dep)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.ByName)) {
		s.Cells = append(s.Cells, s.ByName[name])
	}
	s.deriveLinks()
	s.routes()
	return s, nil
}

func readService(name string, desc *descriptorpb.ServiceDescriptorProto) *Service {
	old, _ := proto.GetExtension(desc.GetOptions(), v1.E_Service).(*v1.ServiceOptions)
	cell, _ := proto.GetExtension(desc.GetOptions(), v2.E_Cell).(*v2.CellOptions)
	c := &Service{Name: name, Descriptor: desc, Cell: cell,
		Internal: old.GetInternal() || cell.GetInternal(), Unit: cmp.Or(cell.GetDeployment().GetUnit(), old.GetDeploymentUnit()),
		Language: cell.GetDeployment().GetLanguage(), Consumes: unique(old.GetConsumesEvents(), cell.GetConsumesEvents())}
	var derived []string
	if old.GetResource().GetTable() != "" {
		c.Storage = "db:" + old.GetResource().GetTable()
	} else {
		for _, ref := range old.GetDependsOn() {
			if strings.HasPrefix(ref, "db:") {
				c.Storage = ref
				break
			}
		}
	}
	mode := v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS
	if c.Storage != "" {
		c.legacyStore = true
		mode = v2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE
	}
	c.StateMode = cmp.Or(cell.GetState().GetAccessMode(), mode)
	c.Storage = cmp.Or(cell.GetState().GetDurability().GetStorageRef(), c.Storage)
	if strings.HasPrefix(c.Storage, "db:") {
		derived = []string{c.Storage}
	}
	c.Depends = unique(old.GetDependsOn(), cell.GetDependsOn(), derived)
	for _, rpc := range desc.GetMethod() {
		legacy, _ := proto.GetExtension(rpc.GetOptions(), v1.E_Method).(*v1.MethodOptions)
		port, _ := proto.GetExtension(rpc.GetOptions(), v2.E_Port).(*v2.PortOptions)
		c.Emits = append(c.Emits, legacy.GetEmitsEvents()...)
		c.Emits = append(c.Emits, port.GetEmitsEvents()...)
	}
	c.Emits = unique(c.Emits)
	return c
}

func isStore(name string) bool {
	prefix, _, ok := strings.Cut(name, ":")
	return ok && slices.Contains([]string{"db", "cache", "mq", "ext", "log", "kv"}, prefix)
}

// ServiceDependencies excludes storage references from service edges.
func (c *Service) ServiceDependencies() []string {
	return slices.DeleteFunc(slices.Clone(c.Depends), isStore)
}

func (s *Source) deriveLinks() {
	const syncRPC = v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
	const event = v2.InteractionKind_INTERACTION_KIND_PUBSUB
	type key struct{ from, to, message string }
	explicit := map[key]bool{}
	for _, ch := range s.Links {
		k := key{ch.GetSrc().GetCell(), ch.GetDst().GetCell(), ""}
		if ch.GetInteraction() != syncRPC {
			if ch.GetMessageType() == "" {
				continue
			}
			k.message = ch.GetMessageType()
		}
		explicit[k] = true
	}
	add := func(k key, kind v2.InteractionKind) {
		if explicit[k] {
			return
		}
		s.Links = append(s.Links, &v2.ChannelSpec{
			Src: &v2.EndpointRef{Cell: k.from}, Dst: &v2.EndpointRef{Cell: k.to},
			Interaction: kind, MessageType: k.message,
			Delivery: v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE,
			Locality: v2.LocalityMode_LOCALITY_MODE_MOVE_DATA_TO_COMPUTE,
		})
	}
	emitters := map[string][]string{}
	for _, c := range s.Cells {
		for _, dep := range c.ServiceDependencies() {
			add(key{c.Name, dep, ""}, syncRPC)
		}
		for _, msg := range c.Emits {
			emitters[msg] = append(emitters[msg], c.Name)
		}
	}
	for _, c := range s.Cells {
		for _, msg := range c.Consumes {
			for _, emitter := range emitters[msg] {
				add(key{emitter, c.Name, msg}, event)
			}
		}
	}
}

func Boundary(ch *v2.ChannelSpec) bool {
	return ch.GetSrc().GetCell() == "external" || ch.GetDst().GetCell() == "external"
}
