package workers

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/ctxext"
	"golang.org/x/sync/semaphore"
)

// ActorKernel owns a single writer's state. Handle must honor cancellation.
// Treat messages as immutable after Send and preserve the old state on panic.
type ActorKernel[S, M any] interface {
	Init() S
	Handle(ctx context.Context, state S, msg M) S
}

// ActorRuntime adapts a typed kernel to a local Proto.Actor PID. The kernel
// owns the last completed state across restarts. A failed message is not retried.
type ActorRuntime[S, M any] struct {
	state      S
	kernel     ActorKernel[S, M]
	capacity   int
	dropNewest bool
	slots      *semaphore.Weighted
	intake     context.Context
	reject     context.CancelFunc
	stopped    context.Context
	terminate  context.CancelFunc
	mu         sync.Mutex
	owner      context.Context
	root       *actor.RootContext
	pid        *actor.PID
	ready      chan struct{}
}

// Wrap even nil, batch and system messages as one ordinary application value.
type workerMessage[M any] struct{ value M }

// Payloads can contain private fields and borrowed transaction contexts.
func (workerMessage[M]) IgnoreDeadLetterLogging() {}

func NewActorRuntime[S, M any](kernel ActorKernel[S, M], capacity int) *ActorRuntime[S, M] {
	if capacity <= 0 {
		capacity = 256
	}
	intake, reject := context.WithCancel(context.Background())
	stopped, terminate := context.WithCancel(context.Background())
	return &ActorRuntime[S, M]{
		state: kernel.Init(), kernel: kernel, capacity: capacity,
		slots: semaphore.NewWeighted(int64(capacity)), intake: intake, reject: reject,
		stopped: stopped, terminate: terminate, ready: make(chan struct{}),
	}
}

// Proto.Actor's Bounded.Put has no context. Reserve a slot before sending,
// and release it when Receive begins, excluding the in-flight command.
func (a *ActorRuntime[S, M]) reserve(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.intake.Err() != nil {
		return ErrClosed
	}
	if a.slots.TryAcquire(1) {
		return nil
	}
	if a.dropNewest {
		return ErrQueueFull
	}
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.intake, cancel)
	defer stop()
	if err := a.slots.Acquire(wait, 1); err != nil {
		if a.intake.Err() != nil {
			return ErrClosed
		}
		return err
	}
	return nil
}

// Send waits for the PID or context cancellation and acknowledges admission
// only. Start the runtime before sending. Keep the value immutable after sending.
func (a *ActorRuntime[S, M]) Send(ctx context.Context, msg M) error {
	_, err := a.post(ctx, msg, false)
	return err
}

func (a *ActorRuntime[S, M]) post(ctx context.Context, msg M, reply bool) (actor.Future, error) {
	select {
	case <-a.ready:
	case <-a.intake.Done():
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := a.reserve(ctx); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.intake.Err() != nil || a.pid == nil {
		a.slots.Release(1)
		return nil, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		a.slots.Release(1)
		return nil, err
	}
	if reply {
		return a.root.RequestFuture(a.pid, workerMessage[M]{msg}, -1), nil
	}
	a.root.Send(a.pid, workerMessage[M]{msg})
	return nil, nil
}

func (a *ActorRuntime[S, M]) spawn(ctx context.Context, system *actor.ActorSystem, strategy actor.SupervisorStrategy) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.owner = ctx
	a.root = system.Root
	props := actor.PropsFromFunc(func(c actor.Context) {
		switch msg := c.Message().(type) {
		case workerMessage[M]:
			a.slots.Release(1)
			if c.Sender() != nil {
				defer c.Respond(struct{}{})
			}
			a.state = a.kernel.Handle(ctx, a.state, msg.value)
		case *actor.Stopped:
			a.reject()
			a.mu.Lock()
			a.pid = nil
			a.mu.Unlock()
			a.terminate()
		}
	}, actor.WithGuardian(strategy), actor.WithMailbox(actor.Bounded(a.capacity+1)))
	a.pid = a.root.Spawn(props)
	close(a.ready)
}

// Reserve one physical mailbox slot for Poison, behind all accepted work.
func (a *ActorRuntime[S, M]) drain() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Concurrent shutdowns and retries after a deadline share the single
	// reserved slot. A second Poison could block inside Bounded.Put.
	if a.intake.Err() == nil {
		a.reject()
		if a.pid == nil {
			a.terminate()
		} else {
			a.root.Poison(a.pid)
		}
	}
	return a.stopped.Done()
}

// ErrActorStopped indicates exhaustion of the one-for-one restart budget.
var ErrActorStopped = errors.New("actor stopped before drain")

func Supervisor(maxRestarts, windowSeconds uint32) actor.SupervisorStrategy {
	return actor.NewOneForOneStrategy(int(maxRestarts), time.Duration(windowSeconds)*time.Second, actor.DefaultDecider)
}

type workerMailbox interface {
	spawn(context.Context, *actor.ActorSystem, actor.SupervisorStrategy)
	drain() <-chan struct{}
}

// Each Runtime lazily owns one native ActorSystem. Only standalone
// groups allocate their own. Guardians and restart budgets stay per group.
type protoActorHost struct {
	system *actor.ActorSystem
	failed atomic.Bool
}

