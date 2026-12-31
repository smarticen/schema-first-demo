package sfopts

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protopath"
	"google.golang.org/protobuf/reflect/protorange"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// ValidateLocalOptions checks one generation target after ValidateSchemas.
// Buf can invoke the errors and policy plugins per directory, so cross-file
// service dependencies and deployment topology belong to the graph checker.
func ValidateLocalOptions(file protoreflect.FileDescriptor) error {
	for i := range file.Services().Len() {
		methods := file.Services().Get(i).Methods()
		for j := range methods.Len() {
			if err := ValidateMethodPolicy(methods.Get(j)); err != nil {
				return err
			}
		}
	}
	if err := validateErrorStatuses(file.Enums(), file.Messages()); err != nil {
		return err
	}

	// Open proto3 enums retain unknown numbers as ordinary field values.
	// The unknown-wire-data check in ValidateSchemas cannot see them.
	fd := protodesc.ToFileDescriptorProto(file)
	fd.SourceCodeInfo = nil
	return protorange.Range(fd.ProtoReflect(), func(path protopath.Values) error {
		last := path.Index(-1)
		f := last.Step.FieldDescriptor()
		if f == nil || f.Enum() == nil || !modelPackage(f.ContainingMessage().ParentFile().Package()) {
			return nil
		}
		check := func(n protoreflect.EnumNumber) error {
			if f.Enum().Values().ByNumber(n) == nil {
				return fmt.Errorf("%s: unknown %s value %d for %s at %s", file.Path(), f.Enum().Name(), n, f.FullName(), path.Path)
			}
			return nil
		}
		if !f.IsList() {
			return check(last.Value.Enum())
		}
		values := last.Value.List()
		for i := range values.Len() {
			if err := check(values.Get(i).Enum()); err != nil {
				return err
			}
		}
		return nil
	})
}

func validateErrorStatuses(enums protoreflect.EnumDescriptors, children protoreflect.MessageDescriptors) error {
	for i := range enums.Len() {
		e := enums.Get(i)
		for j := range e.Values().Len() {
			v := e.Values().Get(j)
			if err := ValidateErrorStatus(e, v); err != nil {
				return err
			}
		}
	}
	for i := range children.Len() {
		m := children.Get(i)
		if err := validateErrorStatuses(m.Enums(), m.Messages()); err != nil {
			return err
		}
	}
	return nil
}

// ValidateErrorStatus checks the status that the generator will use.
func ValidateErrorStatus(e protoreflect.EnumDescriptor, v protoreflect.EnumValueDescriptor) error {
	if status, ok := EffectiveErrorStatus(e, v); ok && (status < 400 || status >= 600) {
		return fmt.Errorf("%s: invalid error status %d, expected 400..599", v.FullName(), status)
	}
	return nil
}
