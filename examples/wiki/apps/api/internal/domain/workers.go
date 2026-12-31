package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"example.com/wiki/internal/workers"
	"github.com/asynkron/protoactor-go/actor"
	"github.com/reugn/go-streams/extension"
	"github.com/reugn/go-streams/flow"
)

// NewAuditProps configures a native Proto.Actor producer for an existing
// ActorSystem. The raw PID uses blocking admission. Use the typed adapter for
// cancelable sends, request validation and coordinated shutdown.
func NewAuditProps(produce actor.Producer) *actor.Props {
	return actor.PropsFromProducer(produce,
		actor.WithGuardian(workers.Supervisor(5, 60)),
		actor.WithMailbox(workers.LimitedMailbox(64)))
}

// NewAuditSupervisor supervises the local audit writer.
// Pass zero for the schema mailbox capacity (64).
// Register both results with rt.Supervise(supervisor, actor).
func NewAuditSupervisor[S, M any](kernel workers.ActorKernel[S, M], mailboxCapacity int) (actor.SupervisorStrategy, *workers.ActorRuntime[S, M]) {
	sup := workers.Supervisor(5, 60)
	if mailboxCapacity <= 0 {
		mailboxCapacity = 64
	}
	rt := workers.NewActorRuntime(kernel, mailboxCapacity)
	return sup, rt
}

// AuditCommand is used only inside the Wiki process.
type AuditCommand struct {
	SpaceID, Actor, Action, TargetID string
}

// RegisterAuditWriter binds an in-process append to its declared input.
// The caller decides whether a failed acknowledgement aborts its transaction.
func RegisterAuditWriter(rt *workers.Runtime, write func(context.Context, *AuditCommand) error) func(context.Context, *AuditCommand) error {
	send := workers.RegisterWriter(rt, workers.Supervisor(5, 60), 64, write)
	return func(ctx context.Context, cmd *AuditCommand) error {
		if cmd == nil {
			return errors.New("nil audit command")
		}
		return send(ctx, cmd)
	}
}

// LocalPipeline runs a bounded chain of go-streams worker pools. A single
// response destination follows the request through every stage. Only references
// cross the queues. Handlers must release the input before returning.
type LocalPipeline[In, Out any] struct {
	in        *workerQueue[any]
	done      chan struct{}
	start     sync.Once
	interrupt context.CancelFunc
	build     func(pipelineLink[In, Out], func())
}

type pipelineJob[In, Out any] struct {
	ctx     context.Context
	value   In
	reply   chan pipelineResult[Out]
	lease   *sync.Mutex
	respond func(pipelineResult[Out])
}

type pipelineResult[Out any] struct {
	value Out
	err   error
}

func (job pipelineJob[In, Out]) finish(result pipelineResult[Out]) {
	if job.respond != nil {
		job.respond(result)
		return
	}
	job.reply <- result
}

// Each link carries the current input type and the caller's final reply type.
type pipelineLink[In, Out any] struct {
	data        chan any
	waiting     <-chan struct{}
	interrupted context.Context
}

func newLocalPipeline[In, Out any](capacity int, build func(pipelineLink[In, Out], func())) *LocalPipeline[In, Out] {
	return &LocalPipeline[In, Out]{in: newWorkerQueue[any](capacity), done: make(chan struct{}), build: build}
}

func (p *LocalPipeline[In, Out]) Launch(context.Context) {
	p.start.Do(func() {
		in := pipelineLink[In, Out]{data: p.in.data, waiting: p.in.waiting}
		// The caller that lazily starts a shared pipeline cannot own its lifetime.
		in.interrupted, p.interrupt = context.WithCancel(context.Background())
		p.build(in, func() { close(p.done) })
	})
}

// A canceled caller may reclaim the input only after the active kernel exits.
// Queued work observes cancellation before dereferencing the input.
func pipelineApply[In, Mid, Out any](job pipelineJob[In, Out], interrupted context.Context, fn func(context.Context, In) (Mid, error)) (value Mid, err error) {
	if job.lease != nil {
		job.lease.Lock()
		defer job.lease.Unlock()
	}
	if err = job.ctx.Err(); err != nil {
		return
	}
	if interrupted != nil {
		var cancel context.CancelFunc
		job.ctx, cancel = context.WithCancel(job.ctx)
		defer cancel()
		unsubscribe := context.AfterFunc(interrupted, cancel)
		defer unsubscribe()
		// AfterFunc schedules asynchronously. Skip queued work immediately.
		if err = interrupted.Err(); err != nil {
			return
		}
	}
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("pipeline transform panic: %v", cause)
		}
	}()
	value, err = fn(job.ctx, job.value)
	if err == nil {
		err = job.ctx.Err()
	}
	return
}

