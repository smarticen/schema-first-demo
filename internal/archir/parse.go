package archir

import (
	"fmt"
	"sort"
	"strings"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Build compiles a FileDescriptorSet and projects all sf.v1 and sf.arch.v2 annotations into an Architecture IR.
func Build(fds *descriptorpb.FileDescriptorSet) (*Architecture, error) {
	return BuildWithLanguage(fds, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
}

// BuildWithLanguage chooses the project default for cells without a language
// on either the cell or its deployment unit.
func BuildWithLanguage(fds *descriptorpb.FileDescriptorSet, fallback sfarchv2.TargetLanguage) (*Architecture, error) {
	return BuildForInputs(fds, fallback, nil)
}

// BuildForInputs resolves the full descriptor closure, then retains the application
// graph reachable from its source files. Nil selects the entire descriptor set.
func BuildForInputs(fds *descriptorpb.FileDescriptorSet, fallback sfarchv2.TargetLanguage, include func(string) bool) (*Architecture, error) {
	files, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, fmt.Errorf("build proto file registry: %w", err)
	}
	var list []protoreflect.FileDescriptor
	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		list = append(list, fd)
		return true
	})
	return BuildFromFilesForInputs(list, fallback, include)
}

// BuildFromFiles builds an Architecture IR directly from parsed protoreflect.FileDescriptors.
func BuildFromFiles(files []protoreflect.FileDescriptor) (*Architecture, error) {
	return BuildFromFilesWithLanguage(files, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
}

// BuildFromFilesWithLanguage applies the same deployment defaults to protoc
// plugin requests as BuildWithLanguage applies to descriptor sets.
func BuildFromFilesWithLanguage(files []protoreflect.FileDescriptor, fallback sfarchv2.TargetLanguage) (*Architecture, error) {
	return BuildFromFilesForInputs(files, fallback, nil)
}

// BuildFromFilesForInputs selects application services and manifests before
// resolving deployment defaults. Imported files remain available for lookups.
func BuildFromFilesForInputs(files []protoreflect.FileDescriptor, fallback sfarchv2.TargetLanguage, include func(string) bool) (*Architecture, error) {
	if fallback == sfarchv2.TargetLanguage_TARGET_LANGUAGE_UNSPECIFIED {
		fallback = sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO
	}
	arch := &Architecture{
		CellByFullName: map[string]*Cell{},
		Messages:       map[string]*TypeContract{},
		AllMessages:    map[string]bool{},
	}

	combSeen := map[sfarchv2.CompositionCombinator]bool{}
	messages := make(map[string]protoreflect.MessageDescriptor)

	// Descriptor registry enumeration has no stable order.
	files = append([]protoreflect.FileDescriptor(nil), files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path() < files[j].Path() })
	if err := sfopts.ValidateSchemas(files); err != nil {
		return nil, err
	}
	for _, fd := range files {
		if err := checkContracts(fd.Enums(), fd.Extensions()); err != nil {
			return nil, err
		}
		if err := collectMessages(fd.Messages(), arch, messages); err != nil {
			return nil, err
		}
	}
	manifests, err := arch.collectInputs(files, include)
	if err != nil {
		return nil, err
	}

	sort.Slice(arch.Cells, func(i, j int) bool { return arch.Cells[i].FullName < arch.Cells[j].FullName })
	assignCellIDs(arch.Cells)
	if err := arch.resolveOperations(); err != nil {
		return nil, err
	}
	for _, c := range arch.Cells {
		if err := checkPartition(c, messages); err != nil {
			return nil, err
		}
		if err := checkStateFields(c, messages[c.State.StateMessage]); err != nil {
			return nil, err
		}
	}

	// Track explicit channels so synthetic projections from sf.v1 depends_on do not duplicate them.
	explicitPair := map[string]bool{}
	explicitEvent := map[string]bool{}
	ids := make(channelIDs)

	sort.SliceStable(manifests, func(i, j int) bool { return manifests[i].ArchId < manifests[j].ArchId })
	if err := arch.resolveDeployments(manifests, fallback); err != nil {
		return nil, err
	}
	for _, m := range manifests {
		if arch.ID == "" {
			arch.ID = m.ArchId
			arch.Version = m.Version
			arch.Summary = m.Summary
		}
		topo := m.Topology
		if topo == nil {
			continue
		}
		for _, comb := range topo.Combinators {
			if comb != sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_UNSPECIFIED && !combSeen[comb] {
				combSeen[comb] = true
				arch.Combinators = append(arch.Combinators, comb)
			}
		}
		for _, raw := range topo.Channels {
			ch := convertChannel(raw)
			ids[ch.ID] = 1
			arch.Channels = append(arch.Channels, ch)
			if ch.Src.Cell != "" && ch.Dst.Cell != "" {
				if ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC {
					explicitPair[ch.Src.Cell+"->"+ch.Dst.Cell] = true
				}
				if ch.MessageType != "" && ch.Interaction != sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC {
					explicitEvent[ch.Src.Cell+"->"+ch.Dst.Cell+":"+ch.MessageType] = true
				}
			}
		}
	}

	// Project sf.v1 depends_on and emits/consumes events into synthetic channels.
	emitters := map[string][]string{}
	for _, c := range arch.Cells {
		for _, ev := range c.EmitsEvents {
			emitters[ev] = append(emitters[ev], c.FullName)
		}
		for _, dep := range c.DependsOn {
			if isStoreRef(dep) {
				continue
			}
			key := c.FullName + "->" + dep
			if explicitPair[key] {
				continue
			}
			arch.Channels = append(arch.Channels, &Channel{
				ID:           ids.allocate("rpc_" + c.ShortName + "_" + shortName(dep)),
				Src:          Endpoint{Cell: c.FullName},
				Dst:          Endpoint{Cell: dep},
				Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC,
				Delivery:     sfarchv2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE,
				Backpressure: BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED},
				Locality:     sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_DATA_TO_COMPUTE,
				Synthetic:    true,
			})
		}
	}
	for _, c := range arch.Cells {
		for _, ev := range c.ConsumesEvents {
			for _, src := range emitters[ev] {
				key := src + "->" + c.FullName + ":" + ev
				if explicitEvent[key] {
					continue
				}
				arch.Channels = append(arch.Channels, &Channel{
					ID:           ids.allocate("evt_" + shortName(ev) + "_" + c.ShortName),
					Src:          Endpoint{Cell: src},
					Dst:          Endpoint{Cell: c.FullName},
					MessageType:  ev,
					Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_PUBSUB,
					Delivery:     sfarchv2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE,
					Backpressure: BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED},
					Locality:     sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_DATA_TO_COMPUTE,
					Synthetic:    true,
				})
			}
		}
	}

	if err := arch.checkImportedBindings(); err != nil {
		return nil, err
	}
	return arch, nil
}

