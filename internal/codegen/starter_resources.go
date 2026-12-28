package codegen

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/sfopts"

	"go.einride.tech/aip/fieldbehavior"
	"go.einride.tech/aip/reflect/aipreflect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// StarterResources projects the same resource contracts for both plugins,
// including references to targets declared later or in another input file.
func StarterResources(arch *archir.Architecture, language v2.TargetLanguage) ([]*ResourceSpec, error) {
	cells, err := SelectStarters(arch, language)
	if err != nil {
		return nil, err
	}
	var resources []*ResourceSpec
	for _, cell := range cells {
		r, err := starterResource(cell)
		if err != nil {
			return nil, fmt.Errorf("%s sf.starter=crud: %w", cell.FullName, err)
		}
		resources = append(resources, r)
	}
	if err := ResolveReferences(resources); err != nil {
		return nil, err
	}
	return resources, nil
}

// ResolveReferences binds by resource type, never by a service suffix or
// guessed table. This keeps deployment selection distinct from a service
// dependency: two stores may reference each other without a synchronous RPC.
func ResolveReferences(resources []*ResourceSpec) error {
	types, tables := map[string]*ResourceSpec{}, map[string]*ResourceSpec{}
	for _, r := range resources {
		if other := tables[r.Table]; other != nil {
			return fmt.Errorf("duplicate CRUD table %q on %s and %s", r.Table, other.FullName, r.FullName)
		}
		tables[r.Table] = r
		if r.ResourceType == "" {
			continue
		}
		if other := types[r.ResourceType]; other != nil {
			return fmt.Errorf("duplicate google.api.resource type %q on %s and %s", r.ResourceType, other.FullName, r.FullName)
		}
		types[r.ResourceType] = r
	}
	// Historical identities share the same namespace as live resource types.
	// References always target the current type, never a migration alias.
	identities := map[string]*ResourceSpec{}
	for _, r := range resources {
		if r.Identity == "" {
			continue
		}
		if other := types[r.Identity]; other != nil && other != r {
			return fmt.Errorf("%s: CRUD identity %q is the current resource type of %s", r.FullName, r.Identity, other.FullName)
		}
		if other := identities[r.Identity]; other != nil {
			return fmt.Errorf("duplicate CRUD identity %q on %s and %s", r.Identity, other.FullName, r.FullName)
		}
		identities[r.Identity] = r
	}
	for _, r := range resources {
		for i := range r.Fields {
			f := &r.Fields[i]
			ref := f.Reference
			if ref == nil {
				continue
			}
			target := types[ref.Type]
			if target == nil {
				return fmt.Errorf("%s.%s: unknown local CRUD resource %q, declare (google.api.resource).type on a target in this application", r.Type, f.Name, ref.Type)
			}
			ref.Name, ref.Table = target.Name, target.Table
			f.Filterable, f.Column.Index, f.Column.Filterable = true, true, true
		}
	}
	// A required cycle can never be seeded with single-record Create RPCs.
	// Optional links can be assigned later and do not block creation.
	visiting, done := map[*ResourceSpec]bool{}, map[*ResourceSpec]bool{}
	var visit func(*ResourceSpec) error
	visit = func(r *ResourceSpec) error {
		if done[r] {
			return nil
		}
		visiting[r] = true
		for _, f := range r.Fields {
			if f.Reference == nil || !f.Required {
				continue
			}
			parent := types[f.Reference.Type]
			if visiting[parent] {
				return fmt.Errorf("%s.%s: required reference cycle through %s, make at least one link optional", r.Type, f.Name, parent.Type)
			}
			if err := visit(parent); err != nil {
				return err
			}
		}
		delete(visiting, r)
		done[r] = true
		return nil
	}
	for _, r := range resources {
		if err := visit(r); err != nil {
			return err
		}
	}
	return nil
}

