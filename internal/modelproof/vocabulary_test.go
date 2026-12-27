package modelproof

import (
	"fmt"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	httpstatus "github.com/go-kratos/kratos/v3/transport/http/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Do not hardcode an integer fixture on both sides. For every Protobuf
// enumerator, run the actual Lean interpretation with its compiled number.
// The expectation comes from its semantic name. proto:check separately
// ensures that the compiled bindings still match the repository's sources.
func vocabularyCases(t *testing.T) string {
	t.Helper()
	var out strings.Builder
	out.WriteString(`import SfCore
open SfCore SfCore.Translation
namespace VocabularyTest
def link : Link := ⟨0,1,2,4,8,1,1,2,1,"out","in","Msg",""⟩
def graph : Graph := ⟨["Service"],["Msg"],[],[]⟩
def ingress : Port := ⟨"in","Msg",1,2,1,1,0,4,8⟩
def step : Decl := ⟨0,0,0,1,4,8,ingress,⟨"out","Msg",2,2,1,1,0,0,0⟩,"unit",true,true,true,0,4,1⟩
def field : Wire.Field := ⟨1,"key","key",9,1,"",none,false,none,none⟩
`)
	each := func(e protoreflect.Enum, fn func(string, protoreflect.EnumNumber)) {
		d := e.Descriptor()
		for i := range d.Values().Len() {
			v := d.Values().Get(i)
			out.WriteString("-- " + string(v.Name()) + "\n")
			fn(string(v.Name()), v.Number())
		}
	}
	assert := func(format string, args ...any) {
		out.WriteString("example : " + fmt.Sprintf(format, args...) + " := by decide +kernel\n")
	}
	// The two ring disciplines intentionally have the same abstract
	// queue behavior. Distinct numeric tags remain in the certificate.
	for _, tc := range []struct {
		enum                           protoreflect.Enum
		tag, projection, prefix, local string
		meaning                        map[string]string
	}{
		{v2.InteractionKind(0), "interaction", "kind", "INTERACTION_KIND_", "ASYNC_MESSAGE", map[string]string{
			"UNSPECIFIED": "unspecified", "SYNC_RPC": "syncRPC", "ASYNC_MESSAGE": "asyncMsg", "STREAM": "stream",
			"BATCH": "batch", "PUBSUB": "pubsub", "SHARED_VIEW": "sharedView", "TIMER_TICK": "timerTick", "SIGNAL": "signal"}},
		{v2.BackpressureKind(0), "pressure", "queue", "BACKPRESSURE_KIND_", "BOUNDED_BLOCK", map[string]string{
			"UNSPECIFIED": "unbounded", "UNBOUNDED": "unbounded", "BOUNDED_RING_BUFFER_SPSC": "boundedRingBuffer 8",
			"BOUNDED_RING_BUFFER_MPSC": "boundedRingBuffer 8", "BOUNDED_BLOCK": "boundedBlock 8", "DROP_OLDEST": "dropOldest 8", "DROP_NEWEST": "dropNewest 8"}},
		{v2.LocalityMode(0), "locality", "placement", "LOCALITY_MODE_", "", map[string]string{
			"UNSPECIFIED": "unspecified", "MOVE_DATA_TO_COMPUTE": "moveDataToCompute", "MOVE_COMPUTE_TO_DATA": "moveComputeToData", "ZERO_COPY_SHARED_MEM": "zeroCopyShared"}},
		{v2.DeliveryGuarantee(0), "delivery", "guarantee", "DELIVERY_GUARANTEE_", "", map[string]string{
			"UNSPECIFIED": "unspecified", "AT_MOST_ONCE": "atMostOnce", "AT_LEAST_ONCE": "atLeastOnce", "EXACTLY_ONCE": "exactlyOnce", "CAUSAL": "causal", "TOTAL_ORDER": "totalOrder", "FIFO_PER_KEY": "fifoPerKey"}},
		{v2.WireTransport(0), "transport", "", "WIRE_TRANSPORT_", "IN_PROCESS_DIRECT", nil},
		{v2.CompositionCombinator(0), "combinator", "", "COMPOSITION_COMBINATOR_", "PIPELINE", nil},
	} {
		each(tc.enum, func(name string, n protoreflect.EnumNumber) {
			key := strings.TrimPrefix(name, tc.prefix)
			local := key == tc.local
			capacity := 8
			switch tc.tag {
			case "locality":
				local = key != "ZERO_COPY_SHARED_MEM"
			case "delivery":
				local = key == "UNSPECIFIED" || key == "AT_MOST_ONCE"
			case "pressure":
				if key == "UNSPECIFIED" || key == "UNBOUNDED" {
					capacity = 0
				}
			}
			l := fmt.Sprintf("({link with %s := %d, capacity := %d} : Link)", tc.tag, n, capacity)
			assert("%s.Known", l)
			assert("decide %s.Local = %t", l, local)
			if tc.meaning != nil {
				expect, found := tc.meaning[key]
				if !found {
					t.Fatalf("missing Lean interpretation for %s", name)
				}
				assert("%s.%s = .%s", l, tc.projection, expect)
			}
			switch tc.tag {
			case "interaction":
				assert("%s.erase.sync = %t", l, key == "SYNC_RPC")
			case "pressure":
				assert("%s.erase.capacity.isSome = %t", l, capacity != 0)
			}
		})
	}
	each(v2.PortDirection(0), func(name string, n protoreflect.EnumNumber) {
		assert("decide (({step with ingress := { ingress with direction := %d }} : Decl).Typed graph) = %t", n, name == "PORT_DIRECTION_IN")
	})
	each(v2.StateAccessMode(0), func(name string, n protoreflect.EnumNumber) {
		assert("decide (({step with stateMode := %d} : Decl).Typed graph) = %t", n, name == "STATE_ACCESS_MODE_STATELESS" || name == "STATE_ACCESS_MODE_SHARED_READ_VIEW" || name == "STATE_ACCESS_MODE_UNSPECIFIED")
	})
	each(v2.ConcurrencyModel(0), func(name string, n protoreflect.EnumNumber) {
		assert("decide (({step with concurrency := %d} : Decl).Typed graph) = %t", n, name == "CONCURRENCY_MODEL_DATAFLOW_PIPELINE")
	})
	each(descriptorpb.FieldDescriptorProto_Type(0), func(name string, n protoreflect.EnumNumber) {
		assert("Wire.Message.partitionKey ⟨\"M\",\"m.proto\",false,[],[{field with kind := %d}]⟩ \"key\" = %t", n, name == "TYPE_STRING")
		assert("decide (({field with kind := %d} : Wire.Field).Resolved ⟨[],[],[]⟩) = %t", n, name != "TYPE_ENUM" && name != "TYPE_GROUP" && name != "TYPE_MESSAGE")
	})
	each(descriptorpb.FieldDescriptorProto_Label(0), func(name string, n protoreflect.EnumNumber) {
		assert("Wire.Message.partitionKey ⟨\"M\",\"m.proto\",false,[],[{field with cardinality := %d}]⟩ \"key\" = %t", n, name != "LABEL_REPEATED")
	})
	for status := 400; status < 600; status++ {
		assert("Faults.rpcCode %d = %d", status, httpstatus.ToGRPCCode(status))
	}
	out.WriteString("end VocabularyTest\n#audit_sfcore\n")
	return out.String()
}
