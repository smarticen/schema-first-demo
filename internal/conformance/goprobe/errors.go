package goprobe

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"strconv"
	"strings"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

type errorStatus struct {
	Code            uint32
	Reason, Message string
	Metadata        map[string]string
}

type errorHelper struct {
	Import, Name, Alias  string
	Enum, Value          string
	Number               int32
	Official, HasDefault bool
	Want                 errorStatus
}

type compiledError struct {
	Enum, Name, Reason string
	Number             int32
	GRPCCode           *uint32
	Custom, Default    *errorStatus
	Response           *semantics.Response
	ConnectDetails     int
	Matches            bool
}

func sentinel(number int32, name string) bool {
	return number == 0 || strings.HasSuffix(name, "_UNSPECIFIED")
}

// Both plugins emit helpers only for top-level enums. Read the original
// extensions independently of the model and plugin. Never discover helpers
// by calling arbitrary functions with Error*/Is* names in the user's package.
func errorHelpers(module string, fds *descriptorpb.FileDescriptorSet, inputs map[string]bool) []errorHelper {
	var helpers []errorHelper
	for _, f := range fds.GetFile() {
		if !inputs[f.GetName()] {
			continue
		}
		for i, enum := range f.GetEnumType() {
			defaultCode, _ := proto.GetExtension(enum.GetOptions(), kerrors.E_DefaultCode).(int32)
			// Protobuf String() uses the first name for aliased values.
			canonical := map[int32]string{}
			for j, v := range enum.Value {
				name := v.GetName()
				reason := cmp.Or(canonical[v.GetNumber()], name)
				canonical[v.GetNumber()] = reason
				opts := v.GetOptions()
				code, _ := proto.GetExtension(opts, kerrors.E_Code).(int32)
				code = cmp.Or(code, defaultCode)
				old, _ := proto.GetExtension(opts, v1.E_Error).(*v1.ErrorOptions)
				now, _ := proto.GetExtension(opts, v2.E_ErrorContract).(*v2.ErrorContractOptions)
				// Kratos also emits a constructor for a zero value with an
				// official code. SF omits metadata for sentinel values.
				if sentinel(v.GetNumber(), name) {
					old, now = nil, nil
				}
				if code == 0 && old == nil && now == nil {
					continue
				}
				want := errorStatus{Reason: reason, Message: cmp.Or(now.GetMessage(), old.GetMessage()), Metadata: map[string]string{}}
				if key := cmp.Or(now.GetI18NKey(), old.GetI18NKey()); key != "" {
					want.Metadata["i18n_key"] = key
				}
				if now.GetRetryable() || old.GetRetryable() {
					want.Metadata["retryable"] = "true"
				}
				if class := now.GetFaultClass(); class != 0 {
					want.Metadata["fault_class"] = strconv.FormatInt(int64(class), 10)
				}
				want.Code = cmp.Or(uint32(code), now.GetStatusCode(), old.GetHttpStatus())
				if want.Code == 0 {
					want.Code = codegen.LegacyErrorStatus(name, leadingComment(f, i, j))
				}
				helpers = append(helpers, errorHelper{
					Import: path.Join(module, "api", path.Dir(f.GetName())), Name: codegen.KratosReasonName(name),
					Enum: strings.TrimPrefix(f.GetPackage()+"."+enum.GetName(), "."), Value: name, Number: v.GetNumber(),
					Official: code > 0, HasDefault: !sentinel(v.GetNumber(), name), Want: want,
				})
			}
		}
	}
	return helpers
}

func leadingComment(f *descriptorpb.FileDescriptorProto, enum, value int) string {
	for _, loc := range f.GetSourceCodeInfo().GetLocation() {
		// FileDescriptorProto.enum_type[index].value[index]
		if p := loc.Path; len(p) == 4 && p[0] == 5 && int(p[1]) == enum && p[2] == 2 && int(p[3]) == value {
			return loc.GetLeadingComments()
		}
	}
	return ""
}

func checkErrors(helpers []errorHelper, seen []compiledError) ([]semantics.Fault, error) {
	if len(seen) != len(helpers) {
		return nil, fmt.Errorf("expected %d Go error helpers, observed %d", len(helpers), len(seen))
	}
	var faults []semantics.Fault
	for i, h := range helpers {
		got := seen[i]
		if got.Enum != h.Enum || got.Name != h.Value || got.Number != h.Number || got.Reason != h.Want.Reason {
			return nil, fmt.Errorf("%s.Error%s: expected %s.%s=%d (%s), observed %s.%s=%d (%s)", h.Import, h.Name,
				h.Enum, h.Value, h.Number, h.Want.Reason, got.Enum, got.Name, got.Number, got.Reason)
		}
		custom := h.Want
		custom.Message = "quota 95% % 7"
		if h.Official {
			custom.Metadata = nil
		}
		if !custom.equal(got.Custom) {
			return nil, fmt.Errorf("%s.Error%s: expected %+v, observed %+v", h.Import, h.Name, custom, got.Custom)
		}
		if got.GRPCCode == nil {
			return nil, fmt.Errorf("%s.Error%s: missing GRPCStatus code", h.Import, h.Name)
		}
		if got.ConnectDetails != 0 {
			return nil, fmt.Errorf("%s.Error%s: unexpected Connect error details", h.Import, h.Name)
		}
		if h.HasDefault != (got.Default != nil) || h.HasDefault && !h.Want.equal(got.Default) {
			return nil, fmt.Errorf("%s.DefaultError%s: expected %+v, observed %+v", h.Import, h.Name, h.Want, got.Default)
		}
		if !got.Matches {
			return nil, fmt.Errorf("%s.Is%s: failed to match by code and reason", h.Import, h.Name)
		}
		if sentinel(got.Number, got.Name) {
			continue
		}
		// Report only values returned by the linked enum and constructors.
		// The formatting challenge above is never a default message.
		fault := semantics.Fault{Enum: got.Enum, Name: got.Name, Reason: got.Reason, Number: got.Number,
			Status: got.Custom.Code, GRPCCode: *got.GRPCCode}
		metadata := got.Custom.Metadata
		if got.Default != nil {
			fault.Message, metadata = got.Default.Message, got.Default.Metadata
		}
		fault.I18nKey = metadata["i18n_key"]
		fault.Retryable = metadata["retryable"] == "true"
		if raw, ok := metadata["fault_class"]; ok {
			class, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("%s.Error%s: invalid fault_class: %w", h.Import, h.Name, err)
			}
			fault.FaultClass = int32(class)
		}
		faults = append(faults, fault)
	}
	return faults, nil
}

func (s errorStatus) equal(got *errorStatus) bool {
	return got != nil && s.Code == got.Code && s.Reason == got.Reason && s.Message == got.Message && maps.Equal(s.Metadata, got.Metadata)
}