func buildCell(svc protoreflect.ServiceDescriptor) (*Cell, error) {
	c := &Cell{
		service:   svc,
		FullName:  string(svc.FullName()),
		ShortName: string(svc.Name()),
		State: StateSpec{
			AccessMode: sfarchv2.StateAccessMode_STATE_ACCESS_MODE_STATELESS,
		},
		Concurrency: ConcurrencySpec{
			Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_STATELESS_PARALLEL,
		},
		Meta:      map[string]string{},
		RPCInputs: map[string]string{},
	}

	// 1. Apply sf.v1 baseline projection
	if so, ok := sfopts.GetServiceOptions(svc); ok {
		c.Domain = so.Domain
		c.Owner = so.Owner
		c.Summary = so.Summary
		c.Internal = so.Internal
		if so.DeploymentUnit != "" {
			c.Deployment.Unit = so.DeploymentUnit
		}
		c.DependsOn = appendUnique(c.DependsOn, so.DependsOn...)
		c.ConsumesEvents = appendUnique(c.ConsumesEvents, so.ConsumesEvents...)
		for k, v := range so.Meta {
			c.Meta[k] = v
		}
		if so.Resource != nil {
			c.ResourceName = so.Resource.Name
			if so.Resource.Table != "" {
				c.State.AccessMode = sfarchv2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE
				c.State.StorageRef = "db:" + so.Resource.Table
			}
			c.State.ScopeField = so.Resource.ScopeField
			c.State.VersionField = so.Resource.VersionField
		}
		for _, dep := range so.DependsOn {
			if strings.HasPrefix(dep, "db:") && c.State.AccessMode == sfarchv2.StateAccessMode_STATE_ACCESS_MODE_STATELESS {
				c.State.AccessMode = sfarchv2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE
				c.State.StorageRef = dep
				break
			}
		}
	}

	// 2. Overlay sf.arch.v2.cell specification when present
	if co, ok := sfopts.GetCellOptions(svc); ok {
		if b := co.GetBehavior(); b != nil {
			if err := validateBehavior(b); err != nil {
				return nil, fmt.Errorf("%s: behavior: %w", svc.FullName(), err)
			}
			c.Behavior = proto.CloneOf(b)
		}
		c.HasArchV2 = true
		if co.CellId != "" {
			c.ID = co.CellId
		}
		if co.Domain != "" {
			c.Domain = co.Domain
		}
		if co.Owner != "" {
			c.Owner = co.Owner
		}
		if co.Summary != "" {
			c.Summary = co.Summary
		}
		if co.Internal {
			c.Internal = true
		}
		c.DependsOn = appendUnique(c.DependsOn, co.DependsOn...)
		c.ConsumesEvents = appendUnique(c.ConsumesEvents, co.ConsumesEvents...)
		for k, v := range co.Meta {
			c.Meta[k] = v
		}
		if co.State != nil {
			if co.State.StateMessage != "" {
				c.State.StateMessage = co.State.StateMessage
			}
			if co.State.AccessMode != sfarchv2.StateAccessMode_STATE_ACCESS_MODE_UNSPECIFIED {
				c.State.AccessMode = co.State.AccessMode
			}
			if co.State.ScopeField != "" {
				c.State.ScopeField = co.State.ScopeField
			}
			if co.State.VersionField != "" {
				c.State.VersionField = co.State.VersionField
			}
			if co.State.Durability != nil {
				c.State.WALEnabled = co.State.Durability.WalEnabled
				c.State.SnapshotEveryNEvents = co.State.Durability.SnapshotEveryNEvents
				if co.State.Durability.StorageRef != "" {
					c.State.StorageRef = co.State.Durability.StorageRef
				}
			}
		}
		if co.Concurrency != nil {
			if co.Concurrency.Model != sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_UNSPECIFIED {
				c.Concurrency.Model = co.Concurrency.Model
			}
			c.Concurrency.PartitionKeyExpr = co.Concurrency.PartitionKeyExpr
			c.Concurrency.ShardCount = co.Concurrency.ShardCount
			c.Concurrency.BatchSize = co.Concurrency.BatchSize
			c.Concurrency.WatermarkMS = co.Concurrency.WatermarkMs
			c.Concurrency.PinCPUCore = co.Concurrency.PinCpuCore
			c.Concurrency.Parallelism = co.Concurrency.Parallelism
		}
		if co.Supervision != nil {
			c.Supervision = SupervisionSpec{
				Strategy:       co.Supervision.Strategy,
				MaxRestarts:    co.Supervision.MaxRestarts,
				WindowSeconds:  co.Supervision.WindowSeconds,
				SupervisorCell: co.Supervision.SupervisorCell,
			}
			if co.Supervision.CircuitBreaker != nil {
				c.Supervision.FailureThreshold = co.Supervision.CircuitBreaker.FailureThreshold
				c.Supervision.ResetTimeoutMS = co.Supervision.CircuitBreaker.ResetTimeoutMs
			}
		}
		if co.CodegenBoundary != nil {
			c.CodegenBoundary = co.CodegenBoundary.Boundary
			c.KernelContract = co.CodegenBoundary.KernelContract
		}
		if co.Deployment != nil {
			if co.Deployment.Unit != "" {
				if prev := c.Deployment.Unit; prev != "" && prev != co.Deployment.Unit {
					return nil, fmt.Errorf("%s: conflicting deployment units in sf.v1.service (%q) and sf.arch.v2.cell (%q)", c.FullName, prev, co.Deployment.Unit)
				}
				c.Deployment.Unit = co.Deployment.Unit
			}
			if co.Deployment.Language != sfarchv2.TargetLanguage_TARGET_LANGUAGE_UNSPECIFIED {
				c.Deployment.Language = co.Deployment.Language
			}
			if co.Deployment.LocalityZone != "" {
				c.Deployment.LocalityZone = co.Deployment.LocalityZone
			}
			if co.Deployment.DataAffinity != "" {
				c.Deployment.DataAffinity = co.Deployment.DataAffinity
			}
			c.Deployment.MinReplicas = co.Deployment.GetScaling().GetMinReplicas()
			c.Deployment.MaxReplicas = co.Deployment.GetScaling().GetMaxReplicas()
		}
		for _, p := range co.Ports {
			c.Ports = append(c.Ports, PortDecl{
				Name:            p.PortName,
				Direction:       p.Direction,
				MessageType:     p.MessageType,
				Interaction:     p.Interaction,
				Delivery:        p.Delivery,
				Backpressure:    convertBackpressure(p.Backpressure),
				Locality:        p.Locality,
				TimerIntervalMS: p.TimerIntervalMs,
			})
		}
	}

	if strings.HasPrefix(c.State.StorageRef, "db:") {
		c.DependsOn = appendUnique(c.DependsOn, c.State.StorageRef)
		if c.State.StateMessage != "" && c.ResourceName == "" {
			name := shortName(c.State.StateMessage)
			if m := svc.Methods().ByName(protoreflect.Name("Create" + name)); m != nil && string(m.Output().FullName()) == c.State.StateMessage {
				c.ResourceName = name
			}
		}
	}

	// 3. Scan methods for HTTP bindings, emitted events, and explicit port options
	for j := 0; j < svc.Methods().Len(); j++ {
		m := svc.Methods().Get(j)
		c.RPCInputs[string(m.Name())] = string(m.Input().FullName())
		if _, ok := sfopts.GetHTTPRule(m); ok {
			c.HasHTTP = true
		}
		if mo, ok := sfopts.EffectiveMethodOptions(m); ok {
			c.EmitsEvents = appendUnique(c.EmitsEvents, mo.EmitsEvents...)
		}
		if po, ok := sfopts.GetPortOptions(m); ok {
			name := po.PortName
			if name == "" {
				name = string(m.Name())
			}
			c.Ports = append(c.Ports, PortDecl{
				Name:         name,
				RPC:          string(m.Name()),
				Direction:    sfarchv2.PortDirection_PORT_DIRECTION_IN,
				MessageType:  string(m.Input().FullName()),
				Interaction:  po.Interaction,
				Delivery:     po.Delivery,
				Backpressure: convertBackpressure(po.Backpressure),
				Locality:     po.Locality,
			})
		}
	}
	sort.Strings(c.DependsOn)
	sort.Strings(c.EmitsEvents)
	sort.Strings(c.ConsumesEvents)
	return c, nil
}

