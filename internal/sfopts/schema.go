package sfopts

import (
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protopath"
	"google.golang.org/protobuf/reflect/protorange"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

// ValidateSchemas checks the model the producer encoded against the bindings
// compiled into sf. A valid descriptor set can otherwise silently decode as
// an application with no channels or no policy. Older subsets remain valid.
// Source paths, language options, comments and unrelated imports may differ.
func ValidateSchemas(files []protoreflect.FileDescriptor) error {
	// Report the responsible declaration before its decoding symptoms,
	// regardless of whether a caller supplied dependency or filename order.
	linked := make(map[string]protoreflect.FileDescriptor, len(files))
	for _, file := range files {
		linked[file.Path()] = file
		if err := validateExtensions(file.Extensions()); err != nil {
			return err
		}
		if err := validateNestedExtensions(file.Messages()); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := validateOptionData(file, linked); err != nil {
			return err
		}
	}
	return nil
}

// FieldBehavior returns the validated AIP option at its producer's actual
// location. File names can change when an application vendors annotations.
func FieldBehavior(file protoreflect.FileDescriptor) protoreflect.ExtensionDescriptor {
	want := annotations.E_FieldBehavior.TypeDescriptor()
	if d := file.Extensions().ByName(want.Name()); d != nil && d.FullName() == want.FullName() {
		return d
	}
	return nil
}

// A globally registered extension can decode bytes even when the producer
// never declared it. Only count declarations in this file, its imports or
// their public re-exports. The declarations themselves were checked above.
func visibleExtensions(file protoreflect.FileDescriptor, optionImports []string, linked map[string]protoreflect.FileDescriptor) optionDeclarations {
	visible := optionDeclarations{}
	var collect func(protoreflect.ExtensionDescriptors, protoreflect.MessageDescriptors)
	collect = func(exts protoreflect.ExtensionDescriptors, messages protoreflect.MessageDescriptors) {
		for i := range exts.Len() {
			d := exts.Get(i)
			visible[optionKey{d.ContainingMessage().FullName(), d.Number()}] = d.FullName()
		}
		for i := range messages.Len() {
			m := messages.Get(i)
			collect(m.Extensions(), m.Messages())
		}
	}
	seen := map[string]bool{}
	var visit func(protoreflect.FileDescriptor)
	visit = func(f protoreflect.FileDescriptor) {
		if f == nil || seen[f.Path()] {
			return
		}
		seen[f.Path()] = true
		collect(f.Extensions(), f.Messages())
		for i := range f.Imports().Len() {
			dep := f.Imports().Get(i)
			if f == file || dep.IsPublic {
				visit(dep.FileDescriptor)
			}
		}
	}
	visit(file)
	// Edition 2024 import option declarations live in a separate list.
	// protodesc can return a placeholder if the dependency was read later.
	for _, path := range optionImports {
		visit(linked[path])
	}
	return visible
}

// Extension numbers are scoped to their extendee.
type optionKey struct {
	owner  protoreflect.FullName
	number protoreflect.FieldNumber
}

type optionDeclarations map[optionKey]protoreflect.FullName

func validateOptionData(file protoreflect.FileDescriptor, linked map[string]protoreflect.FileDescriptor) error {
	f := protodesc.ToFileDescriptorProto(file)
	f.SourceCodeInfo = nil
	var declarations optionDeclarations
	visible := func(owner protoreflect.FullName, number protoreflect.FieldNumber) protoreflect.FullName {
		if declarations == nil {
			declarations = visibleExtensions(file, f.OptionDependency, linked)
		}
		return declarations[optionKey{owner, number}]
	}
	// A complete protoc closure declaring options contains descriptor.proto.
	// In-memory descriptors may instead supply typed options directly.
	linkedOptions := linked[descriptorpb.File_google_protobuf_descriptor_proto.Path()] != nil || len(f.OptionDependency) != 0
	return protorange.Range(f.ProtoReflect(), func(path protopath.Values) error {
		field := path.Index(-1).Step.FieldDescriptor()
		if field != nil && field.IsExtension() {
			if err := checkOptionVersion(file.Path(), field); err != nil {
				return err
			}
			if linkedOptions && boundOption(field) && visible(field.ContainingMessage().FullName(), field.Number()) != field.FullName() {
				return fmt.Errorf("%s: missing declaration or import for option %s", file.Path(), field.FullName())
			}
		}
		// Zero selects the enum fallback. Other values must be HTTP error
		// responses. In particular, 200 would turn a fault into gRPC OK.
		if field != nil && field.IsExtension() &&
			(field.FullName() == "errors.code" || field.FullName() == "errors.default_code") {
			if code := path.Index(-1).Value.Int(); code != 0 && (code < 400 || code > 599) {
				return fmt.Errorf("%s: invalid %s %d at %s, expected 0 or 400..599", file.Path(), field.FullName(), code, path.Path)
			}
		}
		if path.Index(-1).Step.Kind() != protopath.UnknownAccessStep {
			return nil
		}
		parent := path.Index(-2).Value.Message()
		desc := parent.Descriptor()
		raw := parent.GetUnknown()
		for len(raw) > 0 {
			num, kind, n := protowire.ConsumeField(raw)
			if n < 0 {
				return fmt.Errorf("%s: invalid field in %s: %w", file.Path(), desc.FullName(), protowire.ParseError(n))
			}
			// Protovalidate is linked into generated applications.
			// Its options can remain opaque in a FileDescriptorSet.
			if slot := validationSlot(desc.FullName(), num); slot != nil {
				if kind != protowire.BytesType {
					return fmt.Errorf("%s: wrong wire type for %s", file.Path(), slot.name)
				}
				if visible(desc.FullName(), num) != slot.name {
					return fmt.Errorf("%s: missing declaration or import for option %s", file.Path(), slot.name)
				}
			} else if modelPackage(desc.ParentFile().Package()) || reservedTag(desc.FullName(), num) != nil {
				return fmt.Errorf("%s: unsupported field %d in %s at %s, check sf schema version", file.Path(), num, desc.FullName(), path.Path)
			} else if desc.ExtensionRanges().Has(num) && isOptionsMessage(desc) && visible(desc.FullName(), num) == "" {
				return fmt.Errorf("%s: undeclared extension %d of %s at %s", file.Path(), num, desc.FullName(), path.Path)
			}
			raw = raw[n:]
		}
		return nil
	})
}

func modelPackage(pkg protoreflect.FullName) bool {
	return pkg == "sf.arch.v2"
}

func isOptionsMessage(desc protoreflect.MessageDescriptor) bool {
	return desc.ParentFile().Path() == descriptorpb.File_google_protobuf_descriptor_proto.Path() &&
		strings.HasSuffix(string(desc.Name()), "Options")
}

var frameworkNamespace = regexp.MustCompile(`^sf\.(arch\.)?v[0-9]+((alpha|beta)[0-9]+)?$`)

func checkOptionVersion(path string, field protoreflect.FieldDescriptor) error {
	pkg := field.ParentFile().Package()
	if !modelPackage(pkg) && frameworkNamespace.MatchString(string(pkg)) && isOptionsMessage(field.ContainingMessage()) {
		return fmt.Errorf("%s: unsupported option %s, use sf.arch.v2", path, field.FullName())
	}
	return nil
}

// Only the extension envelopes are shared with the generated validators.
// Their rule vocabularies are versioned independently by Protovalidate.
type validationOption struct {
	name, owner, rules protoreflect.FullName
	number             protoreflect.FieldNumber
}

var validationOptions = [...]validationOption{
	{"buf.validate.message", "google.protobuf.MessageOptions", "buf.validate.MessageRules", 1159},
	{"buf.validate.oneof", "google.protobuf.OneofOptions", "buf.validate.OneofRules", 1159},
	{"buf.validate.field", "google.protobuf.FieldOptions", "buf.validate.FieldRules", 1159},
	{"buf.validate.predefined", "google.protobuf.FieldOptions", "buf.validate.PredefinedRules", 1160},
}

func validationSlot(owner protoreflect.FullName, number protoreflect.FieldNumber) *validationOption {
	for i := range validationOptions {
		slot := &validationOptions[i]
		if slot.owner == owner && slot.number == number {
			return slot
		}
	}
	return nil
}

func boundOption(d protoreflect.ExtensionDescriptor) bool {
	switch d.FullName() {
	case "errors.code", "errors.default_code", "google.api.http", "google.api.field_behavior",
		"google.api.resource", "google.api.resource_reference":
		return true
	}
	for _, slot := range validationOptions {
		if d.FullName() == slot.name {
			return true
		}
	}
	return modelPackage(d.ParentFile().Package()) || modelPackage(d.FullName().Parent())
}

func reservedTag(owner protoreflect.FullName, n protoreflect.FieldNumber) protoreflect.ExtensionDescriptor {
	ext, err := protoregistry.GlobalTypes.FindExtensionByNumber(owner, n)
	if err != nil {
		return nil
	}
	d := ext.TypeDescriptor()
	if boundOption(d) {
		return d
	}
	return nil
}

func validateNestedExtensions(list protoreflect.MessageDescriptors) error {
	for i := range list.Len() {
		m := list.Get(i)
		if err := validateExtensions(m.Extensions()); err != nil {
			return err
		}
		if err := validateNestedExtensions(m.Messages()); err != nil {
			return err
		}
	}
	return nil
}

func validateExtensions(list protoreflect.ExtensionDescriptors) error {
	seen := map[protoreflect.FullName]bool{}
	for i := range list.Len() {
		d := list.Get(i)
		if err := checkOptionVersion(d.ParentFile().Path(), d); err != nil {
			return err
		}
		if slot := validationSlot(d.ContainingMessage().FullName(), d.Number()); slot != nil {
			if d.FullName() != slot.name || d.Kind() != protoreflect.MessageKind ||
				d.Message().FullName() != slot.rules || d.Cardinality() != protoreflect.Optional {
				return fmt.Errorf("%s: expected %s (%s) on %s at tag %d, got %s", d.ParentFile().Path(), slot.name, slot.rules, slot.owner, slot.number, d.FullName())
			}
			if err := runtimeRetention(d); err != nil {
				return err
			}
			continue
		}
		slot := reservedTag(d.ContainingMessage().FullName(), d.Number())
		if slot != nil && slot.FullName() != d.FullName() {
			return fmt.Errorf("%s: extension %s conflicts with %s at tag %d", d.ParentFile().Path(), d.FullName(), slot.FullName(), d.Number())
		}
		if !boundOption(d) {
			continue
		}
		if slot == nil {
			return fmt.Errorf("%s: incompatible extension %s on %s at tag %d, check sf schema version", d.ParentFile().Path(), d.FullName(), d.ContainingMessage().FullName(), d.Number())
		}
		if err := compatibleField(d, slot, seen); err != nil {
			return err
		}
	}
	return nil
}

func oneofName(f protoreflect.FieldDescriptor) protoreflect.FullName {
	if o := f.ContainingOneof(); o != nil {
		return o.FullName()
	}
	return ""
}

// Walk only types reachable from the consumed extensions. Checking names and
// numbers together also catches a permutation of equally typed fields.
func compatibleField(got, want protoreflect.FieldDescriptor, seen map[protoreflect.FullName]bool) error {
	if want == nil || got.Number() != want.Number() || got.Kind() != want.Kind() ||
		got.Cardinality() != want.Cardinality() || got.IsMap() != want.IsMap() ||
		got.HasPresence() != want.HasPresence() || oneofName(got) != oneofName(want) {
		return fmt.Errorf("%s: incompatible field %s at tag %d, check sf schema version", got.ParentFile().Path(), got.FullName(), got.Number())
	}
	if err := runtimeRetention(got); err != nil {
		return err
	}
	if (got.HasDefault() || want.HasDefault()) && !got.Default().Equal(want.Default()) {
		return fmt.Errorf("%s: incompatible default for %s, check sf schema version", got.ParentFile().Path(), got.FullName())
	}
	if msg := got.Message(); msg != nil {
		if msg.FullName() != want.Message().FullName() {
			return fmt.Errorf("%s: expected message %s, got %s", got.FullName(), want.Message().FullName(), msg.FullName())
		}
		if seen[msg.FullName()] {
			return nil
		}
		seen[msg.FullName()] = true
		for i := range msg.Fields().Len() {
			f := msg.Fields().Get(i)
			if err := compatibleField(f, want.Message().Fields().ByName(f.Name()), seen); err != nil {
				return err
			}
		}
	}
	if enum := got.Enum(); enum != nil {
		if enum.FullName() != want.Enum().FullName() {
			return fmt.Errorf("%s: expected enum %s, got %s", got.FullName(), want.Enum().FullName(), enum.FullName())
		}
		for i := range enum.Values().Len() {
			v := enum.Values().Get(i)
			if expected := want.Enum().Values().ByName(v.Name()); expected == nil || v.Number() != expected.Number() {
				return fmt.Errorf("%s: incompatible enum value %s = %d", got.FullName(), v.FullName(), v.Number())
			}
		}
	}
	return nil
}

// protoc strips source-retained values before a generator reads ProtoFile.
// Losing e.g. policy.auth would silently make an RPC public.
func runtimeRetention(got protoreflect.FieldDescriptor) error {
	opts, _ := got.Options().(*descriptorpb.FieldOptions)
	switch opts.GetRetention() {
	case descriptorpb.FieldOptions_RETENTION_UNKNOWN, descriptorpb.FieldOptions_RETENTION_RUNTIME:
		return nil
	default:
		return fmt.Errorf("%s: incompatible retention %s for %s, runtime retention required", got.ParentFile().Path(), opts.GetRetention(), got.FullName())
	}
}
