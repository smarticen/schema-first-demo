package domain

import (
	"context"
	"fmt"

	"github.com/qmuntal/stateless"
)

// Configure each graph once. Each synchronous Fire owns a separate state slot.
// No actor state, database handle or effect is shared between invocations.
type behaviorSlot struct{}

func newBehaviorMachine() *stateless.StateMachine {
	return stateless.NewStateMachineWithExternalStorage(
		func(ctx context.Context) (stateless.State, error) {
			return *ctx.Value(behaviorSlot{}).(*string), nil
		},
		func(ctx context.Context, value stateless.State) error {
			*ctx.Value(behaviorSlot{}).(*string) = value.(string)
			return nil
		}, stateless.FiringImmediate)
}

func behaviorStep(machine *stateless.StateMachine, from, event string, target []string) (string, error) {
	if len(target) > 1 {
		return from, fmt.Errorf("event %q accepts at most one target", event)
	}
	next := from
	ctx := context.WithValue(context.Background(), behaviorSlot{}, &next)
	var err error
	if len(target) == 1 {
		err = machine.FireCtx(ctx, event, target[0])
	} else {
		err = machine.FireCtx(ctx, event)
	}
	if err != nil {
		return from, err
	}
	if len(target) == 1 && target[0] != next {
		return from, fmt.Errorf("event %q in %q cannot reach %q", event, from, target[0])
	}
	return next, nil
}