func pipelineMap[In, Mid, Out any](from pipelineLink[In, Out], workers int, fn func(context.Context, In) (Mid, error), emit func(pipelineJob[In, Out], Mid), done func()) {
	// Emit directly to the bounded queue or caller. The stream output
	// carries only the completion signal, avoiding a second send per item.
	stage := extension.NewChanSource(from.data).Via(flow.NewFlatMap(func(job pipelineJob[In, Out]) []struct{} {
		if from.waiting != nil {
			<-from.waiting
		}
		value, err := pipelineApply(job, from.interrupted, fn)
		if err != nil {
			job.finish(pipelineResult[Out]{err: err})
		} else {
			emit(job, value)
		}
		return nil
	}, workers))
	go func() {
		<-stage.Out()
		// Only close the next input after all upstream workers exit.
		done()
	}()
}

func pipelineNext[In, Mid, Out any](from pipelineLink[In, Out], workers, capacity int, fn func(context.Context, In) (Mid, error)) pipelineLink[Mid, Out] {
	// A blocking intermediate link can use ChanSource's forwarding slot.
	next := pipelineLink[Mid, Out]{data: make(chan any, capacity-1), interrupted: from.interrupted}
	pipelineMap(from, workers, fn, func(job pipelineJob[In, Out], value Mid) {
		select {
		case next.data <- pipelineJob[Mid, Out]{ctx: job.ctx, value: value, reply: job.reply, lease: job.lease, respond: job.respond}:
		case <-job.ctx.Done():
			job.finish(pipelineResult[Out]{err: job.ctx.Err()})
		case <-from.interrupted.Done():
			job.finish(pipelineResult[Out]{err: from.interrupted.Err()})
		}
	}, func() { close(next.data) })
	return next
}

func (in pipelineLink[In, Out]) finish(workers int, fn func(context.Context, In) (Out, error), done func()) {
	pipelineMap(in, workers, fn, func(job pipelineJob[In, Out], value Out) {
		job.finish(pipelineResult[Out]{value: value})
	}, done)
}

// IgnoreDeadLetterLogging keeps late results private when the Future has timed out.
func (pipelineResult[Out]) IgnoreDeadLetterLogging() {}

// TryDispatch starts a job from a native Proto.Actor turn without blocking the
// mailbox. Supply an immutable input and a predicate checking task identity and
// revision. Only the current actor instance can run current and complete.
// A full queue rejects immediately. Stale, restarted and stopped turns receive
// no callback. Pipeline cleanup must not depend on a callback being delivered.
func (p *LocalPipeline[In, Out]) TryDispatch(c actor.Context, timeout time.Duration, value In, current func() bool, complete func(Out, error)) error {
	if timeout <= 0 || current == nil || complete == nil {
		return errors.New("pipeline dispatch requires a timeout, a freshness check and a completion handler")
	}
	lifetime := actor.LifetimeContext(c)
	if err := lifetime.Err(); err != nil {
		return err
	}
	p.Launch(lifetime)
	// Workers hold the thread-safe root and the Future PID, never actor.Context.
	system := c.ActorSystem()
	future := actor.NewFuture(system, timeout)
	root, pid := system.Root, future.PID()
	ctx, cancel := context.WithTimeout(lifetime, timeout)
	job := pipelineJob[In, Out]{ctx: ctx, value: value, respond: func(r pipelineResult[Out]) {
		cancel()
		root.Send(pid, r)
	}}
	if err := p.in.send(ctx, job, true); err != nil {
		cancel()
		root.Stop(pid)
		return err
	}
	c.ReenterAfter(future, func(value any, err error) {
		cancel()
		if !current() {
			return
		}
		if err != nil {
			var zero Out
			if errors.Is(err, actor.ErrTimeout) {
				err = context.DeadlineExceeded
			}
			complete(zero, err)
			return
		}
		result := value.(pipelineResult[Out])
		complete(result.value, result.err)
	})
	return nil
}

// Call blocks on bounded intake. On cancellation a context-aware kernel
// must return before its caller can safely reuse the same memory.
func (p *LocalPipeline[In, Out]) Call(ctx context.Context, value In) (Out, error) {
	var zero Out
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	p.Launch(ctx)
	job := pipelineJob[In, Out]{ctx: ctx, value: value, reply: make(chan pipelineResult[Out], 1)}
	if ctx.Done() != nil {
		job.lease = new(sync.Mutex)
	}
	nonblocking := false
	if err := p.in.send(ctx, job, nonblocking); err != nil {
		return zero, err
	}
	select {
	case result := <-job.reply:
		return result.value, result.err
	case <-ctx.Done():
		if job.lease != nil {
			job.lease.Lock()
			job.lease.Unlock()
		}
		return zero, ctx.Err()
	}
}

func (p *LocalPipeline[In, Out]) Close() {
	p.Launch(context.Background())
	p.in.close()
}

func (p *LocalPipeline[In, Out]) Shutdown(ctx context.Context) error {
	p.Close()
	// First drain normally. If the wait expires, signal active kernels and
	// skip queued work. A later successful Shutdown confirms buffer release.
	defer p.interrupt()
	return workers.Wait(ctx, p.done)
}

// PipelineStage also offers batch Submit/NextContext. Consume results while sending
// large batches to keep the number of outstanding responses bounded.
type PipelineStage[In, Out any] struct {
	*LocalPipeline[In, Out]
	out         chan pipelineResult[Out]
	pending     chan struct{}
	parallelism int
}

