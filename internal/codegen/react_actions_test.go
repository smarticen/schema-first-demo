package codegen

import (
	"strings"
	"testing"
)

func TestReactActions(t *testing.T) {
	model := projectionModel(t)
	const input = `buttons: {open: "btn primary"}
menu: pop
guarded:
  shelf: {method: app.Reader.Get, as: open, label: 'Open "shelf"'}
  related: {method: Get, as: item, label: 'More <books>'}`
	render := func(raw string) (string, error) {
		data, err := decodeStructuredData([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		model.Data = data
		file, out, err := RenderPreset(ReactActionsPreset, model)
		if err == nil && file != "actions.tsx" {
			t.Errorf("file = %q", file)
		}
		return string(out), err
	}
	text, err := render(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`button("btn primary")`, `services["app.Reader"].method.get`, `"Open \"shelf\""`, `"More \u003cbooks\u003e"`, `ui["open"]`, `Menu.Item`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s", want)
		}
	}
	text, err = render("buttons: {add: btn}\nmenu: flyout")
	if err != nil || strings.Contains(text, "@gen/sdk") {
		t.Errorf("local action generation: %v\n%s", err, text)
	}
	for _, bad := range []string{
		strings.Replace(input, "app.Reader.Get", "Missing", 1),
		strings.Replace(input, "as: open", "as: close", 1),
		strings.Replace(input, "label:", "lable:", 1),
		strings.Replace(input, "open:", "__proto__:", 1),
		"buttons: {item: reserved}\nmenu: flyout",
		"buttons: {}\nmenu: flyout",
	} {
		if _, err = render(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	model.Services[0].Internal = true
	if _, err = render(input); err == nil {
		t.Error("accepted internal service")
	}
	if ESMethod("Constructor") != "constructor$" {
		t.Error("unescaped Protobuf-ES property")
	}
	ct := CustomTemplate{Preset: ReactActionsPreset, Out: "web/catalog"}
	if err := ValidateCustomTemplate(ct); err == nil {
		t.Fatal("expected to require data")
	}
	ct.Data = "actions.yaml"
	if err := ValidateCustomTemplate(ct); err != nil {
		t.Fatal(err)
	}
}
