package lint

import (
	"fmt"
	"sort"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// TopologyViolation describes one invalid service/module dependency, boundary, or event reference.
type TopologyViolation struct {
	Code    string
	Service string
	Message string
}

func (v TopologyViolation) String() string {
	return fmt.Sprintf("[%s] %s: %s", v.Code, v.Service, v.Message)
}

type topoSvc struct {
	fullName string
	internal bool
	deps     []string
	consumes []string
	emits    []string
	hasHTTP  bool
}

// CheckTopology validates service/module dependencies, cycles, internal module boundaries,
// db:<table> references (when dbTables != nil), and emits_events/consumes_events message references.
func CheckTopology(fds *descriptorpb.FileDescriptorSet, dbTables map[string]bool) ([]TopologyViolation, error) {
	files, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, fmt.Errorf("build proto file registry: %w", err)
	}

	messages := map[string]bool{}
	services := map[string]*topoSvc{}

	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		collectMessages(fd.Messages(), messages)
		pkg := string(fd.Package())
		if strings.HasPrefix(pkg, "google.") || strings.HasPrefix(pkg, "buf.") || strings.HasPrefix(pkg, "sf.") {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			svc := fd.Services().Get(i)
			full := string(svc.FullName())
			ts := &topoSvc{fullName: full}
			if so, ok := sfopts.GetServiceOptions(svc); ok {
				ts.internal = so.Internal
				ts.deps = append([]string(nil), so.DependsOn...)
				ts.consumes = append([]string(nil), so.ConsumesEvents...)
			}
			for j := 0; j < svc.Methods().Len(); j++ {
				m := svc.Methods().Get(j)
				if _, ok := sfopts.GetHTTPRule(m); ok {
					ts.hasHTTP = true
				}
				if mo, ok := sfopts.GetMethodOptions(m); ok {
					ts.emits = append(ts.emits, mo.EmitsEvents...)
				}
			}
			services[full] = ts
		}
		return true
	})

	var names []string
	for n := range services {
		names = append(names, n)
	}
	sort.Strings(names)

	var violations []TopologyViolation
	edges := map[string][]string{}

	for _, name := range names {
		ts := services[name]
		if ts.internal && ts.hasHTTP {
			violations = append(violations, TopologyViolation{
				Code:    "INTERNAL_HTTP_BINDING",
				Service: name,
				Message: "internal module must not declare google.api.http bindings",
			})
		}
		for _, dep := range ts.deps {
			switch {
			case strings.HasPrefix(dep, "db:"):
				if dbTables != nil {
					tbl := strings.TrimPrefix(dep, "db:")
					if !dbTables[tbl] {
						violations = append(violations, TopologyViolation{
							Code:    "UNKNOWN_DB_DEP",
							Service: name,
							Message: fmt.Sprintf("depends_on %q, table %q not found in internal/data/sql/migrations", dep, tbl),
						})
					}
				}
			case strings.HasPrefix(dep, "cache:"), strings.HasPrefix(dep, "mq:"), strings.HasPrefix(dep, "ext:"):
				// External store/system reference; valid for topology modeling.
			default:
				target, ok := services[dep]
				if !ok {
					violations = append(violations, TopologyViolation{
						Code:    "UNKNOWN_SERVICE_DEP",
						Service: name,
						Message: fmt.Sprintf("depends_on %q, service/module not declared in api/", dep),
					})
					continue
				}
				if ts.internal && !target.internal {
					violations = append(violations, TopologyViolation{
						Code:    "INTERNAL_DEP_ON_PUBLIC",
						Service: name,
						Message: fmt.Sprintf("internal module cannot depend on public service %q", dep),
					})
				}
				edges[name] = append(edges[name], dep)
			}
		}
		for _, ev := range ts.emits {
			if !messages[ev] {
				violations = append(violations, TopologyViolation{
					Code:    "UNKNOWN_EVENT",
					Service: name,
					Message: fmt.Sprintf("emits_events references unknown message %q", ev),
				})
			}
		}
		for _, ev := range ts.consumes {
			if !messages[ev] {
				violations = append(violations, TopologyViolation{
					Code:    "UNKNOWN_EVENT",
					Service: name,
					Message: fmt.Sprintf("consumes_events references unknown message %q", ev),
				})
			}
		}
	}

	// Detect dependency cycles via DFS
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := map[string]int{}
	reportedCycles := map[string]bool{}
	var dfs func(cur string, stack []string)
	dfs = func(cur string, stack []string) {
		state[cur] = visiting
		stack = append(stack, cur)
		deps := edges[cur]
		sort.Strings(deps)
		for _, nxt := range deps {
			switch state[nxt] {
			case unvisited:
				dfs(nxt, stack)
			case visiting:
				idx := 0
				for i, s := range stack {
					if s == nxt {
						idx = i
						break
					}
				}
				cycle := strings.Join(append(append([]string(nil), stack[idx:]...), nxt), " -> ")
				if !reportedCycles[cycle] {
					reportedCycles[cycle] = true
					violations = append(violations, TopologyViolation{
						Code:    "DEPENDENCY_CYCLE",
						Service: cur,
						Message: fmt.Sprintf("circular dependency detected: %s", cycle),
					})
				}
			}
		}
		state[cur] = visited
	}
	for _, name := range names {
		if state[name] == unvisited {
			dfs(name, nil)
		}
	}

	return violations, nil
}

func collectMessages(msgs protoreflect.MessageDescriptors, out map[string]bool) {
	for i := 0; i < msgs.Len(); i++ {
		m := msgs.Get(i)
		out[string(m.FullName())] = true
		collectMessages(m.Messages(), out)
	}
}
