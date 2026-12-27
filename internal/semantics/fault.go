package semantics

import (
	"cmp"
	"slices"
	"strings"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Fault identifies a top-level application enum value and its portable
// error contract. Reason preserves Protobuf's first-name rule for aliases.
type Fault struct {
	Enum       string `json:"enum"`
	Name       string `json:"name"`
	Reason     string `json:"reason"`
	Number     int32  `json:"number"`
	Status     uint32 `json:"status"`
	GRPCCode   uint32 `json:"grpcCode"`
	Message    string `json:"message"`
	I18nKey    string `json:"i18nKey"`
	Retryable  bool   `json:"retryable"`
	FaultClass int32  `json:"faultClass"`
}

// Response is the result of invoking the linked default error constructor
// through the public transport adapter. Empty header values mean absent.
type Response struct {
	Enum, Name                                      string
	Code                                            uint32
	Message, Reason, I18nKey, Retryable, FaultClass string
}

// HasBrowserRoute identifies the local, non-upload methods that can exercise
// the generated Connect adapter. Internal worker-only projects have none.
func (s *Source) HasBrowserRoute() bool {
	for _, c := range s.Cells {
		if !c.LocalFile || c.Internal || c.Language != s.Target {
			continue
		}
		for _, method := range c.Descriptor.GetMethod() {
			if !method.GetClientStreaming() {
				return true
			}
		}
	}
	return false
}

// FaultDecl keeps the two metadata layers and both Kratos codes separate.
// Lean resolves precedence, enum aliases and the RPC status independently.
type FaultDecl struct {
	Enum, Name              string
	Number                  int32
	Code, Default, Inferred uint32
	V1                      *v1.ErrorOptions
	V2                      *v2.ErrorContractOptions
}

func (s *Source) Faults() []FaultDecl {
	var rows []FaultDecl
	for _, file := range s.Descriptors.GetFile() {
		if !s.Files[file.GetName()] {
			continue
		}
		for i, enum := range file.EnumType {
			base, _ := proto.GetExtension(enum.Options, kerrors.E_DefaultCode).(int32)
			full := strings.TrimPrefix(file.GetPackage()+"."+enum.GetName(), ".")
			for j, v := range enum.Value {
				name := v.GetName()
				if v.GetNumber() == 0 || strings.HasSuffix(name, "_UNSPECIFIED") {
					continue
				}
				value, _ := proto.GetExtension(v.Options, kerrors.E_Code).(int32)
				legacy, _ := proto.GetExtension(v.Options, v1.E_Error).(*v1.ErrorOptions)
				now, _ := proto.GetExtension(v.Options, v2.E_ErrorContract).(*v2.ErrorContractOptions)
				if base == 0 && value == 0 && legacy == nil && now == nil {
					continue
				}
				rows = append(rows, FaultDecl{
					Enum: full, Name: name, Number: v.GetNumber(), Code: uint32(value), Default: uint32(base), V1: legacy, V2: now,
					Inferred: sfopts.LegacyErrorStatus(name, enumComment(file, i, j)),
				})
			}
		}
	}
	slices.SortFunc(rows, func(a, b FaultDecl) int {
		return cmp.Or(cmp.Compare(a.Enum, b.Enum), cmp.Compare(a.Name, b.Name))
	})
	return rows
}

func enumComment(f *descriptorpb.FileDescriptorProto, e, v int) string {
	for _, loc := range f.GetSourceCodeInfo().GetLocation() {
		if p := loc.Path; len(p) == 4 && p[0] == 5 && int(p[1]) == e && p[2] == 2 && int(p[3]) == v {
			return loc.GetLeadingComments()
		}
	}
	return ""
}
