package codegen

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/compiler/protogen"
)

// ActorBinding holds the Protobuf types and policy for a Proto.Actor mailbox.
// The generic constructors remain available for application-defined routing.
type ActorBinding struct {
	Service              *ServiceModel
	State, Input, Getter string
	Shards               uint32
	archir.MailboxSpec
}

// GoWriter acknowledges the local write before returning the borrowed context.
type GoWriter struct {
	Service *ServiceModel
	Input   string
}

// GoSubscriber connects the selected Protobuf event to one local mailbox.
type GoSubscriber struct {
	Service      *ServiceModel
	Input, Event string
	archir.MailboxSpec
}

// GoStage has a typed input. With no output port, the caller chooses
// its result type and the certificate makes no claim about that result.
type GoStage struct {
	Service *ServiceModel
	Input   string
	archir.MailboxSpec
}

func (p *ProjectModel) projectActors(messages map[string]*protogen.Message, typeName func(string) (string, error)) error {
	routed := map[string]bool{}
	for _, ch := range p.Arch.Channels {
		if !ch.Synthetic {
			routed[ch.Src.Cell], routed[ch.Dst.Cell] = true, true
		}
	}
	seen := map[string]string{}
	claim := func(name, service string) error {
		if prev := seen[name]; prev != "" {
			return fmt.Errorf("services %s and %s both generate %s", prev, service, name)
		}
		seen[name] = service
		return nil
	}
	for _, s := range p.Services {
		cell := s.Cell
		if cell == nil || !cell.Internal || !cell.HasArchV2 || cell.PipelineDispatch != nil {
			continue
		}
		if port := p.Arch.LocalSubscription(cell); port != nil {
			if err := claim("Register"+s.Resource+"Subscriber", s.FullName); err != nil {
				return err
			}
			input, err := typeName(port.MessageType)
			if err != nil {
				return err
			}
			queue, _ := port.Backpressure.Mailbox()
			p.LocalSubscribers = append(p.LocalSubscribers, GoSubscriber{Service: s, Input: input, Event: port.MessageType, MailboxSpec: queue})
			continue
		}
		// An application may route events to this RPC itself. The generated
		// command acknowledges one local call, never an entire remote channel.
		if command := cell.LocalWriter(); command != nil {
			if err := claim("Register"+s.Resource+"Writer", s.FullName); err != nil {
				return err
			}
			input, err := typeName(command.MessageType)
			if err != nil {
				return err
			}
			p.LocalWriters = append(p.LocalWriters, GoWriter{Service: s, Input: strings.TrimPrefix(input, "*")})
			continue
		}
		if routed[s.FullName] {
			continue
		}
		if p.Arch.LocalPoller(cell) {
			if err := claim("New"+s.Resource+"Poller", s.FullName); err != nil {
				return err
			}
			p.LocalPollers = append(p.LocalPollers, s)
			continue
		}
		mailbox, err := cell.LocalWorker()
		if err != nil {
			switch cell.Concurrency.Model {
			case v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER:
				p.PipelineWarnings = append(p.PipelineWarnings, fmt.Sprintf("[WARN] Go cell %s needs custom wiring: %v", s.FullName, err))
			}
			continue
		}
		input := cell.Ports[0].MessageType
		if cell.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE {
			if err := claim("New"+s.Resource+"CellStage", s.FullName); err != nil {
				return err
			}
			name, err := typeName(input)
			if err != nil {
				return err
			}
			p.LocalStages = append(p.LocalStages, GoStage{Service: s, Input: name, MailboxSpec: mailbox})
			continue
		}
		a := ActorBinding{Service: s, MailboxSpec: mailbox, Shards: 1}
		if cell.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED {
			msg := messages[strings.TrimPrefix(input, ".")]
			if msg == nil {
				return fmt.Errorf("unknown actor input %q", input)
			}
			if key := cell.ShardKey(msg.Desc); key != nil {
				a.Getter, _ = msg.Fields[key.Index()].MethodName("Get")
			}
			if a.Getter == "" {
				p.PipelineWarnings = append(p.PipelineWarnings, fmt.Sprintf("[WARN] Go cell %s needs a singular string partition key or custom routing", s.FullName))
				continue
			}
			a.Shards = s.ShardCount()
		}
		if err := claim("New"+s.Resource+"Mailbox", s.FullName); err != nil {
			return err
		}
		a.Input, err = typeName(input)
		if err != nil {
			return err
		}
		state, err := typeName(cell.State.StateMessage)
		if err != nil {
			return err
		}
		a.State = strings.TrimPrefix(state, "*")
		p.LocalActors = append(p.LocalActors, a)
	}
	return nil
}

func (s *ServiceModel) NativeActorProps() bool { return s.Cell.NativeActorProps() }