// Parallelism is the effective number of stage workers. A scheduler can
// bound concurrent calls without duplicating the declared worker count.
func (p *PipelineStage[In, Out]) Parallelism() int { return p.parallelism }

func NewContextPipelineStage[In, Out any](bufferSize, parallelism int, fn func(context.Context, In) (Out, error)) *PipelineStage[In, Out] {
	if bufferSize <= 0 {
		bufferSize = 64
	}
	workers := max(1, parallelism)
	out := make(chan pipelineResult[Out], bufferSize)
	p := newLocalPipeline(bufferSize, func(in pipelineLink[In, Out], done func()) {
		in.finish(workers, fn, func() { close(out); done() })
	})
	return &PipelineStage[In, Out]{LocalPipeline: p, out: out, pending: make(chan struct{}, bufferSize), parallelism: workers}
}

// Submit reserves space for the response so shutdown can drain abandoned
// batches. The stage owns the input until completion, even on cancellation.
func (p *PipelineStage[In, Out]) Submit(ctx context.Context, value In) error {
	p.Launch(ctx)
	select {
	case p.pending <- struct{}{}:
	case <-p.in.stop:
		return workers.ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	job := pipelineJob[In, Out]{ctx: ctx, value: value, reply: p.out}
	if err := p.in.send(ctx, job, false); err != nil {
		<-p.pending
		return err
	}
	return nil
}

// NextContext returns one completion per accepted Submit, including errors.
// Canceling a wait does not cancel the submitted job or release its input.
func (p *PipelineStage[In, Out]) NextContext(ctx context.Context) (Out, error) {
	var zero Out
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	select {
	case result, open := <-p.out:
		if !open {
			return zero, io.EOF
		}
		<-p.pending
		return result.value, result.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// Each tick starts a scan only after the previous one has drained. Ticker
// coalesces missed ticks, so slow consumers cannot accumulate a work backlog.
type pipelinePoller struct {
	run    func(context.Context)
	cancel context.CancelFunc
	done   chan struct{}
}

func (w *pipelinePoller) Launch(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	go func() { defer close(w.done); w.run(ctx) }()
}

func (w *pipelinePoller) Shutdown(ctx context.Context) error {
	w.cancel()
	return workers.Wait(ctx, w.done)
}

// go-streams runs the expensive step in parallel. Only the caller updates
// checkpoints. Failed items never reach accept or prevent successful siblings.
func pollBatch[I, O any](ctx context.Context, items []I, parallelism int, apply func(context.Context, I) (O, error), accept func(O)) error {
	if len(items) == 0 {
		return nil
	}
	stage := flow.NewMap(func(job pipelineJob[I, O]) pipelineResult[O] {
		// The poller already owns and cancels the batch context on shutdown.
		v, err := pipelineApply(job, nil, apply)
		return pipelineResult[O]{v, err}
	}, min(parallelism, len(items)))
	go func() {
		defer close(stage.In())
		for _, item := range items {
			select {
			case <-ctx.Done():
				return
			case stage.In() <- pipelineJob[I, O]{ctx: ctx, value: item}:
			}
		}
	}()
	var first error
	// Always consume to EOF, including during cancellation.
	for raw := range stage.Out() {
		result := raw.(pipelineResult[O])
		if result.err != nil {
			if first == nil {
				first = result.err
			}
		} else if ctx.Err() == nil {
			accept(result.value)
		}
	}
	return first
}

func newPipelinePoller[I, O any](interval time.Duration, parallelism int, load func(context.Context) ([]I, error), apply func(context.Context, I) (O, error), accept func(O), report func(error)) workers.Stage {
	return &pipelinePoller{done: make(chan struct{}), run: func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			batch, err := load(ctx)
			if err == nil {
				err = pollBatch(ctx, batch, parallelism, apply, accept)
			}
			if ctx.Err() != nil {
				return
			}
			report(err)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}}
}

// NewEmbeddingIndexPoller scans immediately and every 1000 ms.
// Supply a bounded snapshot, work per item, serial checkpoint and batch status.
func NewEmbeddingIndexPoller[I, O any](load func(context.Context) ([]I, error), apply func(context.Context, I) (O, error), accept func(O), report func(error)) workers.Stage {
	return newPipelinePoller(1000*time.Millisecond, 2, load, apply, accept, report)
}

// NewCompilerPipeline is a generic 8-worker adapter for
// application routing. Only a LocalPipeline binds a declared chain.
func NewCompilerPipeline[In, Out any](bufferSize int, fn func(context.Context, In) (Out, error)) *PipelineStage[In, Out] {
	if bufferSize <= 0 {
		bufferSize = 64
	}
	return NewContextPipelineStage(bufferSize, 8, fn)
}

// NewEmbeddingIndexPipeline is a generic 2-worker adapter for
// application routing. Only a LocalPipeline binds a declared chain.
func NewEmbeddingIndexPipeline[In, Out any](bufferSize int, fn func(context.Context, In) (Out, error)) *PipelineStage[In, Out] {
	return NewContextPipelineStage(bufferSize, 2, fn)
}
