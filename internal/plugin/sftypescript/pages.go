package sftypescript

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/sfopts"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"go.einride.tech/aip/fieldbehavior"
	"go.einride.tech/aip/reflect/aipreflect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Page describes one state resource, shared by all its RPCs. Property names
// are Protobuf-ES names. Only PageField.Name uses the wire spelling for masks.
type Page struct {
	Name, Plural, Title, Display, Scope, Version, Parent string
	Schema, Module, QueryModule                          string
	Create, Update, Delete, Get, List                    string
	Items, Property                                      string
	Paginated                                            bool
	Fields                                               []PageField
	scopeType                                            string
}

type PageField struct {
	Name, Prop, Label, Kind                              string
	Reference, RefDisplay, RefPlural, RefScope           string
	Required, Immutable, OutputOnly, Repeated, Multiline bool
	MinLength, MaxLength                                 uint64
}

// Pages only projects opted-in application resources. Starter resources own a
// separate layout. In particular, an arbitrary RPC input never becomes a form.
func (p *Plan) Pages() ([]Page, error) {
	var pages []Page
	symbols := make(exports)
	messages := messageIndex(p.gen.Files)
	names := map[string]string{"controls": "shared page controls", "app": "application entry"}
	resources := map[string]int{}
	for _, c := range p.Arch.Cells {
		if !p.Services.hosted[c.FullName] || c.State.StateMessage == "" || c.Meta["sf.starter"] == "crud" {
			continue
		}
		msg := messages[c.State.StateMessage]
		if msg == nil {
			continue
		}
		page, resource, err := projectPage(c, msg, symbols)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.FullName, err)
		}
		if page == nil {
			continue
		}
		key := strings.ToLower(page.Name)
		if prev := names[key]; prev != "" {
			return nil, fmt.Errorf("%s and %s both generate pages/%s.tsx", prev, c.FullName, page.Name)
		}
		names[key] = c.FullName
		if resource != "" {
			if _, ok := resources[resource]; ok {
				return nil, fmt.Errorf("%s: duplicate google.api.resource type %q", c.FullName, resource)
			}
			resources[resource] = len(pages)
		}
		pages = append(pages, *page)
	}
	// Resolve by the full google.api.resource type, including forward and
	// cross-package references. Never issue an unscoped query for scoped data.
	for n := range pages {
		page := &pages[n]
		if index, ok := resources[page.scopeType]; ok {
			page.Parent = pages[index].Name
		}
		for i := range page.Fields {
			f := &page.Fields[i]
			if f.Reference == "" {
				continue
			}
			index, ok := resources[f.Reference]
			if !ok {
				return nil, fmt.Errorf("%s.%s: resource_reference %q has no public CRUD page", page.Name, f.Name, f.Reference)
			}
			target := pages[index]
			if target.Scope != "" && (target.Scope != page.Scope || target.scopeType != page.scopeType) {
				return nil, fmt.Errorf("%s.%s: cannot supply %s scope %q (%s) from %q (%s)", page.Name, f.Name, target.Name, target.Scope, target.scopeType, page.Scope, page.scopeType)
			}
			f.Reference, f.RefDisplay, f.RefPlural, f.RefScope = target.Name, target.Display, target.Plural, target.Scope
		}
	}
	return pages, nil
}

