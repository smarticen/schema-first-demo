package biz

import (
	"context"
	"strings"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

func (work *Workspace) BeforeCreateMetaSchema(ctx context.Context, item *gen.MetaSchema) error {
	if item == nil {
		return gen.ErrMetaSchemaInvalidArgument
	}
	item.ID, item.Version = uuid.Nil, 1
	return work.validateBlueprint(ctx, item)
}

func (work *Workspace) BeforeUpdateMetaSchema(ctx context.Context, item *gen.MetaSchema) error {
	if item == nil || item.ID == uuid.Nil || item.Version < 1 {
		return gen.ErrMetaSchemaInvalidArgument
	}
	return work.validateBlueprint(ctx, item)
}

func validInstancePolicy(policy, choices string) bool {
	return policy == "free" || (policy == "suggested" || policy == "strict") && choices != ""
}

func (work *Workspace) validateBlueprint(ctx context.Context, item *gen.MetaSchema) error {
	next, err := definition(item)
	if err != nil {
		return err
	}
	item.Kind, item.InstancePolicy, item.InstanceList = next.Kind, next.InstancePolicy, next.InstanceList
	if !validInstancePolicy(item.InstancePolicy, strings.TrimSpace(item.InstanceList)) {
		return invalid("请填写实体清单")
	}
	if item.ID == uuid.Nil {
		next.Id = ""
	}
	report, err := work.preview(ctx, item.SpaceId, next, retirement{})
	if err != nil {
		return err
	}
	if err = blocked(report); err != nil {
		return err
	}
	item.Title, item.Hint = next.Title, next.Hint
	item.Properties, item.Blocks = definitionJSON(next.Properties), definitionJSON(next.Blocks)
	item.Questions, item.OrderedSets = definitionJSON(next.Questions), definitionJSON(next.OrderedSets)
	item.CoverageReview = ""
	if report.CoverageToken != "" && next.CoverageReview != "" {
		if report.CoverageToken != next.CoverageReview {
			return invalid("来源或清单已变化，请重新复核区间")
		}
		item.CoverageReview = next.CoverageReview
	}
	return nil
}

func blocked(report *meta.SchemaChange) error {
	if len(report.BlockedBy) > 0 {
		return invalid(strings.Join(report.BlockedBy, "；"))
	}
	return nil
}

func (work *Workspace) PreviewEvolution(ctx context.Context, req *meta.PreviewEvolutionRequest) (*meta.SchemaChange, error) {
	if req == nil || req.Proposed == nil {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	if req.Retirement != "" || req.TargetId != "" {
		if req.Proposed.Id == "" {
			return nil, invalid("请先选择已保存的页面类型")
		}
		if err := validateRetirement(retirement{req.Retirement, req.TargetId}); err != nil && req.Retirement != "restore" {
			return nil, err
		}
	}
	var report *meta.SchemaChange
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		report, err = work.preview(ctx, req.SpaceId, req.Proposed, retirement{req.Retirement, req.TargetId})
		if err == nil && len(report.BlockedBy) == 0 && req.Retirement == "" {
			return work.previewExamples(ctx, req, report)
		}
		return err
	})
	return report, err
}

func (work *Workspace) preview(ctx context.Context, space string, proposed *blueprint, r retirement) (*meta.SchemaChange, error) {
	if proposed == nil || proposed.SpaceId != "" && proposed.SpaceId != space {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	e, err := work.evolution(ctx, space)
	if err != nil {
		return nil, err
	}
	proposed, err = e.previewTarget(proposed, r)
	if err != nil {
		return nil, err
	}
	proposed.SpaceId = space
	canonicalize(proposed)
	report, _, err := work.preparedPreview(ctx, e, proposed, r)
	return report, err
}

func (work *Workspace) preparedPreview(ctx context.Context, e *evolution, proposed *blueprint, r retirement) (*meta.SchemaChange, *inboundMerge, error) {
	move, err := e.effectiveExit(proposed.Id, r)
	if err != nil {
		return nil, nil, err
	}
	r = move
	plan := e.inboundPlan(proposed, r)
	staged := *e
	if plan != nil {
		staged.queued = plan.types
	}
	report := staged.preview(e.published.previewDraft(proposed), r)
	if plan != nil {
		plan.report(e, report)
	}
	if len(report.BlockedBy) == 0 {
		if err := work.checkMerge(ctx, &staged, proposed, r, report); err != nil {
			return nil, nil, err
		}
	}
	if len(report.BlockedBy) > 0 && r.strategy == "merge" {
		report.CoverageToken = ""
	}
	if r.strategy != "" && e.ledger.archived[proposed.Id] != nil {
		e.markObsolete(report, r)
	}
	return report, plan, nil
}

// A client may preview a retirement by identity alone. With an editing
// revision, reject stale previews before comparing old and new coverage.
func (e *evolution) previewTarget(proposed *blueprint, r retirement) (*blueprint, error) {
	if proposed.Id == "" {
		return proposed, nil
	}
	stored := e.queued[proposed.Id]
	if stored == nil {
		return nil, gen.ErrMetaSchemaNotFound
	}
	if proposed.Version > 0 && proposed.Version != stored.Version {
		return nil, errors.Conflict("VERSION_CONFLICT", "该蓝图已有新修改。请查看最新蓝图后重新预览。")
	}
	if r.strategy != "" {
		return stored, nil
	}
	if proposed.SchemaKey != stored.SchemaKey {
		return nil, invalid("类型标识不可更改")
	}
	return proposed, nil
}

type pendingRetirementKey struct{}

type pendingRetirement struct {
	req    *meta.RetireSchemaRequest
	report *meta.SchemaChange
	plan   *inboundMerge
}

func (work *Workspace) BeforeDeleteMetaSchema(ctx context.Context, id uuid.UUID) (context.Context, error) {
	stored, err := work.schemas.GetMetaSchema(ctx, id)
	if err != nil {
		return ctx, err
	}
	req := &meta.RetireSchemaRequest{SpaceId: stored.SpaceId, Id: id.String(), Version: stored.Version, Strategy: "archive"}
	if err := work.check(ctx, req.SpaceId); err != nil {
		return ctx, err
	}
	e, err := work.evolution(ctx, req.SpaceId)
	if err != nil {
		return ctx, err
	}
	report, plan, err := work.prepareRetirement(ctx, e, req)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, pendingRetirementKey{}, pendingRetirement{req: req, report: report, plan: plan}), nil
}

