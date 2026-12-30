package biz

import (
	"context"
	"time"

	"github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

var errRuntimeUnavailable = errors.ServiceUnavailable("RUNTIME_UNAVAILABLE", "后台任务暂时不可用")

type refreshJob struct {
	reserved *Run
	ctx      context.Context
	space    string
	full     bool
	ids      []string
	lease    *refreshLease
}

type refreshResult struct {
	run Run
	err error
}

type auditRequest struct {
	ctx          context.Context
	space, runID string
	reply        chan error
}

// Register the writer first. Shutdown drains the compiler before closing its
// audit mailbox, so a transaction never commits without a recorded publication.
func (work *Workspace) RegisterArchitecture(rt *gen.ArchRuntime) {
	// Kratos constructs a single database writer before exposing this API.
	// Reconcile the previous process before any job can acquire the fence.
	if err := work.recoverRuns(); err != nil {
		rt.Fail(err)
		return
	}
	sup, writer := gen.NewAuditSupervisor(auditKernel{work}, 64)
	rt.Supervise(sup, writer)
	work.registerIndex(rt)
	work.auditWriter = writer
	work.compilations = gen.NewCompilerPipeline(64, work.execute)
	rt.Add(work.compilations)
	rt.Add(work.live)
}

type auditKernel struct{ work *Workspace }

func (auditKernel) Init() struct{} { return struct{}{} }

func (k auditKernel) Handle(_ context.Context, state struct{}, req auditRequest) struct{} {
	// req.ctx carries the compiler's transaction. Opening another connection
	// here would deadlock the single-connection SQLite pool.
	req.reply <- k.work.store.Log(req.ctx, req.space, "system", "publish", req.runID)
	return state
}

func (work *Workspace) recordPublication(ctx context.Context, space, runID string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req := auditRequest{ctx: ctx, space: space, runID: runID, reply: make(chan error, 1)}
	if err := work.auditWriter.Send(ctx, req); err != nil {
		return err
	}
	select {
	case err := <-req.reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
