package workers

import (
	"context"
	"errors"
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

// A local writer borrows the request's transaction until Handle exits.
// Cancellation can abandon queued commands, but cannot race a running write.
type localWrite[M any] struct {
	once  sync.Once
	ctx   context.Context
	value M
	err   error
}

type writeKernel[M any] func(context.Context, M) error

func (writeKernel[M]) Init() struct{} { return struct{}{} }

func (fn writeKernel[M]) Handle(owner context.Context, state struct{}, cmd *localWrite[M]) struct{} {
	cmd.once.Do(func() {
		ctx, cancel := context.WithCancel(cmd.ctx)
		defer cancel()
		stop := context.AfterFunc(owner, cancel)
		defer stop()
		if err := ctx.Err(); err != nil {
			cmd.err = err
			return
		}
		if err := owner.Err(); err != nil {
			cmd.err = err
			return
		}
		cmd.err = fn(ctx, cmd.value)
	})
	return state
}

func acknowledgedWriter[M any](a *ActorRuntime[struct{}, *localWrite[M]]) func(context.Context, M) error {
	return func(ctx context.Context, value M) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		cmd := &localWrite[M]{ctx: ctx, value: value, err: errors.New("actor write interrupted")}
		reply, err := a.post(ctx, cmd, true)
		if err != nil {
			return err
		}
		wait, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(a.stopped, cancel)
		defer stop()
		// A timed-out shutdown cancels the owner before a blocked handler
		// can finish and let the actor process its queued Poison message.
		release := context.AfterFunc(a.owner, cancel)
		defer release()
		_, err = actor.ResultWithContext(wait, reply)
		if err != nil {
			// A canceled Future does not cancel the recipient in Proto.Actor.
			// Fence the borrowed transaction and release the Future's process.
			cmd.once.Do(func() { cmd.err = ErrClosed })
			a.root.Stop(reply.PID())
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return cmd.err
	}
}

// RegisterWriter holds the caller's transaction until the local writer finishes.
func RegisterWriter[M any](rt *Runtime, strategy actor.SupervisorStrategy, capacity int, write func(context.Context, M) error) func(context.Context, M) error {
	box := NewActorRuntime(writeKernel[M](write), capacity)
	rt.Supervise(strategy, box)
	return acknowledgedWriter(box)
}
