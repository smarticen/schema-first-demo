package sfopts

import (
	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"buf.build/go/protovalidate"
	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Bounds retains explicit zeroes. String lengths count Unicode code points,
// independently of limits on the encoded bytes.
type Bounds struct {
	Exact, Min, Max *uint64
}

func (b Bounds) Range() (min, max *uint64) {
	if b.Exact != nil {
		return b.Exact, b.Exact
	}
	return b.Min, b.Max
}

// FieldFacts is the public subset of field metadata used by generators.
// Required describes a complete message. It does not select update-mask paths
// or make a field editable. In particular a required optional scalar can carry
// an explicit zero, whereas AIP REQUIRED also disallows zero.
type FieldFacts struct {
	JSONName                                      string
	HasPresence, Required, NonZero                bool
	Immutable, OutputOnly                         bool
	StringLength, StringBytes, BytesLength, Items Bounds
	UniqueItems, IgnoreZero                       bool
	skipNestedValidation                          bool
}

func InspectField(fd protoreflect.FieldDescriptor) FieldFacts {
	return FieldFacts{}.Child(fd)
}

// Child projects a nested argument in its containing field's validation
// context. IGNORE_ALWAYS suppresses Protovalidate, including nested messages,
// but never removes Protobuf or AIP requirements.
func (parent FieldFacts) Child(fd protoreflect.FieldDescriptor) FieldFacts {
	aip := fieldbehavior.Has(fd, annotations.FieldBehavior_REQUIRED)
	opts, _ := GetFieldContractOptions(fd)
	f := FieldFacts{
		JSONName: fd.JSONName(), HasPresence: fd.HasPresence(),
		Required: aip || fd.Cardinality() == protoreflect.Required, NonZero: aip,
		Immutable:  opts.GetImmutable() || fieldbehavior.Has(fd, annotations.FieldBehavior_IMMUTABLE),
		OutputOnly: fieldbehavior.Has(fd, annotations.FieldBehavior_OUTPUT_ONLY),
	}
	// Resolve dynamic or opaque extension values in descriptor sets too.
	// Rule compilation and diagnostics remain the validator's responsibility.
	rules, _ := protovalidate.ResolveFieldRules(fd)
	if parent.skipNestedValidation || rules.GetIgnore() == validate.Ignore_IGNORE_ALWAYS {
		f.skipNestedValidation = true
		return f
	}
	f.Required = f.Required || rules.GetRequired()
	f.NonZero = aip || f.Required && !f.HasPresence
	f.IgnoreZero = rules.GetIgnore() == validate.Ignore_IGNORE_IF_ZERO_VALUE
	f.skipNestedValidation = rules.GetRepeated().GetItems().GetIgnore() == validate.Ignore_IGNORE_ALWAYS ||
		rules.GetMap().GetValues().GetIgnore() == validate.Ignore_IGNORE_ALWAYS
	bound := func(has bool, n uint64) *uint64 {
		if !has {
			return nil
		}
		return &n
	}
	if r := rules.GetString(); r != nil {
		f.StringLength = Bounds{bound(r.HasLen(), r.GetLen()), bound(r.HasMinLen(), r.GetMinLen()), bound(r.HasMaxLen(), r.GetMaxLen())}
		f.StringBytes = Bounds{bound(r.HasLenBytes(), r.GetLenBytes()), bound(r.HasMinBytes(), r.GetMinBytes()), bound(r.HasMaxBytes(), r.GetMaxBytes())}
	}
	if r := rules.GetBytes(); r != nil {
		f.BytesLength = Bounds{bound(r.HasLen(), r.GetLen()), bound(r.HasMinLen(), r.GetMinLen()), bound(r.HasMaxLen(), r.GetMaxLen())}
	}
	if r := rules.GetRepeated(); r != nil {
		f.Items = Bounds{Min: bound(r.HasMinItems(), r.GetMinItems()), Max: bound(r.HasMaxItems(), r.GetMaxItems())}
		f.UniqueItems = r.GetUnique()
	}
	return f
}
