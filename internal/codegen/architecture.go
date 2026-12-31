package codegen

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"

	"schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// Mailbox selects the one asynchronous input that can own this actor's
// queue. RPCs and output ports have their own transport policies.
func (s *ServiceModel) Mailbox() archir.MailboxSpec {
	fallback, _ := archir.BackpressureSpec{}.Mailbox()
	var input *archir.PortDecl
	for i := range s.Cell.Ports {
		port := &s.Cell.Ports[i]
		if port.Direction != sfarchv2.PortDirection_PORT_DIRECTION_IN || port.RPC != "" ||
			(port.Interaction != sfarchv2.InteractionKind_INTERACTION_KIND_UNSPECIFIED && port.Interaction != sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE) {
			continue
		}
		if input != nil {
			fmt.Fprintf(os.Stderr, "[codegen] %s has multiple input ports; the generic mailbox uses blocking defaults, route each port in application code\n", s.FullName)
			return fallback
		}
		input = port
	}
	if input == nil {
		input = s.Cell.LocalCommand()
	}
	if input == nil {
		return fallback
	}
	if mailbox, ok := input.Backpressure.Mailbox(); ok {
		return mailbox
	}
	fmt.Fprintf(os.Stderr, "[codegen] %s.%s requires custom wiring for %s; the generic mailbox uses blocking defaults\n", s.FullName, input.Name, input.Backpressure.Kind)
	return fallback
}

// The IR creates a synthetic sync channel for any unbound depends_on. Explicit
// remote transports suppress that channel and must never become Wire arguments.
func projectRPCs(arch *archir.Architecture, goOnly bool) (map[[2]string]bool, []*archir.Channel) {
	if !goOnly {
		return nil, nil
	}
	local := make(map[[2]string]bool)
	var remote []*archir.Channel
	for _, ch := range arch.Channels {
		if ch.Interaction != sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC {
			continue
		}
		src := arch.CellByFullName[ch.Src.Cell]
		if src == nil || src.Deployment.Language != sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO {
			continue
		}
		if arch.IsLocalChannel(ch, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO) {
			local[[2]string{ch.Src.Cell, ch.Dst.Cell}] = true
		} else {
			remote = append(remote, ch)
		}
	}
	return local, remote
}

func (p *ProjectModel) generateArchitecture(out GoOutput, dir string) error {
	if err := p.validateRingConstructors(); err != nil {
		return err
	}
	behaviors, err := p.GoBehaviors()
	if err != nil {
		return err
	}
	effects, err := p.goEffects()
	if err != nil {
		return err
	}
	runtime := p.HasArchRuntime()
	if p.components && !runtime && len(behaviors) == 0 && len(effects.Consumers) == 0 {
		return fmt.Errorf("components=true: no Go workers, behaviors or effects to generate in the selected inputs")
	}
	for _, file := range []struct {
		name, dest string
		enabled    bool
	}{
		{"arch_runtime", "arch_runtime_gen.go", runtime},
		{"arch_lifecycle", "arch_lifecycle_gen.go", runtime},
		{"arch_contract_test", "arch_contract_gen_test.go", runtime},
		{"arch_dispatch", "arch_dispatch_gen.go", len(p.LocalDispatches) != 0},
		{"arch_behavior", "arch_behavior_gen.go", len(behaviors) != 0},
		{"arch_behavior_test", "arch_behavior_gen_test.go", len(behaviors) != 0},
		{"arch_effects", "arch_effects_gen.go", len(effects.Consumers) != 0 || p.Bindings != nil && p.Bindings.TransactionEffect != ""},
		{"arch_effects_test", "arch_effects_gen_test.go", len(effects.Consumers) != 0},
		{"embedding_effect", "embedding_effect_gen.go", effects.Embeddings},
	} {
		enabled := file.enabled
		name := file.dest
		if !p.components {
			name = "internal/biz/" + name
		}
		if out.Emit == nil {
			path := out.path(name)
			existing, err := os.ReadFile(path)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			owned := bytes.HasPrefix(existing, []byte(generatedHeader))
			if !enabled && owned {
				if err := os.Remove(path); err != nil {
					return err
				}
			}
			if enabled && err == nil && !owned {
				return fmt.Errorf("refusing to replace hand-written file %s", path)
			}
		}
		if !enabled {
			continue
		}
		var data any = p
		switch file.name {
		case "arch_behavior", "arch_behavior_test":
			data = behaviorView{p, behaviors}
		case "arch_effects", "arch_effects_test", "embedding_effect":
			data = effects
		}
		raw, err := RenderTemplate(dir, "go/"+file.name+".go.tmpl", data)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(raw, []byte(generatedHeader)) {
			raw = append([]byte(generatedHeader), raw...)
		}
		// Standalone workers can share a resource with unrelated services.
		// Check actual declarations, not the application filename namespace.
		if p.components {
			parsed, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.DeclarationErrors)
			if err != nil {
				return err
			}
			if parsed.Name.Name != p.Package() {
				return fmt.Errorf("%s: expected package %s, got %s", name, p.Package(), parsed.Name)
			}
		}
		if err := out.writeGo(name, raw); err != nil {
			return err
		}
	}
	return nil
}

func (p *ProjectModel) validateRingConstructors() error {
	seen := make(map[string]string)
	for _, ch := range p.RingBufferChannels() {
		name := "New" + p.ChannelGoName(ch) + "RingBuffer"
		if !token.IsIdentifier(name) {
			return fmt.Errorf("channel %q generates an invalid Go constructor %q", ch.ID, name)
		}
		if prev, exists := seen[name]; exists {
			return fmt.Errorf("channels %q and %q both generate %s", prev, ch.ID, name)
		}
		seen[name] = ch.ID
	}
	return nil
}
