package tsprobe

import (
	"bytes"
	"fmt"
	"maps"
	"slices"

	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// Exercise the installed ES codec independently of the reflected descriptors.
// Compare messages rather than bytes: map order and field order are not wire
// semantics. Each concrete nested type gets its own sample, including those
// reached only through an imported field.
type wireSamples struct {
	input map[string][]byte
	want  map[string]*dynamicpb.Message
}

func samples(src *semantics.Source, refs map[string]bool) (*wireSamples, error) {
	files, err := protodesc.NewFiles(src.Descriptors)
	if err != nil {
		return nil, err
	}
	s := &wireSamples{map[string][]byte{}, map[string]*dynamicpb.Message{}}
	var add func(protoreflect.MessageDescriptors) error
	add = func(messages protoreflect.MessageDescriptors) error {
		for i := range messages.Len() {
			desc := messages.Get(i)
			if err := add(desc.Messages()); err != nil {
				return err
			}
			name := string(desc.FullName())
			if desc.IsMapEntry() || !src.Files[desc.ParentFile().Path()] && !refs[name] {
				continue
			}
			m := dynamicpb.NewMessage(desc)
			populate(m, map[protoreflect.FullName]bool{})
			tag := protowire.Number(protowire.MaxValidNumber)
			for desc.Fields().ByNumber(tag) != nil {
				tag--
			}
			m.SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, tag, protowire.VarintType), 321))
			data, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
			if err != nil {
				return fmt.Errorf("encode wire sample %s: %w", name, err)
			}
			s.input[name] = append(scalarShadows(m, data), data...)
			merged := proto.CloneOf(m)
			proto.Merge(merged, m)
			s.want[name] = merged
		}
		return nil
	}
	for _, f := range src.Descriptors.File {
		fd, err := files.FindFileByPath(f.GetName())
		if err != nil {
			return nil, err
		}
		if err := add(fd.Messages()); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Give every present singular scalar an earlier value on the wire. The
// encoder must emit just the final value. Emit explicit zeros even for
// implicit-presence proto3 fields. Closed enums must use a declared value.
func scalarShadows(m protoreflect.Message, data []byte) []byte {
	var out []byte
	for len(data) > 0 {
		tag, typ, size := protowire.ConsumeField(data) // fresh output of proto.Marshal
		field := m.Descriptor().Fields().ByNumber(tag)
		if field != nil && !field.IsList() && field.Message() == nil {
			out = protowire.AppendTag(out, tag, typ)
			switch typ {
			case protowire.VarintType:
				var n uint64
				if field.Kind() == protoreflect.EnumKind {
					n = uint64(m.Get(field).Enum())
				}
				out = protowire.AppendVarint(out, n)
			case protowire.Fixed32Type:
				out = protowire.AppendFixed32(out, 0)
			case protowire.Fixed64Type:
				out = protowire.AppendFixed64(out, 0)
			case protowire.BytesType:
				out = protowire.AppendBytes(out, nil)
			}
		}
		data = data[size:]
	}
	return out
}

func populate(m protoreflect.Message, active map[protoreflect.FullName]bool) {
	desc := m.Descriptor()
	if active[desc.FullName()] {
		return
	}
	active[desc.FullName()] = true
	defer delete(active, desc.FullName())
	for i := range desc.Fields().Len() {
		f := desc.Fields().Get(i)
		// Only required children need further initialization. This keeps
		// recursive DTOs finite and avoids expanding the whole type graph.
		if len(active) > 1 && f.Cardinality() != protoreflect.Required {
			continue
		}
		if one := f.ContainingOneof(); one != nil && m.WhichOneof(one) != nil {
			continue
		}
		switch {
		case f.IsMap():
			values := m.Mutable(f).Map()
			values.Set(sampleValue(f.MapKey(), active).MapKey(), sampleValue(f.MapValue(), active))
			other := values.NewValue()
			if f.MapValue().Message() != nil {
				other = sampleValue(f.MapValue(), active)
			}
			values.Set(f.MapKey().Default().MapKey(), other)
		case f.IsList():
			values := m.Mutable(f).List()
			values.Append(sampleValue(f, active))
			if f.Message() == nil {
				values.Append(values.NewElement())
			}
		case f.HasOptionalKeyword() && f.Message() == nil:
			m.Set(f, f.Default()) // explicit zero is distinct from absence
		default:
			m.Set(f, sampleValue(f, active))
		}
	}
}

func sampleValue(f protoreflect.FieldDescriptor, active map[protoreflect.FullName]bool) protoreflect.Value {
	switch f.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		m := dynamicpb.NewMessage(f.Message())
		populate(m, active)
		return protoreflect.ValueOfMessage(m)
	case protoreflect.EnumKind:
		values := f.Enum().Values()
		first := values.Get(0).Number()
		// A trailing alias for the default must not make an implicit enum
		// disappear. A proto3 enum with only zero still accepts other values.
		for i := values.Len() - 1; i > 0; i-- {
			if n := values.Get(i).Number(); n != first {
				return protoreflect.ValueOfEnum(n)
			}
		}
		if first == 0 && f.ContainingOneof() == nil && !f.Enum().IsClosed() {
			return protoreflect.ValueOfEnum(1)
		}
		return protoreflect.ValueOfEnum(first)
	case protoreflect.BoolKind:
		return protoreflect.ValueOfBool(true)
	case protoreflect.StringKind:
		return protoreflect.ValueOfString("sf")
	case protoreflect.BytesKind:
		return protoreflect.ValueOfBytes([]byte{0, 255})
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(-123)
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(1<<32 - 1)
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return protoreflect.ValueOfInt64(-1<<53 - 1)
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(1<<64 - 1)
	case protoreflect.FloatKind:
		return protoreflect.ValueOfFloat32(-1.25)
	default:
		return protoreflect.ValueOfFloat64(1.25)
	}
}

func (s *wireSamples) check(output map[string][]byte) error {
	if len(output) != len(s.want) {
		return fmt.Errorf("wire message count: got %d, want %d", len(output), len(s.want))
	}
	for _, name := range slices.Sorted(maps.Keys(s.want)) {
		want := s.want[name]
		data := output[name]
		if bytes.Equal(data, s.input[name]) {
			return fmt.Errorf("unchanged wire challenge for %s", name)
		}
		got := dynamicpb.NewMessage(want.Descriptor())
		if err := proto.Unmarshal(data, got); err != nil {
			return fmt.Errorf("decode %s: %w", name, err)
		}
		if !proto.Equal(want, got) {
			return fmt.Errorf("binary merge changed %s (fields, presence or unknown tags)", name)
		}
		// Unmarshal alone hides duplicated singular fields (last one wins).
		seen := make(map[protowire.Number]bool)
		for len(data) > 0 {
			tag, _, n := protowire.ConsumeField(data)
			if n < 0 {
				return fmt.Errorf("decode %s: %w", name, protowire.ParseError(n))
			}
			if field := want.Descriptor().Fields().ByNumber(tag); field != nil && field.Cardinality() != protoreflect.Repeated {
				if seen[tag] {
					return fmt.Errorf("duplicate singular field %s.%s", name, field.Name())
				}
				seen[tag] = true
			}
			data = data[n:]
		}
	}
	return nil
}
