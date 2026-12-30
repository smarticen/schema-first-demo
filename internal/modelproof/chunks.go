package modelproof

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Bound the work in each kernel reduction on large service catalogs. These
// are untrusted intermediate witnesses. read_append must account for the
// entire packet list in the original order, and decode_from_chunks has
// exactly the same conclusion as the direct proof.
const servicesPerChunk = 32

type chunkProof struct {
	Units   string
	Chunks  []serviceChunk
	Decoded string
}

type serviceChunk struct {
	Packets, Services string
}

func serviceChunks(a *archir.Architecture, s *semantics.Source, packets []string) *chunkProof {
	// An imported sibling may be deliberately unreachable. Its data are
	// absent from the IR, so use the direct proof in that case.
	if len(packets) != len(a.Cells) || len(a.Cells) != len(s.Cells) {
		return nil
	}
	sites := make(map[string]string, len(a.Cells))
	for _, c := range a.Cells {
		sites[c.FullName] = site(c, s.Target)
	}
	expected := make([]string, 0, len(packets))
	work := make([]int, 0, len(packets))
	for _, f := range s.Descriptors.File {
		for _, rpc := range f.GetService() {
			name := strings.TrimPrefix(f.GetPackage()+"."+rpc.GetName(), ".")
			cell := s.ByName[name]
			i := len(expected)
			if cell == nil || i >= len(packets) || sites[name] == "" {
				return nil
			}
			packets[i] = fmt.Sprintf("⟨%s,%t,%s⟩", literal(f.GetPackage()), s.Files[f.GetName()], packets[i])
			expected = append(expected, serviceWitness(cell, sites[name]))
			work = append(work, max(1, len(rpc.Method)))
		}
	}
	if len(expected) != len(packets) {
		return nil
	}
	proof := &chunkProof{Units: unitRows(s)}
	rows := func(xs []string) string { return "[" + strings.Join(xs, ",\n  ") + "]" }
	// A few services with many methods can be more expensive than a
	// large catalog of empty services. Keep each service indivisible.
	for i := 0; i < len(packets); {
		stop, load := i+1, work[i]
		for stop < len(packets) && load+work[stop] <= servicesPerChunk {
			load += work[stop]
			stop++
		}
		proof.Chunks = append(proof.Chunks, serviceChunk{rows(packets[i:stop]), rows(expected[i:stop])})
		i = stop
	}
	proof.Decoded = fmt.Sprintf("readBlock%d", len(proof.Chunks)-1)
	for i := len(proof.Chunks) - 2; i >= 0; i-- {
		proof.Decoded = fmt.Sprintf("(Protobuf.read_append readBlock%d %s)", i, proof.Decoded)
	}
	return proof
}

func unitRows(s *semantics.Source) string {
	var manifests []*v2.ArchitectureManifest
	files := slices.Clone(s.Descriptors.File)
	slices.SortFunc(files, func(a, b *descriptorpb.FileDescriptorProto) int { return cmp.Compare(a.GetName(), b.GetName()) })
	for _, f := range files {
		if !s.Files[f.GetName()] {
			continue
		}
		opt, _ := proto.GetExtension(f.GetOptions(), v2.E_FileArch).(*v2.FileArchOptions)
		if m := opt.GetManifest(); m != nil {
			manifests = append(manifests, m)
		}
	}
	slices.SortStableFunc(manifests, func(a, b *v2.ArchitectureManifest) int { return cmp.Compare(a.GetArchId(), b.GetArchId()) })
	var units []*v2.DeploymentUnitSpec
	for _, m := range manifests {
		units = append(units, m.GetTopology().GetUnits()...)
	}
	return list(units, func(u *v2.DeploymentUnitSpec) string {
		return fmt.Sprintf("⟨%s,%d,%s⟩", literal(u.GetId()), u.GetLanguage(), list(u.GetCells(), literal))
	})
}

func serviceWitness(c *semantics.Service, siteRow string) string {
	policies := c.Policies()
	var ops []string
	methods := slices.Clone(c.Descriptor.Method)
	slices.SortFunc(methods, func(a, b *descriptorpb.MethodDescriptorProto) int { return cmp.Compare(a.GetName(), b.GetName()) })
	for _, rpc := range methods {
		legacy, _ := proto.GetExtension(rpc.GetOptions(), v1.E_Method).(*v1.MethodOptions)
		port, _ := proto.GetExtension(rpc.GetOptions(), v2.E_Port).(*v2.PortOptions)
		p := policies[rpc.GetName()]
		p.InvalidatesCache = false // derived later across the complete service
		ops = append(ops, fmt.Sprintf("⟨%s,%s,%s,%t,%t,%s,%s,%s⟩", literal(rpc.GetName()),
			literal(strings.TrimPrefix(rpc.GetInputType(), ".")), literal(strings.TrimPrefix(rpc.GetOutputType(), ".")),
			rpc.GetClientStreaming(), rpc.GetServerStreaming(), policyRow(p), literal(semantics.PrimaryVerb(rpc)),
			list(slices.Concat(legacy.GetEmitsEvents(), port.GetEmitsEvents()), literal)))
	}
	return fmt.Sprintf("⟨%s,[%s],%s,%s,%s⟩", siteRow, strings.Join(ops, ","),
		literal(c.Cell.GetSupervision().GetSupervisorCell()), list(c.ServiceDependencies(), literal), list(c.Consumes, literal))
}
