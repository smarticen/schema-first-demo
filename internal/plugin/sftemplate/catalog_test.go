package sftemplate

import (
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/compiler/protogen"
)

func TestPresetPluginPreflight(t *testing.T) {
	for _, tc := range []struct{ param, want string }{
		{"", "preset=<" + strings.Join(codegen.DescriptorPresetNames(), "|") + ">"},
		{"preset=sqlc-adapters,data=missing.yaml", "requires project generation"},
		{"preset=react-actions", "requires data"},
		{"preset=mcp,data=missing.yaml", "cannot combine preset with data"},
	} {
		gen, err := (protogen.Options{}).New(syntheticMCPRequest(tc.param))
		if err != nil {
			t.Fatal(err)
		}
		if err := Generate(gen); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: want %q, got %v", tc.param, tc.want, err)
		}
	}
}
