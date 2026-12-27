package semantics

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// ReferencedTypes returns the imported Protobuf declarations needed by the
// application's messages, public RPCs and typed workers. Follow field types,
// not file imports: an imported service or sibling DTO is not an application
// contract merely because it shares a file with a referenced message.
func (s *Source) ReferencedTypes() (map[string]bool, error) {
	reg, err := protodesc.NewFiles(s.Descriptors)
	if err != nil {
		return nil, err
	}
	var pending []protoreflect.MessageDescriptor
	var local func(protoreflect.MessageDescriptors)
	local = func(messages protoreflect.MessageDescriptors) {
		for i := range messages.Len() {
			m := messages.Get(i)
			pending = append(pending, m)
			local(m.Messages())
		}
	}
	for _, f := range s.Descriptors.GetFile() {
		if s.Files[f.GetName()] {
			fd, err := reg.FindFileByPath(f.GetName())
			if err != nil {
				return nil, err
			}
			local(fd.Messages())
		}
	}
	var roots []string
	for _, c := range s.Cells {
		if c.LocalFile && !c.Internal {
			for _, rpc := range c.Descriptor.GetMethod() {
				roots = append(roots, rpc.GetInputType(), rpc.GetOutputType())
			}
		}
	}
	actors, err := s.Actors()
	if err != nil {
		return nil, err
	}
	for _, a := range actors {
		roots = append(roots, a.Input, a.State)
	}
	for _, op := range s.Operators() {
		roots = append(roots, op.Input.GetMessageType())
	}
	for _, r := range s.Routes {
		for _, step := range r.Stages {
			roots = append(roots, step.Input, step.Output)
		}
	}
	for _, name := range roots {
		d, err := reg.FindDescriptorByName(protoreflect.FullName(strings.TrimPrefix(name, ".")))
		if err != nil {
			return nil, fmt.Errorf("resolve wire message %q: %w", name, err)
		}
		m, ok := d.(protoreflect.MessageDescriptor)
		if !ok {
			return nil, fmt.Errorf("%s is not a wire message", name)
		}
		pending = append(pending, m)
	}

	refs := map[string]bool{}
	seen := map[protoreflect.FullName]bool{}
	for i := 0; i < len(pending); i++ {
		m := pending[i]
		if seen[m.FullName()] {
			continue
		}
		seen[m.FullName()] = true
		if !s.Files[m.ParentFile().Path()] {
			refs[string(m.FullName())] = true
		}
		for j := range m.Fields().Len() {
			f := m.Fields().Get(j)
			// A map field points to a synthetic entry. Its value field can
			// in turn reference another message or enum.
			if child := f.Message(); child != nil {
				pending = append(pending, child)
			}
			if e := f.Enum(); e != nil && !s.Files[e.ParentFile().Path()] {
				refs[string(e.FullName())] = true
			}
		}
	}
	return refs, nil
}
