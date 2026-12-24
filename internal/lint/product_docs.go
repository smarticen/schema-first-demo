package lint

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// ProductDocRefs captures Protobuf symbol references declared inside docs/site.yaml
// so `sf lint` can prevent product documentation from drifting away from the schema.
type ProductDocRefs struct {
	ModuleServices map[string][]string
	WorkflowRPCs   map[string][]string
	WorkflowEvents map[string][]string
}

// CheckProductDocRefs verifies that services, RPCs, and events referenced in docs/site.yaml
// exist in the compiled Protobuf FileDescriptorSet.
func CheckProductDocRefs(fds *descriptorpb.FileDescriptorSet, refs ProductDocRefs) ([]TopologyViolation, error) {
	files, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, fmt.Errorf("build proto file registry: %w", err)
	}
	services := map[string]bool{}
	methods := map[string]bool{}
	messages := map[string]bool{}

	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		collectMessages(fd.Messages(), messages)
		pkg := string(fd.Package())
		if strings.HasPrefix(pkg, "google.") || strings.HasPrefix(pkg, "buf.") || strings.HasPrefix(pkg, "sf.") {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			svc := fd.Services().Get(i)
			svcFull := string(svc.FullName())
			services[svcFull] = true
			for j := 0; j < svc.Methods().Len(); j++ {
				m := svc.Methods().Get(j)
				methods[svcFull+"."+string(m.Name())] = true
			}
		}
		return true
	})

	var violations []TopologyViolation
	for mod, svcs := range refs.ModuleServices {
		for _, svc := range svcs {
			if !services[svc] {
				violations = append(violations, TopologyViolation{
					Code:    "DOC_UNKNOWN_SERVICE",
					Service: mod,
					Message: fmt.Sprintf("docs/site.yaml module %q references unknown service %q", mod, svc),
				})
			}
		}
	}
	for wf, rpcs := range refs.WorkflowRPCs {
		for _, rpc := range rpcs {
			if rpc == "" {
				continue
			}
			if !methods[rpc] {
				violations = append(violations, TopologyViolation{
					Code:    "DOC_UNKNOWN_RPC",
					Service: wf,
					Message: fmt.Sprintf("docs/site.yaml workflow %q references unknown rpc %q", wf, rpc),
				})
			}
		}
	}
	for wf, evs := range refs.WorkflowEvents {
		for _, ev := range evs {
			if ev == "" {
				continue
			}
			if !messages[ev] {
				violations = append(violations, TopologyViolation{
					Code:    "DOC_UNKNOWN_EVENT",
					Service: wf,
					Message: fmt.Sprintf("docs/site.yaml workflow %q references unknown event %q", wf, ev),
				})
			}
		}
	}
	return violations, nil
}
