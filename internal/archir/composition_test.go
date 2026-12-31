package archir

import (
	"reflect"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func TestQueryComposition(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{"inline", ""}, {"chain", ""}, {"join", ""}, {"single", ""},
		{"empty", "exactly one"}, {"both", "exactly one"}, {"chain-limit", "only to join"},
		{"limit", "number of branches"}, {"command", "requires a query"}, {"event", "requires a query"},
		{"transaction", "requires a query"}, {"stream", "public unary"}, {"shared", "at-most-once"},
		{"repeated", "singular message"}, {"oneof", "singular message"}, {"scalar", "singular message"},
		{"missing", "every field"}, {"field", "duplicate join"}, {"provider", "duplicate join"},
		{"unknown", "unary method"}, {"unmarked", "NO_SIDE_EFFECTS"}, {"idempotent", "NO_SIDE_EFFECTS"},
		{"write", "only supports timeout_ms"}, {"input", "expects shop.Item"}, {"output", "field right expects"},
		{"last", "chain returns"}, {"links", "expects shop.Request"}, {"deny", "only supports timeout_ms"},
		{"duplicate", "duplicate needs.rpc"},
	} {
		t.Run(test.name, func(t *testing.T) {
			const list, get = "shop.Reads.List", "shop.Reads.Get"
			q := &v2.QueryComposition{Parallelism: 2, Join: []*v2.QueryComposition_Branch{{Field: "right", Rpc: get}, {Field: "left", Rpc: list}}}
			op := &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY, Compose: q}
			port := &v2.PortOptions{Operation: op}
			files := operationFixture(port)
			caller, provider := files.File[0].Service[0], files.File[1].Service[0]
			needs := &v2.EffectRequirements{Rpc: []string{get}}
			proto.SetExtension(caller.Options, v2.E_Cell, &v2.CellOptions{Needs: needs})
			provider.Options = &pb.ServiceOptions{}
			proto.SetExtension(provider.Options, v2.E_Cell, &v2.CellOptions{Internal: true})
			for _, method := range provider.Method {
				method.Options = &pb.MethodOptions{IdempotencyLevel: pb.MethodOptions_NO_SIDE_EFFECTS.Enum()}
			}
			product := &pb.DescriptorProto{Name: proto.String("Product")}
			for i, name := range []string{"left", "right"} {
				product.Field = append(product.Field, &pb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(int32(i + 1)),
					Label: pb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: pb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".shop.Item")})
			}
			files.File[1].MessageType = append(files.File[1].MessageType, product)
			entry, right := caller.Method[0], provider.Method[1]
			entry.OutputType = proto.String(".shop.Product")
			switch test.name {
			case "inline":
				q.Parallelism = 0
			case "chain", "chain-limit", "last", "links", "single":
				q.Join, q.Parallelism, q.Chain = nil, 0, []string{list, get}
				right.InputType, entry.OutputType = proto.String(".shop.Item"), proto.String(".shop.Item")
				switch test.name {
				case "chain-limit":
					q.Parallelism = 1
				case "last":
					right.OutputType = proto.String(".shop.Request")
				case "links":
					right.InputType = proto.String(".shop.Request")
				case "single":
					q.Chain = q.Chain[:1]
				}
			case "empty":
				q.Join = nil
			case "both":
				q.Chain = []string{list}
			case "limit":
				q.Parallelism = 3
			case "command":
				op.Kind = v2.OperationSpec_KIND_COMMAND
			case "transaction":
				port.Policy = &v2.PolicySpec{Transaction: "tx"}
			case "event":
				port.EmitsEvents = []string{"done"}
			case "stream":
				entry.ServerStreaming = proto.Bool(true)
			case "shared":
				port.Locality = v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM
			case "repeated":
				product.Field[0].Label = pb.FieldDescriptorProto_LABEL_REPEATED.Enum()
			case "oneof":
				product.OneofDecl = []*pb.OneofDescriptorProto{{Name: proto.String("choice")}}
				product.Field[0].OneofIndex = proto.Int32(0)
			case "scalar":
				product.Field[0].TypeName, product.Field[0].Type = nil, pb.FieldDescriptorProto_TYPE_STRING.Enum()
			case "missing":
				q.Join, q.Parallelism = q.Join[:1], 0
			case "field":
				q.Join[1].Field = "right"
			case "provider":
				q.Join[1].Rpc = get
			case "unknown":
				q.Join[0].Rpc = "shop.Reads.Find"
			case "unmarked":
				right.Options.IdempotencyLevel = nil
			case "idempotent":
				right.Options.IdempotencyLevel = pb.MethodOptions_IDEMPOTENT.Enum()
			case "write":
				proto.SetExtension(right.Options, v2.E_Port, &v2.PortOptions{EmitsEvents: []string{"done"}})
			case "deny":
				proto.SetExtension(right.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Permissions: []string{"restricted"}}}})
			case "input":
				right.InputType = proto.String(".shop.Item")
			case "output":
				right.OutputType = proto.String(".shop.Request")
			case "duplicate":
				needs.Rpc = append(needs.Rpc, get)
			}
			arch, err := Build(files)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("want %q, got %v", test.want, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			cell := arch.CellByFullName["shop.Catalog"]
			plan := arch.InputOperations()[0].Compose
			if plan == nil || plan != cell.Queries["CreateItem"] || !reflect.DeepEqual(cell.Needs.Rpc, []string{get, list}) ||
				!cell.EffectOnly("shop.Reads") || plan.Calls[0].RPC != list || plan.Calls[0].Input != "shop.Request" || plan.Calls[0].Output != "shop.Item" ||
				plan.Parallelism != max(1, q.Parallelism) || (plan.Shape == "join") != (len(q.Join) > 0) {
				t.Fatalf("inconsistent query plan: %+v, needs: %+v", plan, cell.Needs)
			}
			if n := len(needs.Rpc); n != 1 {
				t.Fatalf("mutated source: %+v", needs)
			}
		})
	}
}
