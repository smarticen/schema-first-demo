package modelproof

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/types/descriptorpb"
)

func optional[T any](v *T, render func(T) string) string {
	if v == nil {
		return "none"
	}
	return "some " + render(*v)
}

func fieldTerm(f *descriptorpb.FieldDescriptorProto) string {
	var packed *bool
	if opts := f.GetOptions(); opts != nil {
		packed = opts.Packed
	}
	return fmt.Sprintf("⟨%d,%s,%s,%d,%d,%s,%s,%t,%s,%s⟩",
		f.GetNumber(), literal(f.GetName()), literal(f.GetJsonName()), f.GetType(), f.GetLabel(), literal(f.GetTypeName()),
		optional(f.OneofIndex, func(i int32) string { return fmt.Sprint(i) }), f.GetProto3Optional(),
		optional(packed, func(b bool) string { return fmt.Sprint(b) }), optional(f.DefaultValue, literal))
}

type wireSymbol struct {
	name, term string
}

func symbolTerms(symbols []wireSymbol) string {
	slices.SortFunc(symbols, func(a, b wireSymbol) int { return cmp.Compare(a.name, b.name) })
	return list(symbols, func(x wireSymbol) string { return x.term })
}

// Keep the actual scalar kind (including signed and fixed variants), not
// only the wire class. Enum declaration order also determines its default.
func (p *Proof) wireRows(observed []*descriptorpb.FileDescriptorProto) (string, error) {
	s := p.Contract
	byName := map[string]*descriptorpb.FileDescriptorProto{}
	for _, fd := range observed {
		if byName[fd.GetName()] != nil {
			return "", fmt.Errorf("duplicate API descriptor %s", fd.GetName())
		}
		byName[fd.GetName()] = fd
	}
	for path := range s.Files {
		if byName[path] == nil {
			return "", fmt.Errorf("missing reflected API descriptor %s", path)
		}
	}
	// Follow imported message and enum references by full name, retaining
	// their actual declaring file. Never fill an observation with source rows.
	seen := map[string]bool{}
	var files, messages, enums []wireSymbol
	for _, path := range slices.Sorted(maps.Keys(byName)) {
		f := byName[path]
		owned := s.Files[path]
		before := len(messages) + len(enums)
		visitEnums := func(prefix string, decls []*descriptorpb.EnumDescriptorProto) {
			for _, e := range decls {
				name := strings.TrimPrefix(prefix+"."+e.GetName(), ".")
				if !owned && !p.wireTypes[name] {
					continue
				}
				seen[name] = true
				values := list(e.Value, func(v *descriptorpb.EnumValueDescriptorProto) string {
					return fmt.Sprintf("(%s,%d)", literal(v.GetName()), v.GetNumber())
				})
				enums = append(enums, wireSymbol{name, fmt.Sprintf("⟨%s,%s,%s⟩", literal(name), literal(path), values)})
			}
		}
		var visitMessages func(string, []*descriptorpb.DescriptorProto)
		visitMessages = func(prefix string, decls []*descriptorpb.DescriptorProto) {
			for _, m := range decls {
				name := strings.TrimPrefix(prefix+"."+m.GetName(), ".")
				if !owned && !p.wireTypes[name] {
					// A nested command can be used without its parent.
					visitEnums(name, m.EnumType)
					visitMessages(name, m.NestedType)
					continue
				}
				seen[name] = true
				groups := list(m.OneofDecl, func(g *descriptorpb.OneofDescriptorProto) string { return literal(g.GetName()) })
				term := fmt.Sprintf("⟨%s,%s,%t,%s,%s⟩", literal(name), literal(path), m.GetOptions().GetMapEntry(), groups, list(m.Field, fieldTerm))
				messages = append(messages, wireSymbol{name, term})
				visitEnums(name, m.EnumType)
				visitMessages(name, m.NestedType)
			}
		}
		visitEnums(f.GetPackage(), f.EnumType)
		visitMessages(f.GetPackage(), f.MessageType)
		if owned || len(messages)+len(enums) > before {
			files = append(files, wireSymbol{path, fmt.Sprintf("(%s,%s,%d)", literal(path), literal(f.GetSyntax()), f.GetEdition())})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.wireTypes)) {
		if !seen[name] {
			return "", fmt.Errorf("missing reflected imported wire type %s", name)
		}
	}
	return fmt.Sprintf("⟨%s,%s,%s⟩", symbolTerms(files), symbolTerms(messages), symbolTerms(enums)), nil
}
