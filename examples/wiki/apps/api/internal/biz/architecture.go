package biz

import (
	"context"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/workers"
	"github.com/go-kratos/kratos/v3/errors"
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
func (work *Workspace) RegisterWorkers(rt *workers.Runtime) {
	// Kratos constructs a single database writer before exposing this API.
	// Reconcile the previous process before any job can acquire the fence.
	if err := work.recoverRuns(); err != nil {
		rt.Fail(err)
		return
	}
	// Reuse the publication transaction, including its single SQLite connection.
	work.compiler.RecordAuditHandler = domain.RegisterAuditWriter(rt, func(ctx context.Context, cmd *domain.AuditCommand) error {
		return work.store.Log(ctx, cmd.SpaceID, cmd.Actor, cmd.Action, cmd.TargetID)
	})
	work.registerIndex(rt)
	work.compilations = domain.NewCompilerPipeline(0, work.execute)
	rt.Add(work.compilations)
	rt.Add(work.live)
}

func (work *Workspace) recordPublication(ctx context.Context, space, runID string) error {
	return work.compiler.RecordAudit(ctx, &domain.AuditCommand{SpaceID: space, Actor: "system", Action: "publish", TargetID: runID})
}
