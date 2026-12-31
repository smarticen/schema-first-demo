package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
)

// Keep resolution local to this plugin request. Templates may reuse imported
// messages (including Any payloads) without linking the application's Go code.
type dataCodec struct {
	types     *dynamicpb.Types
	validator protovalidate.Validator
}

func newDataCodec(files []protoreflect.FileDescriptor) func() (*dataCodec, error) {
	return sync.OnceValues(func() (*dataCodec, error) {
		var registry protoregistry.Files
		for _, file := range files {
			if err := registry.RegisterFile(file); err != nil {
				return nil, err
			}
		}
		types := dynamicpb.NewTypes(&registry)
		validator, err := protovalidate.New(protovalidate.WithExtensionTypeResolver(types))
		if err != nil {
			return nil, err
		}
		return &dataCodec{types: types, validator: validator}, nil
	})
}

// ProtoData validates a whole message or a subtree of .Data and returns the
// standard ProtoJSON representation, suitable for toJSON and documentation.
// Do not feed this into a MessageInitShape: int64, enums, oneofs and well-known
// types have distinct JSON representations. Use the target's ProtoJSON reader.
func (m *ProjectModel) ProtoData(name string, value any) (any, error) {
	if m.dataCodec == nil {
		return nil, fmt.Errorf("ProtoData %q requires protobuf descriptors", name)
	}
	codec, err := m.dataCodec()
	if err != nil {
		return nil, err
	}
	typ, err := codec.types.FindMessageByName(protoreflect.FullName(name))
	if err != nil || typ.Descriptor().IsMapEntry() {
		return nil, fmt.Errorf("unknown protobuf message %q", name)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	msg := typ.New().Interface()
	if err := (protojson.UnmarshalOptions{Resolver: codec.types}).Unmarshal(raw, msg); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if err := codec.validator.Validate(msg); err != nil {
		return nil, fmt.Errorf("validate %s: %w", name, err)
	}
	raw, err = (protojson.MarshalOptions{Resolver: codec.types}).Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", name, err)
	}
	var result any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil {
		return nil, err
	}
	return result, nil
}
