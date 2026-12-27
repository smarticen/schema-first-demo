package archir

import (
	"fmt"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func hasExplicitOneof(m protoreflect.MessageDescriptor) bool {
	for i := range m.Oneofs().Len() {
		if !m.Oneofs().Get(i).IsSynthetic() {
			return true
		}
	}
	return false
}

// Both ordinary fields and extensions can carry field_contract.
type fieldList interface {
	Len() int
	Get(int) protoreflect.FieldDescriptor
}

// These field and error annotations are not retained on the topology graph.
// Check them at descriptor projection, including nested declarations.
func checkContracts(enums protoreflect.EnumDescriptors, fields ...fieldList) error {
	for _, list := range fields {
		for i := range list.Len() {
			f := list.Get(i)
			if c, ok := sfopts.GetFieldContractOptions(f); ok {
				if _, known := v2.CrdtJoinSemantics_name[int32(c.CrdtJoin)]; !known {
					return fmt.Errorf("%s: unknown crdt_join %d", f.FullName(), c.CrdtJoin)
				}
			}
		}
	}
	for i := range enums.Len() {
		enum := enums.Get(i)
		for j := range enum.Values().Len() {
			value := enum.Values().Get(j)
			if c, ok := sfopts.GetErrorContractOptions(value); ok {
				if _, known := v2.FaultClass_name[int32(c.FaultClass)]; !known {
					return fmt.Errorf("%s: unknown fault_class %d", value.FullName(), c.FaultClass)
				}
			}
			// Preserve Kratos precedence and SF's omitted-status inference.
			opts, _ := sfopts.EffectiveErrorOptions(value)
			if status := opts.GetHttpStatus(); status != 0 && (status < 400 || status >= 600) {
				if _, official := sfopts.OfficialErrorStatus(enum, value); !official {
					return fmt.Errorf("%s: invalid error status %d, expected 400..599", value.FullName(), status)
				}
			}
		}
	}
	return nil
}
