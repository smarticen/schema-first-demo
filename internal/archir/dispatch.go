package archir

import (
	"fmt"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// A dispatch is an execution promise. Never turn it into a graph-only hint
// or silently truncate a nonlocal pipeline to its first stage.
func (arch *Architecture) validateDispatches() error {
	var entries map[string]PipelineStep
	for _, c := range arch.Cells {
		d := c.PipelineDispatch
		if d == nil || !c.IsInput() {
			continue
		}
		if entries == nil {
			entries = make(map[string]PipelineStep)
			paths, _ := arch.LocalPipelines(v2.TargetLanguage_TARGET_LANGUAGE_GO)
			for _, p := range paths {
				entries[p.Name] = p.Stages[0]
			}
		}
		if err := c.validateDispatch(entries[d.Pipeline]); err != nil {
			return fmt.Errorf("%s: pipeline_dispatch: %w", c.FullName, err)
		}
	}
	return nil
}

func (c *Cell) validateDispatch(entry PipelineStep) error {
	d := c.PipelineDispatch
	co, state, sup := c.Concurrency, c.State, c.Supervision
	if c.Deployment.Language != v2.TargetLanguage_TARGET_LANGUAGE_GO || !c.Internal || !c.HasGoBehavior() ||
		co.Model != v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER ||
		state.AccessMode != v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE {
		return fmt.Errorf("expected a local internal Go single writer with owned state and behavior")
	}
	if state.StateMessage != "" || state.StorageRef != "" || state.WALEnabled || state.SnapshotEveryNEvents != 0 ||
		co.PartitionKeyExpr != "" || co.ShardCount != 0 || co.BatchSize != 0 || co.WatermarkMS != 0 || co.PinCPUCore || co.Parallelism > 1 ||
		!sup.OneForOne() {
		return fmt.Errorf("the coordinator owns only its in-memory control state and supports one-for-one supervision")
	}
	if entry.Cell == nil || !c.Deployment.SameProcess(entry.Cell.Deployment) {
		return fmt.Errorf("%q must be the entry of a complete typed pipeline in the same Go deployment unit", d.Pipeline)
	}
	if len(c.RPCInputs) > 0 || len(c.Ports) != 1 {
		return fmt.Errorf("expected one asynchronous input and no RPCs")
	}
	port := c.Ports[0]
	if port.Direction != v2.PortDirection_PORT_DIRECTION_IN || !asyncAtMostOnce(port.Interaction, port.Delivery) || port.RPC != "" ||
		port.TimerIntervalMS != 0 || port.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM || port.MessageType != entry.Input.MessageType {
		return fmt.Errorf("expected asynchronous at-most-once input of type %s", entry.Input.MessageType)
	}
	if _, err := queueCapacity(port.Backpressure); err != nil {
		return err
	}
	if d.TimeoutMs == 0 {
		return fmt.Errorf("timeout_ms must be positive")
	}
	if d.Event == d.OnSuccess || d.Event == d.OnFailure {
		return fmt.Errorf("the trigger cannot also be a completion event")
	}

	// The application is free to model branches elsewhere, but these three
	// events are supplied by the adapter and cannot consult a business guard.
	edges := make(map[[2]string]int)
	for _, t := range c.Behavior.Transitions {
		edges[[2]string{t.Source, t.Event}]++
	}
	if edges[[2]string{c.Behavior.Initial, d.Event}] != 1 {
		return fmt.Errorf("initial state %q needs exactly one %q transition", c.Behavior.Initial, d.Event)
	}
	for _, t := range c.Behavior.Transitions {
		if t.Event != d.Event {
			continue
		}
		if edges[[2]string{t.Source, t.Event}] != 1 {
			return fmt.Errorf("ambiguous trigger %q in %q", t.Event, t.Source)
		}
		for _, event := range []string{d.OnSuccess, d.OnFailure} {
			if edges[[2]string{t.Target, event}] != 1 {
				return fmt.Errorf("state %q needs exactly one completion transition for %q", t.Target, event)
			}
		}
	}
	return nil
}