func convertChannel(raw *sfarchv2.ChannelSpec) *Channel {
	ch := &Channel{
		ID:               raw.Id,
		MessageType:      raw.MessageType,
		Interaction:      raw.Interaction,
		Delivery:         raw.Delivery,
		Backpressure:     convertBackpressure(raw.Backpressure),
		Locality:         raw.Locality,
		Transport:        raw.Transport,
		Combinator:       raw.Combinator,
		PartitionKeyExpr: raw.PartitionKeyExpr,
	}
	if raw.Src != nil {
		ch.Src = Endpoint{Cell: raw.Src.Cell, Port: raw.Src.Port}
	}
	if raw.Dst != nil {
		ch.Dst = Endpoint{Cell: raw.Dst.Cell, Port: raw.Dst.Port}
	}
	return ch
}

func convertBackpressure(raw *sfarchv2.BackpressureSpec) BackpressureSpec {
	if raw == nil {
		return BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED, implicit: true}
	}
	return BackpressureSpec{Kind: raw.Kind, Capacity: raw.Capacity}
}

func collectMessages(msgs protoreflect.MessageDescriptors, arch *Architecture, declarations map[string]protoreflect.MessageDescriptor) error {
	for i := 0; i < msgs.Len(); i++ {
		m := msgs.Get(i)
		if m.IsMapEntry() {
			continue // Synthetic map entries have no standalone generated message.
		}
		full := string(m.FullName())
		if declarations[full] != nil {
			return fmt.Errorf("duplicate message %q", full)
		}
		declarations[full] = m
		arch.AllMessages[full] = true
		if err := checkContracts(m.Enums(), m.Fields(), m.Extensions()); err != nil {
			return err
		}
		if tc, ok := sfopts.GetTypeContractOptions(m); ok {
			if tc.AlgebraKind == sfarchv2.TypeAlgebraKind_TYPE_ALGEBRA_KIND_SUM_ONEOF && !hasExplicitOneof(m) {
				return fmt.Errorf("%s: SUM_ONEOF requires a declared oneof", full)
			}
			arch.Messages[full] = &TypeContract{
				FullName:    full,
				AlgebraKind: tc.AlgebraKind,
				CRDTJoin:    tc.CrdtJoin,
				Layout:      tc.Layout,
				Invariants:  append([]string(nil), tc.Invariants...),
			}
		}
		if err := collectMessages(m.Messages(), arch, declarations); err != nil {
			return err
		}
	}
	return nil
}