func projectPage(c *archir.Cell, msg protoreflect.MessageDescriptor, symbols exports) (*Page, string, error) {
	options, _ := sfopts.GetTypeContractOptions(msg)
	crud := options.GetCrud()
	resource, _ := proto.GetExtension(msg.Options(), annotations.E_Resource).(*annotations.ResourceDescriptor)
	if crud == nil && resource == nil {
		return nil, "", nil
	}
	svc := c.Descriptor()
	name := string(msg.Name())
	method := func(verb string) protoreflect.MethodDescriptor {
		return svc.Methods().ByName(protoreflect.Name(verb + name))
	}
	create, get, update, remove := method("Create"), method("Get"), method("Update"), method("Delete")
	if create == nil || get == nil || update == nil || remove == nil {
		return nil, "", nil
	}
	list, err := pageList(svc, msg)
	if err != nil || list == nil {
		return nil, "", err
	}
	if resource != nil {
		if err := aipreflect.ResourceType(resource.GetType()).Validate(); err != nil {
			return nil, "", fmt.Errorf("%s: %w", msg.FullName(), err)
		}
	}
	for _, m := range []protoreflect.MethodDescriptor{create, get, update} {
		if m.Output() != msg {
			return nil, "", fmt.Errorf("%s must return %s", m.Name(), msg.FullName())
		}
	}
	if remove.Output().FullName() != "google.protobuf.Empty" {
		return nil, "", fmt.Errorf("%s must return google.protobuf.Empty", remove.Name())
	}
	for _, m := range []protoreflect.MessageDescriptor{msg, get.Input(), remove.Input()} {
		if err := requirePageField(m, "id", protoreflect.StringKind); err != nil {
			return nil, "", err
		}
	}
	mask := update.Input().Fields().ByName("update_mask")
	if !singlePageField(mask) || mask.Message() == nil || mask.Message().FullName() != "google.protobuf.FieldMask" {
		return nil, "", fmt.Errorf("%s requires google.protobuf.FieldMask update_mask", update.Input().FullName())
	}
	prop, err := pageMember(create.Input(), msg, false)
	if err != nil {
		return nil, "", err
	}
	other, err := pageMember(update.Input(), msg, false)
	if err != nil {
		return nil, "", err
	}
	if prop != other {
		return nil, "", fmt.Errorf("create and update must use the same resource field, got %s and %s", prop, other)
	}
	items, err := pageMember(list.Output(), msg, true)
	if err != nil {
		return nil, "", err
	}
	plural := strings.TrimPrefix(string(list.Name()), "List")
	page := &Page{
		Name: name, Plural: plural, Title: cmp.Or(crud.GetTitle(), c.Meta["title"], name),
		Schema: symbols.name(msg), Module: strings.TrimPrefix(sdkModule(msg.ParentFile()), "./"),
		QueryModule: strings.TrimSuffix(svc.ParentFile().Path(), ".proto") + "-" + string(svc.Name()) + "_connectquery.js",
		Create:      "create" + name, Update: "update" + name, Delete: "delete" + name, Get: "get" + name, List: "list" + plural,
		Property: esProperty(prop), Items: esProperty(items),
	}
	if err := page.projectPagination(list); err != nil {
		return nil, "", err
	}
	if err := page.projectFields(msg, list.Input(), c.State, crud.GetDisplayField()); err != nil {
		return nil, "", err
	}
	for _, binding := range []struct {
		method protoreflect.MethodDescriptor
		props  []string
	}{
		{create, []string{page.Property}},
		{update, []string{page.Property, "updateMask"}},
		{get, []string{"id"}}, {remove, []string{"id"}},
		{list, []string{page.Scope, "pageSize", "pageToken"}},
	} {
		if err := checkPageRequest(binding.method, binding.props); err != nil {
			return nil, "", err
		}
	}
	return page, resource.GetType(), nil
}

// A required argument outside the resource is application-specific. Do
// not generate a second form for it or send a request that cannot pass.
func checkPageRequest(method protoreflect.MethodDescriptor, props []string) error {
	if method.IsStreamingClient() || method.IsStreamingServer() {
		return fmt.Errorf("%s must be unary", method.Name())
	}
	fields := method.Input().Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		rules, _ := proto.GetExtension(f.Options(), validate.E_Field).(*validate.FieldRules)
		if !rules.GetRequired() && !fieldbehavior.Has(f, annotations.FieldBehavior_REQUIRED) && f.Cardinality() != protoreflect.Required {
			continue
		}
		if !codegen.ValidModelName(string(f.Name())) || !slices.Contains(props, esProperty(string(f.Name()))) {
			return fmt.Errorf("%s: unsupported required argument %s", method.Name(), f.FullName())
		}
	}
	return nil
}

func (p *Page) projectPagination(list protoreflect.MethodDescriptor) error {
	in, out := list.Input(), list.Output()
	if in.Fields().ByName("page_token") == nil && in.Fields().ByName("page_size") == nil && out.Fields().ByName("next_page_token") == nil {
		return nil
	}
	p.Paginated = true
	if err := requirePageField(in, "page_size", protoreflect.Int32Kind); err != nil {
		return err
	}
	if err := requirePageField(in, "page_token", protoreflect.StringKind); err != nil {
		return err
	}
	return requirePageField(out, "next_page_token", protoreflect.StringKind)
}

// Prefer the conventional method, otherwise accept an irregular plural when
// exactly one List RPC returns a collection of the state message.
func pageList(svc protoreflect.ServiceDescriptor, msg protoreflect.MessageDescriptor) (protoreflect.MethodDescriptor, error) {
	methods := svc.Methods()
	if list := methods.ByName(protoreflect.Name("List" + codegen.PluralName(string(msg.Name())))); list != nil {
		return list, nil
	}
	var candidate protoreflect.MethodDescriptor
	for i := range methods.Len() {
		m := methods.Get(i)
		if suffix, ok := strings.CutPrefix(string(m.Name()), "List"); !ok || suffix == "" {
			continue
		}
		if _, err := pageMember(m.Output(), msg, true); err == nil {
			if candidate != nil {
				return nil, fmt.Errorf("ambiguous List RPCs for %s", msg.FullName())
			}
			candidate = m
		}
	}
	return candidate, nil
}

func singlePageField(f protoreflect.FieldDescriptor) bool {
	return f != nil && !f.IsList() && !f.IsMap() && (f.ContainingOneof() == nil || f.ContainingOneof().IsSynthetic())
}

func requirePageField(msg protoreflect.MessageDescriptor, name protoreflect.Name, kind protoreflect.Kind) error {
	f := msg.Fields().ByName(name)
	if !singlePageField(f) || f.Kind() != kind {
		return fmt.Errorf("%s requires singular %s %s", msg.FullName(), kind, name)
	}
	return nil
}

