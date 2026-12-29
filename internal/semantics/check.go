package semantics

import (
	"fmt"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Check guards the shared IR before either code generation or certification.
// The raw reader does not use archir to derive its expected result.
func Check(fds *descriptorpb.FileDescriptorSet, lang v2.TargetLanguage, include func(string) bool, model *archir.Architecture) (*Source, error) {
	raw, err := Read(fds, lang, include)
	if err != nil {
		return nil, err
	}
	if err = raw.checkGraph(model); err != nil {
		return nil, fmt.Errorf("descriptor/IR mismatch: %w", err)
	}
	plans, _ := model.LocalPipelines(raw.Target)
	routes := make([]Route, len(plans))
	for i, plan := range plans {
		routes[i].Entry = plan.Name
		for _, p := range plan.Stages {
			routes[i].Stages = append(routes[i].Stages, Stage{p.Cell.FullName, p.Input.MessageType, p.Output.MessageType, p.Parallelism, p.Capacity})
		}
	}
	if err = CompareRoutes(raw.Routes, routes); err != nil {
		return nil, fmt.Errorf("descriptor/IR mismatch: %w", err)
	}
	return raw, nil
}

func (s *Source) checkGraph(a *archir.Architecture) error {
	if err := s.checkGrants(a.RoleSet); err != nil {
		return err
	}
	if err := s.checkMessages(a); err != nil {
		return err
	}
	if len(a.Cells) != len(s.Cells) || len(a.CellByFullName) != len(s.Cells) {
		return fmt.Errorf("expected %d services, found %d (%d indexed)", len(s.Cells), len(a.Cells), len(a.CellByFullName))
	}
	for i, c := range s.Cells {
		x := a.Cells[i]
		if x == nil {
			return fmt.Errorf("missing service %s", c.Name)
		}
		if err := c.checkCell(x); err != nil {
			return err
		}
		if c.Name != x.FullName || a.CellByFullName[c.Name] != x || c.Internal != x.Internal || c.Language != x.Deployment.Language || c.Unit != x.Deployment.Unit ||
			!slices.Equal(c.Depends, x.DependsOn) || !slices.Equal(c.Emits, x.EmitsEvents) || !slices.Equal(c.Consumes, x.ConsumesEvents) {
			return fmt.Errorf("service %s identity, placement, visibility or dependencies changed", c.Name)
		}
	}
	if len(a.Channels) != len(s.Links) {
		return fmt.Errorf("expected %d channels, found %d", len(s.Links), len(a.Channels))
	}
	for i, ch := range s.Links {
		x := a.Channels[i]
		kind := ch.GetBackpressure().GetKind()
		if ch.GetBackpressure() == nil {
			kind = v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED
		}
		if x.Synthetic != (i >= s.Explicit) || (!x.Synthetic && x.ID != ch.Id) ||
			ch.Src.GetCell() != x.Src.Cell || ch.Dst.GetCell() != x.Dst.Cell || ch.Src.GetPort() != x.Src.Port || ch.Dst.GetPort() != x.Dst.Port ||
			ch.MessageType != x.MessageType || ch.Interaction != x.Interaction || ch.Delivery != x.Delivery || ch.Locality != x.Locality ||
			ch.Transport != x.Transport || ch.PartitionKeyExpr != x.PartitionKeyExpr || ch.Combinator != x.Combinator ||
			kind != x.Backpressure.Kind || ch.Backpressure.GetCapacity() != x.Backpressure.Capacity {
			return fmt.Errorf("channel %d %s -> %s (%q) changed", i, ch.Src.GetCell(), ch.Dst.GetCell(), ch.Id)
		}
	}
	return nil
}

func CompareRoutes(want, got []Route) error {
	if len(got) != len(want) {
		return fmt.Errorf("expected %d pipelines, found %d", len(want), len(got))
	}
	for i, p := range want {
		if p.Entry != got[i].Entry || len(p.Stages) != len(got[i].Stages) {
			return fmt.Errorf("expected pipeline %s (%d stages), found %s (%d stages)", p.Entry, len(p.Stages), got[i].Entry, len(got[i].Stages))
		}
		for j, step := range p.Stages {
			if actual := got[i].Stages[j]; step != actual {
				return fmt.Errorf("pipeline %s stage %d: want %+v, got %+v", p.Entry, j, step, actual)
			}
		}
	}
	return nil
}