func starterResource(cell *archir.Cell) (*ResourceSpec, error) {
	svc := cell.Descriptor()
	if svc == nil {
		return nil, fmt.Errorf("missing service descriptor")
	}
	table, ok := strings.CutPrefix(cell.State.StorageRef, "db:")
	if !ok || !ValidModelName(table) || strings.HasPrefix(table, "sqlite_") || !ValidModelName(cell.Domain) {
		return nil, fmt.Errorf("expected a domain and db:table with lowercase snake_case names")
	}
	typ := PascalName(cell.Domain)
	collection := PluralName(typ)
	if string(svc.Name()) != typ+"Service" {
		return nil, fmt.Errorf("expected service %sService", typ)
	}
	method := func(name string) protoreflect.MethodDescriptor {
		return svc.Methods().ByName(protoreflect.Name(name))
	}
	for _, name := range []string{"Create" + typ, "Get" + typ, "List" + collection, "Update" + typ, "Delete" + typ} {
		if m := method(name); m == nil || m.IsStreamingClient() || m.IsStreamingServer() {
			return nil, fmt.Errorf("expected unary RPC %s", name)
		}
	}
	message := method("Create" + typ).Output()
	if string(message.FullName()) != cell.State.StateMessage || string(message.Name()) != typ || message.ParentFile().Package() != svc.ParentFile().Package() {
		return nil, fmt.Errorf("expected Create%s to return the local state_message %s", typ, typ)
	}
	for _, name := range []string{"Get" + typ, "Update" + typ} {
		if method(name).Output() != message {
			return nil, fmt.Errorf("%s must return %s", name, message.FullName())
		}
	}
	singular := func(f protoreflect.FieldDescriptor) bool {
		return f != nil && !f.IsList() && !f.IsMap() && f.ContainingOneof() == nil && !f.HasOptionalKeyword()
	}
	for _, name := range []string{"Create" + typ, "Update" + typ} {
		f := method(name).Input().Fields().ByName(protoreflect.Name(cell.Domain))
		if !singular(f) || f.Message() != message {
			return nil, fmt.Errorf("%s input requires %s %s", name, typ, cell.Domain)
		}
	}
	mask := method("Update" + typ).Input().Fields().ByName("update_mask")
	if !singular(mask) || mask.Message() == nil || mask.Message().FullName() != "google.protobuf.FieldMask" {
		return nil, fmt.Errorf("method Update%s requires google.protobuf.FieldMask update_mask", typ)
	}
	list := method("List" + collection)
	// Validate the fields accessed by the SDK and Node adapter before emitting
	// files. A changed RPC shape should point to its contract, not fail in tsc.
	for _, required := range []struct {
		msg  protoreflect.MessageDescriptor
		name protoreflect.Name
		kind protoreflect.Kind
	}{
		{method("Get" + typ).Input(), "id", protoreflect.StringKind},
		{method("Delete" + typ).Input(), "id", protoreflect.StringKind},
		{list.Input(), "page_token", protoreflect.StringKind},
		{list.Input(), "page_size", protoreflect.Int32Kind},
		{list.Output(), "next_page_token", protoreflect.StringKind},
	} {
		f := required.msg.Fields().ByName(required.name)
		if !singular(f) || f.Kind() != required.kind {
			return nil, fmt.Errorf("%s requires singular %s %s", required.msg.FullName(), required.kind, required.name)
		}
	}
	for _, name := range []protoreflect.Name{"filter", "order_by"} {
		f := list.Input().Fields().ByName(name)
		if !singular(f) || f.Kind() != protoreflect.StringKind {
			return nil, fmt.Errorf("%s requires singular string %s", list.Input().FullName(), name)
		}
	}
	items := method("List" + collection).Output().Fields().ByName(protoreflect.Name(table))
	if items == nil || !items.IsList() || items.Message() != message {
		return nil, fmt.Errorf("expected List%s output to contain repeated %s %s", collection, typ, table)
	}
	if method("Delete"+typ).Output().FullName() != "google.protobuf.Empty" {
		return nil, fmt.Errorf("method Delete%s must return google.protobuf.Empty", typ)
	}
	model := &ResourceSpec{Name: cell.Domain, Type: typ, Collection: collection, Table: table, SoftDelete: true, Starter: true,
		FullName: cell.FullName, Title: cell.Meta["title"]}
	fields := message.Fields()
	for _, name := range []protoreflect.Name{"id", "status", "created_at", "updated_at"} {
		f := fields.ByName(name)
		if !singular(f) ||
			(name == "id" && f.Kind() != protoreflect.StringKind) ||
			(name == "status" && f.Kind() != protoreflect.EnumKind) ||
			(name != "id" && name != "status" && !resourceTime(f)) {
			return nil, fmt.Errorf("expected standard %s.%s field", typ, name)
		}
	}
	status := fields.ByName("status").Enum()
	if string(status.FullName()) != string(message.FullName())+"Status" {
		return nil, fmt.Errorf("%s.status requires the local %sStatus enum", typ, typ)
	}
	for i, suffix := range []string{"_UNSPECIFIED", "_ACTIVE", "_DELETED"} {
		value := status.Values().ByNumber(protoreflect.EnumNumber(i))
		if value == nil || !strings.HasSuffix(string(value.Name()), suffix) {
			return nil, fmt.Errorf("%s must define *%s = %d", status.FullName(), suffix, i)
		}
	}
	for i := range fields.Len() {
		f := fields.Get(i)
		switch f.Name() {
		case "id", "status", "created_at", "updated_at":
			if contract, _ := sfopts.GetFieldContractOptions(f); contract.GetBackfill() != nil {
				return nil, fmt.Errorf("%s: a system field cannot be backfilled", f.FullName())
			}
			if proto.HasExtension(f.Options(), annotations.E_ResourceReference) {
				return nil, fmt.Errorf("%s: a system field cannot reference another resource", f.FullName())
			}
			continue
		}
		field, err := ProjectResourceField(f)
		if err != nil {
			return nil, err
		}
		model.Fields = append(model.Fields, field)
	}
	if len(model.Fields) == 0 {
		return nil, fmt.Errorf("expected at least one application field")
	}
	if err := model.ApplyResourceOptions(message); err != nil {
		return nil, err
	}
	return model, nil
}

