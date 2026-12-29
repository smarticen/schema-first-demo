package archir

import (
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func TestLocalChannelRequiresTheRequestedDeployment(t *testing.T) {
	const goLang = v2.TargetLanguage_TARGET_LANGUAGE_GO
	const tsLang = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	arch := Architecture{CellByFullName: map[string]*Cell{
		"a": {Deployment: DeploymentSpec{Unit: "one", Language: tsLang}},
		"b": {Deployment: DeploymentSpec{Unit: "one", Language: tsLang}},
		"c": {Deployment: DeploymentSpec{Unit: "two", Language: tsLang}},
		"d": {Deployment: DeploymentSpec{Unit: "one", Language: goLang}},
	}}
	for _, tc := range []struct {
		src, dst string
		lang     v2.TargetLanguage
		want     bool
	}{
		{"a", "b", tsLang, true},
		{"a", "b", goLang, false},
		{"a", "c", tsLang, false},
		{"a", "d", tsLang, false},
		{"a", "external", tsLang, true},
		{"external", "d", goLang, true},
		{"external", "d", tsLang, false},
		{"unknown", "a", tsLang, false},
	} {
		ch := Channel{Src: Endpoint{Cell: tc.src}, Dst: Endpoint{Cell: tc.dst}, Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC}
		if arch.IsLocalChannel(&ch, tc.lang) != tc.want {
			t.Errorf("%s -> %s in %v: expected local=%t", tc.src, tc.dst, tc.lang, tc.want)
		}
		ch.Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC
		if arch.IsLocalChannel(&ch, tc.lang) {
			t.Errorf("%s -> %s treated gRPC as a direct call", tc.src, tc.dst)
		}
	}
}
