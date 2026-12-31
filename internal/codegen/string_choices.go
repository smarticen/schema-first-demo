package codegen

import (
	"fmt"
	"slices"
	"strings"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// StringChoices binds ordered {id, label, ...} records to a Protobuf field.
// Only an explicit string.in list is exhaustive. An open string often has
// older values in storage and must remain open at runtime.
func (m *ProjectModel) StringChoices(field string, rows []any) ([]any, error) {
	name := protoreflect.FullName(field)
	if !name.IsValid() || m.dataCodec == nil {
		return nil, fmt.Errorf("StringChoices requires a protobuf field, got %q", field)
	}
	codec, err := m.dataCodec()
	if err != nil {
		return nil, err
	}
	typ, err := codec.types.FindMessageByName(name.Parent())
	if err != nil || typ.Descriptor().IsMapEntry() {
		return nil, fmt.Errorf("unknown protobuf message %q", name.Parent())
	}
	fd := typ.Descriptor().Fields().ByName(name.Name())
	if fd == nil || fd.Kind() != protoreflect.StringKind || fd.IsList() {
		return nil, fmt.Errorf("expected singular string field %q", field)
	}
	rules, _ := proto.GetExtension(fd.Options(), validate.E_Field).(*validate.FieldRules)
	var ids []string
	if rules.GetIgnore() != validate.Ignore_IGNORE_ALWAYS {
		ids = rules.GetString().GetIn()
	}
	if err := checkChoices(ids, rows); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return rows, nil
}

func checkChoices(ids []string, rows []any) error {
	if len(rows) == 0 {
		return fmt.Errorf("empty choices")
	}
	seen := make(map[string]bool, len(rows))
	for i, value := range rows {
		row, _ := value.(map[string]any)
		id, ok := row["id"].(string)
		label, _ := row["label"].(string)
		switch {
		case !ok || strings.TrimSpace(label) == "":
			return fmt.Errorf("choice %d requires a string id and a label", i)
		case seen[id]:
			return fmt.Errorf("duplicate choice %q", id)
		case len(ids) > 0 && !slices.Contains(ids, id):
			return fmt.Errorf("choice %q is outside string.in", id)
		}
		seen[id] = true
	}
	for _, id := range ids {
		if !seen[id] {
			return fmt.Errorf("missing choice for string.in value %q", id)
		}
	}
	return nil
}
