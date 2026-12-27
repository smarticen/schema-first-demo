package archir

import (
	"fmt"
	"strings"

	"schema-first-demo/gen/go/sf/arch/v2"
)

// resolveDeployments applies membership and unit defaults before assigning the
// implicit language. A cell may refer to a unit from its own descriptor, the
// manifest's cells list, or both, provided the declarations agree.
func (arch *Architecture) resolveDeployments(manifests []*sfarchv2.ArchitectureManifest, fallback sfarchv2.TargetLanguage) error {
	units := make(map[string]*sfarchv2.DeploymentUnitSpec)
	membership := make(map[string]string)
	for _, manifest := range manifests {
		for _, unit := range manifest.GetTopology().GetUnits() {
			if unit.Id == "" || strings.TrimSpace(unit.Id) != unit.Id {
				return fmt.Errorf("invalid deployment unit id %q", unit.Id)
			}
			if units[unit.Id] != nil {
				return fmt.Errorf("duplicate deployment unit %q", unit.Id)
			}
			units[unit.Id] = unit
			for _, full := range unit.Cells {
				if arch.CellByFullName[full] == nil {
					return fmt.Errorf("deployment unit %q references unknown cell %q", unit.Id, full)
				}
				if prev, exists := membership[full]; exists {
					return fmt.Errorf("%s: duplicate deployment membership in %q and %q", full, prev, unit.Id)
				}
				membership[full] = unit.Id
			}
		}
	}

	for _, c := range arch.Cells {
		d := &c.Deployment
		if explicit := membership[c.FullName]; explicit != "" {
			if d.Unit != "" && d.Unit != explicit {
				return fmt.Errorf("%s: conflicting deployment units %q and %q", c.FullName, d.Unit, explicit)
			}
			d.Unit = explicit
		}
		if d.Unit == "" {
			d.Unit = "monolith"
		}
		if unit := units[d.Unit]; unit != nil {
			if err := applyUnit(c, unit); err != nil {
				return err
			}
		}
		if d.Language == 0 {
			d.Language = fallback
		}
	}
	return nil
}

func applyUnit(c *Cell, u *sfarchv2.DeploymentUnitSpec) error {
	d := &c.Deployment
	if d.Language != 0 && u.Language != 0 && d.Language != u.Language {
		return fmt.Errorf("%s: conflicting deployment languages %s and %s for unit %q", c.FullName, d.Language, u.Language, u.Id)
	}
	if d.LocalityZone != "" && u.LocalityZone != "" && d.LocalityZone != u.LocalityZone {
		return fmt.Errorf("%s: conflicting deployment zones %q and %q for unit %q", c.FullName, d.LocalityZone, u.LocalityZone, u.Id)
	}
	if d.Language == 0 {
		d.Language = u.Language
	}
	if d.LocalityZone == "" {
		d.LocalityZone = u.LocalityZone
	}
	d.RuntimeProfile = u.RuntimeProfile
	return nil
}

// SameProcess reports whether a channel can bind its cells through local
// function calls or an in-process queue in a single deployment unit.
func (d DeploymentSpec) SameProcess(other DeploymentSpec) bool {
	return d.Unit == other.Unit && d.Language == other.Language
}

// InProcess reports whether a synchronous dependency would become a direct
// usecase reference. An explicit remote transport must not enter the Wire graph.
func (ch *Channel) InProcess() bool {
	switch ch.Transport {
	case sfarchv2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT,
		sfarchv2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER:
		return true
	case sfarchv2.WireTransport_WIRE_TRANSPORT_UNSPECIFIED:
		return ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC || ch.Backpressure.IsRingBuffer()
	default:
		return false
	}
}

// IsLocalGoChannel selects channels realizable by a Go kernel in this process,
// including an external producer or consumer attached to a local Go endpoint.
func (arch *Architecture) IsLocalGoChannel(ch *Channel) bool {
	if !ch.InProcess() {
		return false
	}
	src, dst := arch.CellByFullName[ch.Src.Cell], arch.CellByFullName[ch.Dst.Cell]
	if ch.Src.Cell == "external" {
		src = dst
	} else if ch.Dst.Cell == "external" {
		dst = src
	}
	return src != nil && dst != nil && src.Deployment.Language == sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO &&
		src.Deployment.SameProcess(dst.Deployment)
}