func (work *Workspace) AfterDeleteMetaSchema(ctx context.Context, _ uuid.UUID) error {
	pending, ok := ctx.Value(pendingRetirementKey{}).(pendingRetirement)
	if !ok {
		return nil
	}
	return work.finishRetirement(ctx, pending.req, pending.report, pending.plan)
}

func (work *Workspace) RetireSchema(ctx context.Context, req *meta.RetireSchemaRequest) (*meta.SchemaChange, error) {
	if req == nil {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	var report *meta.SchemaChange
	err := work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		e, err := work.evolution(ctx, req.SpaceId)
		if err != nil {
			return err
		}
		if req.Strategy == "restore" && e.ledger.archived[req.Id] == nil {
			if req.TargetId != "" {
				return invalid("撤销停用时请选择原页面类型")
			}
			report, err = work.restoreType(ctx, e, req)
			return err
		}
		report, err = work.stageRetirement(ctx, e, req)
		return err
	})
	return report, err
}
func (work *Workspace) prepareRetirement(ctx context.Context, e *evolution, req *meta.RetireSchemaRequest) (*meta.SchemaChange, *inboundMerge, error) {
	item := e.queued[req.Id]
	if item == nil {
		return nil, nil, gen.ErrMetaSchemaNotFound
	}
	if req.Version != item.Version {
		return nil, nil, errors.Conflict("VERSION", "蓝图已被更新，请刷新后重试")
	}
	r := retirement{req.Strategy, req.TargetId}
	report, plan, err := work.preparedPreview(ctx, e, item, r)
	if err != nil {
		return nil, nil, err
	}
	if err = blocked(report); err != nil {
		return report, nil, err
	}
	if req.MergeReview != report.CoverageToken {
		return report, nil, invalid("请重新预览合并并确认受影响的关联、清单和属性")
	}
	return report, plan, nil
}

func (work *Workspace) finishRetirement(ctx context.Context, req *meta.RetireSchemaRequest, report *meta.SchemaChange, plan *inboundMerge) error {
	if report.Strategy == "obsolete" {
		if plan != nil {
			return work.applyInbound(ctx, plan)
		}
		return nil
	}
	if err := work.store.Q(ctx).Retire(ctx, queries.RetireParams{
		SpaceID:  req.SpaceId,
		SchemaID: req.Id,
		Strategy: req.Strategy,
		TargetID: req.TargetId,
	}); err != nil {
		return err
	}
	if plan != nil {
		return work.saveInbound(ctx, plan)
	}
	return nil
}

func (work *Workspace) stageRetirement(ctx context.Context, e *evolution, req *meta.RetireSchemaRequest) (*meta.SchemaChange, error) {
	report, plan, err := work.prepareRetirement(ctx, e, req)
	if err != nil {
		return report, err
	}
	if err = work.schemas.DeleteMetaSchema(ctx, uuidFrom(req.Id)); err != nil {
		return report, err
	}
	return report, work.finishRetirement(ctx, req, report, plan)
}
func validateRetirement(r retirement) error {
	if r.strategy != "archive" && r.strategy != "merge" && r.strategy != "delete" {
		return invalid("请选择退役方式")
	}
	if (r.strategy == "merge") != (r.target != "") {
		return invalid("请检查合并目标")
	}
	return nil
}
func (work *Workspace) restoreType(ctx context.Context, e *evolution, req *meta.RetireSchemaRequest) (*meta.SchemaChange, error) {
	if e.published[req.Id] == nil || e.queued[req.Id] != nil {
		return nil, gen.ErrMetaSchemaNotFound
	}
	result, err := ops.SpaceID(req.SpaceId).ID(req.Id).RestoreType(ctx, work.store.Q(ctx), req.Version)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, errors.Conflict("VERSION", "该蓝图已更改。请查看最新状态后再撤销停用。")
	}
	if err = work.reverseInbound(ctx, e, req.SpaceId, req.Id); err != nil {
		return nil, err
	}
	if err = ops.SpaceID(req.SpaceId).UndoRetire(ctx, work.store.Q(ctx), req.Id); err != nil {
		return nil, err
	}
	restored, err := work.evolution(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}
	report := restored.preview(restored.queued[req.Id], retirement{})
	return report, blocked(report)
}