func pageMember(envelope, msg protoreflect.MessageDescriptor, repeated bool) (string, error) {
	var found string
	for i := range envelope.Fields().Len() {
		f := envelope.Fields().Get(i)
		if f.Message() != msg || f.IsList() != repeated || (!repeated && !singlePageField(f)) {
			continue
		}
		if found != "" || !codegen.ValidModelName(string(f.Name())) {
			return "", fmt.Errorf("%s requires one unambiguous snake_case field of type %s", envelope.FullName(), msg.FullName())
		}
		found = string(f.Name())
	}
	if found == "" {
		return "", fmt.Errorf("%s requires a %s field (repeated=%v)", envelope.FullName(), msg.FullName(), repeated)
	}
	return found, nil
}

func (p *Page) projectFields(msg, list protoreflect.MessageDescriptor, state archir.StateSpec, display string) error {
	for i := range msg.Fields().Len() {
		f := msg.Fields().Get(i)
		name := string(f.Name())
		if !codegen.ValidModelName(name) {
			return fmt.Errorf("%s: expected a snake_case field", f.FullName())
		}
		opts, _ := sfopts.EffectiveFieldOptions(f)
		ref, _ := proto.GetExtension(f.Options(), annotations.E_ResourceReference).(*annotations.ResourceReference)
		matches := func(key string) bool { return key != "" && (key == name || key == opts.GetColumn()) }
		switch {
		case matches(state.ScopeField):
			if err := requirePageField(msg, f.Name(), protoreflect.StringKind); err != nil {
				return err
			}
			if err := requirePageField(list, f.Name(), protoreflect.StringKind); err != nil {
				return err
			}
			p.Scope = esProperty(name)
			p.scopeType = ref.GetType()
			continue
		case matches(state.VersionField):
			p.Version = esProperty(name)
			continue
		}
		switch name {
		case "id", "version", "status", "created_at", "updated_at", "deleted_at":
			continue
		}
		if o := f.ContainingOneof(); o != nil && !o.IsSynthetic() {
			return fmt.Errorf("%s: explicit oneof requires a custom page", f.FullName())
		}
		rules, _ := proto.GetExtension(f.Options(), validate.E_Field).(*validate.FieldRules)
		length := rules.GetString()
		field := PageField{
			Name: name, Prop: esProperty(name), Kind: pageKind(f), Repeated: f.IsList(),
			Label:      cmp.Or(opts.GetMeta()["label"], strings.ReplaceAll(name, "_", " ")),
			Multiline:  opts.GetMeta()["multiline"] == "true",
			Required:   rules.GetRequired() || fieldbehavior.Has(f, annotations.FieldBehavior_REQUIRED),
			Immutable:  opts.GetImmutable() || fieldbehavior.Has(f, annotations.FieldBehavior_IMMUTABLE),
			OutputOnly: fieldbehavior.Has(f, annotations.FieldBehavior_OUTPUT_ONLY),
			MinLength:  length.GetMinLen(), MaxLength: length.GetMaxLen(),
		}
		if length.HasLen() {
			field.MinLength, field.MaxLength = length.GetLen(), length.GetLen()
		}
		switch {
		case ref != nil:
			if field.Kind != "string" || ref.GetChildType() != "" || ref.GetType() == "" || ref.GetType() == "*" {
				return fmt.Errorf("%s: resource_reference requires a string ID or repeated string IDs and a concrete type", f.FullName())
			}
			field.Reference = ref.GetType()
		case field.Repeated:
			field.Kind = "custom"
		case field.Kind == "string" && (name == display || display == "" && p.Display == ""):
			p.Display = field.Prop
		}
		p.Fields = append(p.Fields, field)
	}
	if p.Display == "" && display != "" {
		return fmt.Errorf("%s: display_field %q must name a non-reference string field", msg.FullName(), display)
	}
	p.Display = cmp.Or(p.Display, "id")
	return nil
}

func pageKind(f protoreflect.FieldDescriptor) string {
	opts, _ := f.Options().(*descriptorpb.FieldOptions)
	if opts.GetJstype() == descriptorpb.FieldOptions_JS_STRING {
		return "custom"
	}
	switch f.Kind() {
	case protoreflect.Sint32Kind, protoreflect.Sfixed32Kind, protoreflect.Int32Kind:
		return "int32"
	case protoreflect.Fixed32Kind, protoreflect.Uint32Kind:
		return "uint32"
	case protoreflect.Sint64Kind, protoreflect.Sfixed64Kind, protoreflect.Int64Kind:
		return "int64"
	case protoreflect.Fixed64Kind, protoreflect.Uint64Kind:
		return "uint64"
	case protoreflect.BoolKind, protoreflect.StringKind, protoreflect.FloatKind, protoreflect.DoubleKind:
		return f.Kind().String()
	default:
		return "custom"
	}
}
