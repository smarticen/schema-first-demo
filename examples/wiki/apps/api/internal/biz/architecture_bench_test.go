package biz

import (
	"context"
	"math"
	"sync"
	"testing"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/workers"
	"github.com/asynkron/protoactor-go/actor"
)

// Keep the work and caller count identical when comparing generated backends.
// Nothing here measures database, network or end-to-end request latency.
type ordinalProbe struct{ reply chan uint64 }

func (ordinalProbe) Init() uint64 { return 0 }
func (p ordinalProbe) Handle(_ context.Context, state, delta uint64) uint64 {
	state += delta
	p.reply <- state
	return state
}

func BenchmarkSingleWriter(b *testing.B) {
	ctx := b.Context()
	b.Run("Direct", func(b *testing.B) {
		probe := ordinalProbe{make(chan uint64, 1)}
		var count uint64
		b.ReportAllocs()
		for b.Loop() {
			count = probe.Handle(ctx, count, 1)
			if <-probe.reply != count {
				b.Fatal("wrong ordinal")
			}
		}
	})
	b.Run("Mailbox", func(b *testing.B) {
		rt := workers.NewRuntime()
		probe := ordinalProbe{make(chan uint64, 1)}
		supervisor, box := domain.NewAuditSupervisor(probe, 64)
		rt.Supervise(supervisor, box)
		done := make(chan error, 1)
		go func() { done <- rt.Start(ctx) }()
		if err := box.Send(ctx, 0); err != nil {
			b.Fatal(err)
		}
		<-probe.reply
		var count uint64
		b.ReportAllocs()
		for b.Loop() {
			if err := box.Send(ctx, 1); err != nil {
				b.Fatal(err)
			}
			count++
			if <-probe.reply != count {
				b.Fatal("wrong ordinal")
			}
		}
		if err := rt.Stop(ctx); err != nil {
			b.Fatal(err)
		}
		if err := <-done; err != nil {
			b.Fatal(err)
		}
	})
}

// Keep a single outstanding message, so different mailbox limits cannot
// affect admission. This separates framework scheduling from typed handoff.
func BenchmarkNativeWriter(b *testing.B) {
	ctx := b.Context()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	for _, tc := range []struct {
		name    string
		mailbox actor.MailboxProducer
	}{
		{"Bounded", actor.Bounded(65)},
		{"Unbounded", actor.Unbounded()},
		{"Lockfree", actor.UnboundedLockfree()},
		{"GeneratedProps", nil},
	} {
		b.Run(tc.name, func(b *testing.B) {
			probe := ordinalProbe{make(chan uint64, 1)}
			produce := func() actor.Actor {
				ordinal := probe.Init()
				return actor.ReceiveFunc(func(c actor.Context) {
					if delta, ok := c.Message().(uint64); ok {
						ordinal = probe.Handle(ctx, ordinal, delta)
					}
				})
			}
			props := domain.NewAuditProps(produce)
			if tc.mailbox != nil {
				props = actor.PropsFromProducer(produce, actor.WithMailbox(tc.mailbox))
			}
			pid := system.Root.Spawn(props)
			system.Root.Send(pid, uint64(0))
			<-probe.reply
			var count uint64
			b.ReportAllocs()
			for b.Loop() {
				system.Root.Send(pid, uint64(1))
				count++
				if <-probe.reply != count {
					b.Fatal("wrong ordinal")
				}
			}
			if err := system.Root.PoisonFuture(pid).Wait(); err != nil {
				b.Fatal(err)
			}
		})
	}
}

// Each job processes a private small numeric sample. Use a fixed caller
// count even when GOMAXPROCS is lower than the service's worker budget.
func BenchmarkCompilerStage(b *testing.B) {
	transform := func(_ context.Context, v float64) (float64, error) {
		for i := range 256 {
			v = math.Sqrt(v + float64(i))
		}
		return v, nil
	}
	ctx := b.Context()
	stage := domain.NewCompilerPipeline(64, transform)
	defer func() {
		if err := stage.Shutdown(ctx); err != nil {
			b.Fatal(err)
		}
	}()
	run := func(n int, apply func(context.Context, float64) (float64, error)) func(*testing.B) {
		return func(b *testing.B) {
			b.ReportAllocs()
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() {
					for j := i; j < b.N; j += n {
						v, err := apply(ctx, float64(j))
						if err != nil || v < 1 {
							b.Errorf("stage: %v %v", v, err)
							return
						}
					}
				})
			}
			wg.Wait()
		}
	}
	b.Run("DirectOne", run(1, transform))
	b.Run("DirectParallel", run(stage.Parallelism(), transform))
	b.Run("Pipeline", run(stage.Parallelism(), stage.Call))
}
