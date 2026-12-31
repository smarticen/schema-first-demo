package codegen

import (
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// RPCPlan describes the built-in server projection, independent of any edits
// to generated stubs. A transaction label alone never selects a wrapper.
type RPCPlan struct {
	RPC                string `json:"rpc"`
	Input              string `json:"input"`
	Output             string `json:"output"`
	ClientStream       bool   `json:"client_stream"`
	ServerStream       bool   `json:"server_stream"`
	Handler            string `json:"handler"`
	Transaction        string `json:"transaction,omitempty"`
	TransactionWrapped bool   `json:"transaction_wrapped"`
}

// PlanRPC starts with the application-owned method shared by both targets.
// Only the backend that selects an implementation can replace Handler.
func PlanRPC(md protoreflect.MethodDescriptor) RPCPlan {
	port, _ := sfopts.GetPortOptions(md)
	return RPCPlan{
		RPC:   "/" + string(md.Parent().FullName()) + "/" + string(md.Name()),
		Input: string(md.Input().FullName()), Output: string(md.Output().FullName()),
		ClientStream: md.IsStreamingClient(), ServerStream: md.IsStreamingServer(),
		Handler: "application", Transaction: port.GetPolicy().GetTransaction(),
	}
}