// ApplyResourceOptions binds compile-time hints to real field descriptors
// before any template sees them. Keep SQL names out of the authoring schema.
func (r *ResourceSpec) ApplyResourceOptions(msg protoreflect.MessageDescriptor) error {
	kind, err := declaredResourceType(msg)
	if err != nil {
		return err
	}
	r.ResourceType = kind
	opts, _ := sfopts.GetTypeContractOptions(msg)
	hints := opts.GetCrud()
	r.Identity = hints.GetIdentity()
	if r.Identity == "" {
		r.Identity = kind
	} else if err := aipreflect.ResourceType(r.Identity).Validate(); err != nil {
		return fmt.Errorf("%s: invalid CRUD identity %q: %w", msg.FullName(), r.Identity, err)
	}
	if title := hints.GetTitle(); title != "" {
		if r.Title != "" && r.Title != title {
			return fmt.Errorf("%s: conflicting service and message titles", msg.FullName())
		}
		r.Title = title
	}
	if r.Title == "" {
		r.Title = r.Type
	}
	fields := make(map[string]ResourceField, len(r.Fields))
	for _, f := range r.Fields {
		fields[f.Name] = f
	}
	if display := hints.GetDisplayField(); display != "" {
		if field, ok := fields[display]; !ok || field.Kind != "string" || field.Reference != nil {
			return fmt.Errorf("%s: display_field %q must name a non-reference string field", msg.FullName(), display)
		}
		r.DisplayField = display
	}
	keys := hints.GetUniqueTogether()
	if len(keys) == 1 {
		return fmt.Errorf("%s: unique_together needs at least two required references; for one reference set field_contract.unique", msg.FullName())
	}
	used := map[string]bool{}
	for _, key := range keys {
		f, ok := fields[key]
		if !ok || !f.Required || f.Reference == nil || used[key] {
			return fmt.Errorf("%s: unique_together expects distinct required references, got %q", msg.FullName(), key)
		}
		used[key] = true
		r.UniqueTogether = append(r.UniqueTogether, f.Column.ColumnName)
	}
	return nil
}