type actorLauncher interface {
	launchWith(context.Context, *protoActorHost)
}

func (h *protoActorHost) start() *actor.ActorSystem {
	// Runtime launches registered workers serially under its sync.Once.
	if h.system == nil {
		h.system = actor.NewActorSystem()
		// A guardian may exhaust its budget even while draining.
		h.system.EventStream.Subscribe(func(e any) {
			if failure, ok := e.(*actor.SupervisorEvent); ok && failure.Directive == actor.StopDirective {
				h.failed.Store(true)
			}
		})
	}
	return h.system
}

func (h *protoActorHost) shutdown() error {
	if h.system == nil {
		return nil
	}
	h.system.Shutdown()
	if h.failed.Load() {
		return ErrActorStopped
	}
	return nil
}

type actorGroup struct {
	supervisor actor.SupervisorStrategy
	mailboxes  []workerMailbox
	standalone protoActorHost
	start      sync.Once
	cancel     context.CancelFunc
}

// Supervise registers the guardian and its local mailboxes.
func (rt *Runtime) Supervise(sup actor.SupervisorStrategy, mailboxes ...workerMailbox) {
	rt.Add(&actorGroup{supervisor: sup, mailboxes: mailboxes})
}

func (g *actorGroup) Launch(ctx context.Context) { g.launchWith(ctx, &g.standalone) }

func (g *actorGroup) launchWith(ctx context.Context, host *protoActorHost) {
	g.start.Do(func() {
		ctx, g.cancel = context.WithCancel(ctx)
		for _, mailbox := range g.mailboxes {
			mailbox.spawn(ctx, host.start(), g.supervisor)
		}
	})
}

func (g *actorGroup) Shutdown(ctx context.Context) (err error) {
	// Wait for a concurrent launch or prevent an unused group from spawning.
	g.start.Do(func() {})
	defer func() { err = errors.Join(err, g.standalone.shutdown()) }()
	if g.cancel != nil {
		defer g.cancel()
	}
	drained := make([]<-chan struct{}, len(g.mailboxes))
	for i, mailbox := range g.mailboxes {
		drained[i] = mailbox.drain()
	}
	for _, done := range drained {
		if err := Wait(ctx, done); err != nil {
			return err
		}
	}
	return nil
}

// Raw PIDs cannot reserve a separate Poison slot. Proto.Actor's ring rounds
// capacity up, and a sender inside a full ring cannot be released if the
// guardian stops a suspended actor. Bound admission in the official mailbox
// observer instead. Each expanded batch element uses one slot. System
// messages (including continuations and Stop) always bypass this gate.
type mailboxLimit struct {
	actor.Mailbox
	slots  *semaphore.Weighted
	intake context.Context
	close  context.CancelFunc
}

var _ actor.MailboxMessageObserver = (*mailboxLimit)(nil)
var _ ctxext.ContextExtensionFinalizer = (*mailboxLimit)(nil)

// A failed io.Closer during restart terminates the PID without sending Stop.
// Proto.Actor finalizes extensions on termination, not on a normal restart.
var mailboxLimitID = ctxext.NextContextExtensionID()

func (*mailboxLimit) ExtensionID() ctxext.ContextExtensionID { return mailboxLimitID }
func (m *mailboxLimit) Finalize()                            { m.close() }

func LimitedMailbox(n int) actor.MailboxProducer {
	return func() actor.Mailbox {
		ctx, cancel := context.WithCancel(context.Background())
		m := &mailboxLimit{slots: semaphore.NewWeighted(int64(n)), intake: ctx, close: cancel}
		// No second, uncancelable wait after acquiring the admission slot.
		m.Mailbox = actor.Unbounded(m)()
		return m
	}
}

func (*mailboxLimit) MailboxStarted()            {}
func (*mailboxLimit) MailboxEmpty()              {}
func (*mailboxLimit) MessagePosted(any)          {}
func (*mailboxLimit) MessageReceived(any)        {}
func (*mailboxLimit) MessageProcessed(any, bool) {}
func (m *mailboxLimit) MessagePostedToMailbox(_ any, system bool) {
	if !system {
		_ = m.slots.Acquire(m.intake, 1)
	}
}

func (m *mailboxLimit) RegisterHandlers(invoker actor.MessageInvoker, dispatcher actor.Dispatcher) {
	if ctx, ok := invoker.(actor.Context); ok {
		ctx.Set(m)
	}
	m.Mailbox.RegisterHandlers(limitedInvoker{invoker, m}, dispatcher)
}

type limitedInvoker struct {
	actor.MessageInvoker
	limit *mailboxLimit
}

func (i limitedInvoker) InvokeSystemMessage(msg any) {
	if _, stop := msg.(*actor.Stop); stop {
		i.limit.close()
	}
	i.MessageInvoker.InvokeSystemMessage(msg)
}

func (i limitedInvoker) InvokeUserMessage(msg any) {
	if i.limit.intake.Err() != nil {
		return
	}
	i.limit.slots.Release(1)
	i.MessageInvoker.InvokeUserMessage(msg)
}
