package archir

import (
	"fmt"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Resolve state references only after collecting imported and nested types.
// Missing message types are reported alongside other unknown symbols by lint.
func checkStateFields(c *Cell, msg protoreflect.MessageDescriptor) error {
	if c.Meta["sf.starter"] == "crud" {
		if err := checkStarterStatus(c, msg); err != nil {
			return err
		}
	}
	if msg == nil {
		return nil
	}
	for _, ref := range []struct{ label, name string }{
		{"scope_field", c.State.ScopeField},
		{"version_field", c.State.VersionField},
	} {
		if ref.name == "" {
			continue
		}
		// SQL projections accept both the Protobuf field and its column alias.
		var field protoreflect.FieldDescriptor
		for i := 0; i < msg.Fields().Len(); i++ {
			f := msg.Fields().Get(i)
			opt, _ := sfopts.GetFieldContractOptions(f)
			if string(f.Name()) != ref.name && opt.GetColumn() != ref.name {
				continue
			}
			if field != nil {
				return fmt.Errorf("%s: ambiguous %s %q on %s", c.FullName, ref.label, ref.name, msg.FullName())
			}
			field = f
		}
		if field == nil || field.IsList() || field.IsMap() || field.Message() != nil {
			return fmt.Errorf("%s: %s %q must identify a scalar field of %s", c.FullName, ref.label, ref.name, msg.FullName())
		}
		if ref.label == "version_field" && c.ResourceName != "" && c.RPCInputs["Update"+c.ResourceName] != "" && strings.HasPrefix(c.State.StorageRef, "db:") {
			// Generated CRUD SQL increments the version on each successful update.
			switch field.Kind() {
			case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
				protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
				protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
			default:
				return fmt.Errorf("%s: version_field %q must be an integer for SQL updates", c.FullName, ref.name)
			}
		}
	}
	return nil
}

// The built-in SQL and Node handlers both store 1 on insert and 2 on soft
// delete. Check the wire numbers as well as the field kind before generation.
// Custom resources without the starter opt-in own their enum contracts.
func checkStarterStatus(c *Cell, msg protoreflect.MessageDescriptor) error {
	if msg == nil {
		return fmt.Errorf("%s: sf.starter=crud requires a state_message", c.FullName)
	}
	status := msg.Fields().ByName("status")
	if status == nil || status.Kind() != protoreflect.EnumKind || status.Cardinality() != protoreflect.Optional ||
		status.ContainingOneof() != nil || status.HasOptionalKeyword() || status.Enum().FullName() != msg.FullName()+"Status" {
		return fmt.Errorf("%s: sf.starter=crud requires singular %sStatus status", c.FullName, msg.FullName())
	}
	values := status.Enum().Values()
	for i, suffix := range []string{"UNSPECIFIED", "ACTIVE", "DELETED"} {
		key := protoreflect.Name(strings.ToUpper(c.Domain) + "_STATUS_" + suffix)
		v := values.ByName(key)
		if v == nil || v.Number() != protoreflect.EnumNumber(i) || values.ByNumber(v.Number()) != v {
			return fmt.Errorf("%s: sf.starter=crud requires %s = %d in %s", c.FullName, key, i, status.Enum().FullName())
		}
	}
	if values.Len() != 3 {
		return fmt.Errorf("%s: sf.starter=crud requires exactly three statuses in %s", c.FullName, status.Enum().FullName())
	}
	return nil
}
