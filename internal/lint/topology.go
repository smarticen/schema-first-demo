package lint

import (
	"fmt"
	"sort"
	"strings"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// TopologyViolation describes one invalid service/module dependency, boundary, event,
// or SF-Core (sf.arch.v2) architectural invariant violation.
type TopologyViolation struct {
	Code    string
	Service string
	Message string
}

func (v TopologyViolation) String() string {
	return fmt.Sprintf("[%s] %s: %s", v.Code, v.Service, v.Message)
}

// CheckTopology validates service/module dependencies, cycles, internal module boundaries,
// db:<table> references (when dbTables != nil), emits_events/consumes_events message references,
// and SF-Core invariants proven in formal/lean/SfCore/:
//   - DEPENDENCY_CYCLE applies ONLY to SYNC_RPC edges (acyclic_sync_no_deadlock_cycle);
//     cyclic ASYNC_MESSAGE / FEEDBACK / PUBSUB / STREAM graphs are explicitly allowed.
//   - Bounded ring buffers must have power-of-two capacity >= 2 (ring_buffer_capacity_safe).
//   - MOVE_COMPUTE_TO_DATA / ZERO_COPY_SHARED_MEM channels must keep matching locality zones
//     when both endpoint cells declare zones (compute_near_data_zero_shuffle).
//   - Explicit channel endpoints, message types, supervisor refs, and sharded/CRDT cell contracts.
func CheckTopology(fds *descriptorpb.FileDescriptorSet, dbTables map[string]bool) ([]TopologyViolation, error) {
	return CheckTopologyWithLanguage(fds, dbTables, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
}

// CheckTopologyWithLanguage resolves unspecified languages consistently with
// the selected project target before checking deployment boundaries.
func CheckTopologyWithLanguage(fds *descriptorpb.FileDescriptorSet, dbTables map[string]bool, fallback sfarchv2.TargetLanguage) ([]TopologyViolation, error) {
	arch, err := archir.BuildWithLanguage(fds, fallback)
	if err != nil {
		return nil, err
	}

	return CheckArchitecture(arch, dbTables), nil
}

// CheckArchitecture validates the same resolved model used for generation.
func CheckArchitecture(arch *archir.Architecture, dbTables map[string]bool) []TopologyViolation {
	violations := checkTopologyIdentifiers(arch)
	supervisors := map[string][]string{}
	for _, c := range arch.Cells {
		violations = append(violations, checkCell(arch, c, dbTables)...)
		if parent := c.Supervision.SupervisorCell; parent != "" {
			supervisors[c.FullName] = []string{parent}
		}
	}

	syncEdges := map[string][]string{}
	bindings := map[[2]string]*archir.Channel{}
	for _, ch := range arch.Channels {
		violations = append(violations, checkChannel(arch, ch)...)
		if !arch.IsSyncEdge(ch) {
			continue
		}
		// Wire resolves one dependency per service pair. A local channel
		// alongside an explicitly remote channel would inject a local usecase.
		key := [2]string{ch.Src.Cell, ch.Dst.Cell}
		if prev := bindings[key]; prev != nil {
			if prev.InProcess() != ch.InProcess() {
				violations = append(violations, TopologyViolation{"CONFLICTING_RPC_BINDING", ch.ID,
					fmt.Sprintf("channels %q and %q mix local and remote calls from %s to %s", prev.ID, ch.ID, key[0], key[1])})
			}
			continue
		}
		bindings[key] = ch
		syncEdges[key[0]] = append(syncEdges[key[0]], key[1])
	}

	violations = append(violations, detectCycles(arch, syncEdges, "DEPENDENCY_CYCLE", "SYNC_RPC dependency")...)
	violations = append(violations, detectCycles(arch, supervisors, "SUPERVISION_CYCLE", "supervisor hierarchy")...)
	return violations
}

func checkCell(arch *archir.Architecture, c *archir.Cell, dbTables map[string]bool) []TopologyViolation {
	var vs []TopologyViolation
	if c.Internal && c.HasHTTP {
		vs = append(vs, TopologyViolation{
			Code:    "INTERNAL_HTTP_BINDING",
			Service: c.FullName,
			Message: "internal module must not declare google.api.http bindings",
		})
	}
	for _, dep := range c.DependsOn {
		switch {
		case strings.HasPrefix(dep, "db:"):
			tbl := strings.TrimPrefix(dep, "db:")
			if strings.TrimSpace(tbl) == "" || (dbTables != nil && !dbTables[tbl]) {
				vs = append(vs, TopologyViolation{
					Code:    "UNKNOWN_DB_DEP",
					Service: c.FullName,
					Message: fmt.Sprintf("depends_on %q, table %q not found in internal/data/sql/migrations", dep, tbl),
				})
			}
		case strings.HasPrefix(dep, "cache:"), strings.HasPrefix(dep, "mq:"), strings.HasPrefix(dep, "ext:"),
			strings.HasPrefix(dep, "log:"), strings.HasPrefix(dep, "kv:"):
			if _, name, _ := strings.Cut(dep, ":"); strings.TrimSpace(name) == "" {
				vs = append(vs, TopologyViolation{"INVALID_STORE_DEP", c.FullName, fmt.Sprintf("empty store reference %q", dep)})
			}
		default:
			target, ok := arch.CellByFullName[dep]
			if !ok {
				vs = append(vs, TopologyViolation{
					Code:    "UNKNOWN_SERVICE_DEP",
					Service: c.FullName,
					Message: fmt.Sprintf("depends_on %q, service/module not declared in api/", dep),
				})
				continue
			}
			if c.Internal && !target.Internal {
				vs = append(vs, TopologyViolation{
					Code:    "INTERNAL_DEP_ON_PUBLIC",
					Service: c.FullName,
					Message: fmt.Sprintf("internal module cannot depend on public service %q", dep),
				})
			}
		}
	}
	for _, ev := range c.EmitsEvents {
		if !arch.AllMessages[ev] {
			vs = append(vs, TopologyViolation{
				Code:    "UNKNOWN_EVENT",
				Service: c.FullName,
				Message: fmt.Sprintf("emits_events references unknown message %q", ev),
			})
		}
	}
	for _, ev := range c.ConsumesEvents {
		if !arch.AllMessages[ev] {
			vs = append(vs, TopologyViolation{
				Code:    "UNKNOWN_EVENT",
				Service: c.FullName,
				Message: fmt.Sprintf("consumes_events references unknown message %q", ev),
			})
		}
	}
	if c.Supervision.SupervisorCell != "" {
		if _, ok := arch.CellByFullName[c.Supervision.SupervisorCell]; !ok {
			vs = append(vs, TopologyViolation{
				Code:    "UNKNOWN_SUPERVISOR",
				Service: c.FullName,
				Message: fmt.Sprintf("supervisor_cell %q not declared", c.Supervision.SupervisorCell),
			})
		}
	}
	vs = append(vs, checkCellContract(arch, c)...)
	vs = append(vs, checkPorts(arch, c)...)
	if c.Concurrency.Model == sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT && c.State.StateMessage != "" {
		tc := arch.Messages[c.State.StateMessage]
		if tc == nil || (tc.AlgebraKind != sfarchv2.TypeAlgebraKind_TYPE_ALGEBRA_KIND_CRDT_STATE &&
			tc.CRDTJoin == sfarchv2.CrdtJoinSemantics_CRDT_JOIN_SEMANTICS_UNSPECIFIED) {
			vs = append(vs, TopologyViolation{
				Code:    "INVALID_CELL_CONTRACT",
				Service: c.FullName,
				Message: fmt.Sprintf("CRDT_CONCURRENT cell state_message %q must declare TYPE_ALGEBRA_KIND_CRDT_STATE or crdt_join", c.State.StateMessage),
			})
		}
	}
	return vs
}

func checkBackpressure(owner, target string, bp archir.BackpressureSpec) *TopologyViolation {
	if !bp.IsBounded() && bp.Capacity != 0 {
		return &TopologyViolation{"INVALID_BACKPRESSURE", owner, fmt.Sprintf("%s capacity %d requires a bounded policy", target, bp.Capacity)}
	}
	if bp.IsRingBuffer() {
		if bp.Capacity < 2 || (bp.Capacity&(bp.Capacity-1)) != 0 {
			return &TopologyViolation{
				Code:    "INVALID_RING_BUFFER_CAPACITY",
				Service: owner,
				Message: fmt.Sprintf("%s uses %s with capacity %d; ring buffer capacity must be a power of two >= 2", target, bp.Kind.String(), bp.Capacity),
			}
		}
		return nil
	}
	if bp.IsBounded() && bp.Capacity == 0 {
		return &TopologyViolation{
			Code:    "INVALID_RING_BUFFER_CAPACITY",
			Service: owner,
			Message: fmt.Sprintf("%s uses %s with capacity 0; bounded capacity must be > 0", target, bp.Kind.String()),
		}
	}
	return nil
}

func detectCycles(arch *archir.Architecture, edges map[string][]string, code, kind string) []TopologyViolation {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := map[string]int{}
	reportedCycles := map[string]bool{}
	var violations []TopologyViolation

	var dfs func(cur string, stack []string)
	dfs = func(cur string, stack []string) {
		state[cur] = visiting
		stack = append(stack, cur)
		deps := append([]string(nil), edges[cur]...)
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
						Code:    code,
						Service: cur,
						Message: fmt.Sprintf("circular %s detected: %s", kind, cycle),
					})
				}
			}
		}
		state[cur] = visited
	}
	for _, c := range arch.Cells {
		if state[c.FullName] == unvisited {
			dfs(c.FullName, nil)
		}
	}
	return violations
}

func collectMessages(msgs protoreflect.MessageDescriptors, out map[string]bool) {
	for i := 0; i < msgs.Len(); i++ {
		m := msgs.Get(i)
		if m.IsMapEntry() {
			continue
		}
		out[string(m.FullName())] = true
		collectMessages(m.Messages(), out)
	}
}
