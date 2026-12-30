package modelproof

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Force the large-input path without needing a large service catalog.
// SourceInfo is part of the proof even when it is only documentation.
func TestLargeDescriptorWitnesses(t *testing.T) {
	set := serviceContract()
	file := set.File[0]
	file.SourceCodeInfo = &descriptorpb.SourceCodeInfo{Location: []*descriptorpb.SourceCodeInfo_Location{
		{Path: []int32{6, 0}, Span: []int32{0, 0, 20}, LeadingComments: proto.String(strings.Repeat("description\n", fileWitnessThreshold/10))},
	}}
	// Few services can still account for substantial translation work.
	for n := 0; n < servicesPerChunk; n++ {
		method := proto.Clone(file.Service[0].Method[1]).(*descriptorpb.MethodDescriptorProto)
		method.Name = proto.String(fmt.Sprintf("Send%02d", n))
		file.Service[0].Method = append(file.Service[0].Method, method)
	}
	p, err := Generate(set, goLang)
	if err != nil {
		t.Fatal(err)
	}
	hints := fileWitnesses(p.snapshot, map[string]bool{file.GetName(): true})
	if hints == "" || p.data.FileHints != hints || !strings.Contains(hints, ".block 9 (Protobuf.Bytes.join") {
		t.Fatal("the complete source locations must be retained in bounded literals")
	}
	if p.data.ChunkProof == nil || len(p.data.ChunkProof.Chunks) != 2 {
		t.Fatal("a large service must not be joined to the next service")
	}
	code := string(p.Source)
	if strings.Count(code, "rw [filesExact]") != 6 || !strings.Contains(code, "Protobuf.read_append readBlock0 readBlock1") {
		t.Fatal("expected a common proof of file contents with separate service proofs")
	}
}

func TestFileWitnessWireTypes(t *testing.T) {
	var body []byte
	body = protowire.AppendVarint(protowire.AppendTag(body, 2, protowire.VarintType), 23)
	body = protowire.AppendFixed32(protowire.AppendTag(body, 4, protowire.Fixed32Type), 12345)
	body = protowire.AppendFixed64(protowire.AppendTag(body, 7, protowire.Fixed64Type), 67890)
	body = protowire.AppendBytes(protowire.AppendTag(body, 9, protowire.BytesType), []byte{5, 0, 0})
	fields, err := fieldWitnesses(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{".int 2 23", ".fixed 4 4 12345", ".fixed 7 8 67890", ".block 9 ⟨3,0x5⟩"} {
		if !strings.Contains(fields, part) {
			t.Fatalf("missing %q in %q", part, fields)
		}
	}
	for _, invalid := range [][]byte{nil, {10, 3, 4}, {8, 1}} {
		if got := fileWitnesses(invalid, nil); got != "" {
			t.Fatal("expected direct proof on unsupported input")
		}
	}
}
