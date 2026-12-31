package biz

import (
	"context"

	"github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

var errRuntimeUnavailable = errors.ServiceUnavailable("RUNTIME_UNAVAILABLE", "后台任务暂时不可用")

type refreshJob struct {
	run   Run
	ctx   context.Context
	full  bool
	ids   []string
	lease *refreshLease
}

type refreshResult struct {
	run Run
	err error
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
	// Reuse the publication transaction, including its single SQLite connection.
	work.compiler.RecordAuditHandler = gen.RegisterAuditWriter(rt, func(ctx context.Context, cmd *gen.AuditCommand) error {
		return work.store.Log(ctx, cmd.SpaceId, cmd.Actor, cmd.Action, cmd.TargetId)
	})
	work.registerIndex(rt)
	work.compilations = gen.NewCompilerPipeline(0, work.execute)
	rt.Add(work.compilations)
	rt.Add(work.live)
}

func (work *Workspace) recordPublication(ctx context.Context, space, runID string) error {
	return work.compiler.RecordAudit(ctx, &gen.AuditCommand{SpaceId: space, Actor: "system", Action: "publish", TargetId: runID})
}