func isStoreRef(dep string) bool {
	for _, p := range []string{"db:", "cache:", "mq:", "ext:", "log:", "kv:"} {
		if strings.HasPrefix(dep, p) {
			return true
		}
	}
	return false
}

func appendUnique(dst []string, items ...string) []string {
	seen := map[string]bool{}
	for _, x := range dst {
		seen[x] = true
	}
	for _, x := range items {
		if !seen[x] {
			seen[x] = true
			dst = append(dst, x)
		}
	}
	return dst
}

func shortName(full string) string {
	if idx := strings.LastIndex(full, "."); idx >= 0 {
		return full[idx+1:]
	}
	return full
}

func safeChannelID(s string) string {
	r := strings.NewReplacer(".", "_", ":", "_", "-", "_", "/", "_", " ", "_")
	return strings.ToLower(r.Replace(s))
}

// Preserve short implicit IDs in existing projects. When two packages use the
// same service name, only implicit IDs may be disambiguated automatically.
func assignCellIDs(cells []*Cell) {
	counts := map[string]int{}
	for _, c := range cells {
		id := c.ID
		if id == "" {
			id = strings.ToLower(c.ShortName)
		}
		counts[id]++
	}
	for _, c := range cells {
		if c.ID == "" {
			c.ID = strings.ToLower(c.ShortName)
			if counts[c.ID] > 1 {
				c.ID = c.FullName
			}
		}
	}
}

// Channel IDs are unique even for several emitters of an event or services
// that use the same short names in different packages. Explicit IDs win.
type channelIDs map[string]int

func (ids channelIDs) allocate(label string) string {
	base := safeChannelID(label)
	name := base
	for ids[name] != 0 {
		ids[base]++
		name = fmt.Sprintf("%s_%d", base, ids[base])
	}
	ids[name] = 1
	return name
}