// declaredResourceType reads the standard message annotation. The built-in
// store uses the literal ID as its resource name and resolves references by
// the complete type, not by the unqualified message name.
func declaredResourceType(message protoreflect.MessageDescriptor) (string, error) {
	d, _ := proto.GetExtension(message.Options(), annotations.E_Resource).(*annotations.ResourceDescriptor)
	if d == nil {
		return "", nil
	}
	kind := aipreflect.ResourceType(d.GetType())
	if err := kind.Validate(); err != nil {
		return "", fmt.Errorf("%s: %w", message.FullName(), err)
	}
	if kind.Type() != string(message.Name()) {
		return "", fmt.Errorf("%s: google.api.resource type %q must match the message name", message.FullName(), kind)
	}
	if d.GetNameField() != "" && d.GetNameField() != "id" {
		return "", fmt.Errorf("%s: the CRUD store uses id as name_field", message.FullName())
	}
	for _, pattern := range d.GetPattern() {
		if pattern != "{id}" {
			return "", fmt.Errorf("%s: local CRUD references use literal IDs, resource pattern %q requires a custom service", message.FullName(), pattern)
		}
	}
	return d.GetType(), nil
}

func resourceTime(f protoreflect.FieldDescriptor) bool {
	return f.Message() != nil && f.Message().FullName() == "google.protobuf.Timestamp"
}

// ProjectResourceField is shared by compact message declarations and explicit
// CRUD services. Protobuf-ES and the Go model retain language-specific names.
func ProjectResourceField(f protoreflect.FieldDescriptor) (ResourceField, error) {
	name := string(f.Name())
	kind := f.Kind().String()
	if resourceTime(f) {
		kind = "timestamp"
	}
	field, ok := NewResourceField(name, kind)
	if !ok || !ValidModelName(name) || f.IsList() || f.IsMap() || f.ContainingOneof() != nil || f.HasOptionalKeyword() {
		return ResourceField{}, fmt.Errorf("unsupported starter field %s (expected a singular scalar or google.protobuf.Timestamp)", f.FullName())
	}
	field.Number = int32(f.Number())
	contract, _ := sfopts.GetFieldContractOptions(f)
	if backfill := contract.GetBackfill(); backfill != nil {
		switch value := backfill.GetValue().(type) {
		case *v2.FieldBackfill_Literal:
			// The migration planner parses the target type, including empty strings.
		case *v2.FieldBackfill_FromField:
			source := f.ContainingMessage().Fields().ByNumber(protoreflect.FieldNumber(value.FromField))
			if source == nil || source.Number() == f.Number() {
				return ResourceField{}, fmt.Errorf("%s: backfill.from_field %d must refer to another field in this message", f.FullName(), value.FromField)
			}
			switch source.Name() {
			case "id", "status", "created_at", "updated_at":
				return ResourceField{}, fmt.Errorf("%s: backfill.from_field cannot reference system field %s", f.FullName(), source.Name())
			}
		default:
			return ResourceField{}, fmt.Errorf("%s: backfill requires literal or from_field", f.FullName())
		}
		field.Backfill = proto.CloneOf(backfill)
	}
	opts, _ := sfopts.EffectiveFieldOptions(f)
	if column := opts.GetColumn(); column != "" {
		field.Column.ColumnName = column
	}
	field.Column.Unique, field.Column.Index = opts.GetUnique(), opts.GetIndex()
	field.Column.SQLType, field.Column.IsJSON = opts.GetSqlType(), opts.GetJson()
	field.Label = opts.GetMeta()["label"]
	if field.Label == "" {
		field.Label = strings.ReplaceAll(name, "_", " ")
	}
	field.Immutable = opts.GetImmutable() || fieldbehavior.Has(f, annotations.FieldBehavior_IMMUTABLE)
	field.Required = fieldbehavior.Has(f, annotations.FieldBehavior_REQUIRED)
	field.OutputOnly = fieldbehavior.Has(f, annotations.FieldBehavior_OUTPUT_ONLY)
	field.Filterable, field.Sortable = opts.GetFilterable(), opts.GetSortable()
	if ref, _ := proto.GetExtension(f.Options(), annotations.E_ResourceReference).(*annotations.ResourceReference); ref != nil {
		if kind != "string" || ref.GetType() == "" || ref.GetType() == "*" || ref.GetChildType() != "" || field.OutputOnly || field.Column.IsJSON {
			return ResourceField{}, fmt.Errorf("%s: resource_reference requires a writable singular string ID and a concrete target type", f.FullName())
		}
		field.Reference = &ResourceReference{Type: ref.GetType()}
	}
	return field, nil
}
