package lint

import (
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// CheckExplicitAuth requires an explicit access decision on every external RPC.
// This is opt-in so unannotated services retain their existing access behavior.
func CheckExplicitAuth(fds *descriptorpb.FileDescriptorSet, fallback v2.TargetLanguage) ([]TopologyViolation, error) {
	return CheckExplicitAuthInFiles(fds, fallback, nil)
}

// CheckExplicitAuthInFiles checks application sources selected by import path.
// A descriptor set has no FileToGenerate list. Keep all imports for resolving
// types and deployments, including files outside the application's API roots.
func CheckExplicitAuthInFiles(fds *descriptorpb.FileDescriptorSet, fallback v2.TargetLanguage, include func(string) bool) ([]TopologyViolation, error) {
	registry, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, fmt.Errorf("build proto file registry: %w", err)
	}
	var files []protoreflect.FileDescriptor
	registry.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		files = append(files, fd)
		return true
	})
	arch, err := archir.BuildFromFilesForInputs(files, fallback, include)
	if err != nil {
		return nil, err
	}
	var violations []TopologyViolation
	for _, fd := range files {
		if fd.Services().Len() == 0 || (include != nil && !include(fd.Path())) {
			continue
		}
		for i := range fd.Services().Len() {
			svc := fd.Services().Get(i)
			if cell := arch.CellByFullName[string(svc.FullName())]; cell == nil || cell.Internal {
				continue
			}
			for j := range svc.Methods().Len() {
				method := svc.Methods().Get(j)
				port, _ := sfopts.GetPortOptions(method)
				if port.GetPolicy().GetAuth() == nil {
					violations = append(violations, TopologyViolation{
						Code:    "MISSING_EXPLICIT_AUTH",
						Service: string(method.FullName()),
						Message: "declare auth: {} for authenticated access, specify roles or permissions, or use auth: { public: true } for public access",
					})
				}
			}
		}
	}
	slices.SortFunc(violations, func(a, b TopologyViolation) int { return strings.Compare(a.Service, b.Service) })
	return violations, nil
}
