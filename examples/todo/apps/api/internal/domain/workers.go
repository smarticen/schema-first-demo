package domain

import (
	"context"
	"fmt"
	"sync"

	"buf.build/go/protovalidate"
	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/workers"
	"github.com/asynkron/protoactor-go/actor"
	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/protobuf/proto"
)

var workerValidator = sync.OnceValues(func() (protovalidate.Validator, error) {
	return protovalidate.New(protovalidate.WithFailFast(),
		// Compile event and writer constraints during registration. A short
		// post-commit admission deadline must not pay for first use of CEL.
		protovalidate.WithMessages(
			(*todov1.TodoCreatedEvent)(nil),
		),
	)
})

func validateWorkerMessage[T proto.Message](msg T) error {
	if !msg.ProtoReflect().IsValid() {
		return fmt.Errorf("nil worker message %T", msg)
	}
	if err := fieldbehavior.ValidateRequiredFields(msg); err != nil {
		return err
	}
	validator, err := workerValidator()
	if err != nil {
		return err
	}
	return validator.Validate(msg)
}

// NewAuditProps configures a native Proto.Actor producer for an existing
// ActorSystem. The raw PID uses blocking admission. Use the typed adapter for
// cancelable sends, request validation and coordinated shutdown.
func NewAuditProps(produce actor.Producer) *actor.Props {
	return actor.PropsFromProducer(produce,
		actor.WithGuardian(workers.Supervisor(5, 60)),
		actor.WithMailbox(workers.LimitedMailbox(256)))
}

// NewAuditSupervisor supervises the task-created subscriber.
// Pass zero for the schema mailbox capacity (256).
// Register both results with rt.Supervise(supervisor, actor).
func NewAuditSupervisor[S, M any](kernel workers.ActorKernel[S, M], mailboxCapacity int) (actor.SupervisorStrategy, *workers.ActorRuntime[S, M]) {
	sup := workers.Supervisor(5, 60)
	if mailboxCapacity <= 0 {
		mailboxCapacity = 256
	}
	rt := workers.NewActorRuntime(kernel, mailboxCapacity)
	return sup, rt
}

// A domain event is acknowledged on admission, independently of the
// publisher's transaction. State advances only on a completed handler.
type subscriptionState[S any] struct {
	value S
	phase string
}
type subscription[S any, M proto.Message] struct {
	initial subscriptionState[S]
	event   string
	step    func(string, string, ...string) (string, error)
	apply   func(context.Context, S, M) S
}

func (k subscription[S, M]) Init() subscriptionState[S] { return k.initial }
func (k subscription[S, M]) Handle(ctx context.Context, state subscriptionState[S], event M) subscriptionState[S] {
	if k.step != nil {
		next, err := k.step(state.phase, k.event)
		if err != nil {
			panic(err)
		} // generation requires a total deterministic graph
		state.phase = next
	}
	state.value = k.apply(ctx, state.value, event)
	return state
}

const AuditEventName = "todo.v1.TodoCreatedEvent"

// SubscribeTodoCreated subscribes a Proto.Actor single writer.
// The publisher selects the transaction boundary and handles admission errors.
func SubscribeTodoCreated[S any](rt *workers.Runtime, events *EventBus, initial S, apply func(context.Context, S, *todov1.TodoCreatedEvent) S) {
	if _, err := workerValidator(); err != nil {
		rt.Fail(err)
		return
	}
	kernel := subscription[S, *todov1.TodoCreatedEvent]{
		initial: subscriptionState[S]{value: initial, phase: AuditInitialState},
		step:    AuditStep,
		event:   AuditEventName, apply: apply,
	}
	sup, box := NewAuditSupervisor(kernel, 256)
	rt.Supervise(sup, box)
	events.Subscribe(kernel.event, func(ctx context.Context, raw any) error {
		event, ok := raw.(*todov1.TodoCreatedEvent)
		if !ok || event == nil {
			return fmt.Errorf("%s: unexpected event %T", kernel.event, raw)
		}
		if err := validateWorkerMessage(event); err != nil {
			return err
		}
		return box.Send(ctx, proto.CloneOf(event))
	})
}
