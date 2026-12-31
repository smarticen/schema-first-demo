package biz

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	ops "example.com/wiki/internal/operations"
	"example.com/wiki/internal/criteria"
)

func (work *Workspace) ApplyClassifyDocument(ctx context.Context, req *source.ClassifyDocumentRequest, out *source.ClassifyDocumentResponse) error {
	old, err := work.sourceForRead(ctx, uuidFrom(req.SourceId))
	if err != nil || old.SpaceId != req.SpaceId {
		return domain.ErrSourceNotFound
	}
	if old.SyncCursor != req.BaseVersion {
		return errors.Conflict("REVISION", "原稿已变化，请重新核对段落")
	}
	snap, err := work.Read(ctx, req.SpaceId, req.SourceId, req.BaseVersion)
	if err != nil {
		return err
	}
	if err = work.validateTargets(ctx, snap, req.Targets); err != nil {
		return err
	}
	raw := definitionText(req.Targets)
	basis := snap.basis(req.Targets)
	if old.Config["@targets"] == raw && old.Config["@basis"] == basis {
		out.Version = old.SyncCursor
		return nil
	}
	classification(old.Config, raw)
	classification(snap.Attributes, raw)
	old.Config["@basis"], snap.Attributes["@basis"] = basis, basis
	snap, err = work.saveClassification(ctx, old, snap, raw)
	if err != nil {
		return err
	}
	out.Version = snap.Cursor
	return work.store.Log(ctx, req.SpaceId, User(ctx).Email, "source.classify", req.SourceId+"@"+out.Version)
}

func (work *Workspace) saveClassification(ctx context.Context, old *domain.Source, snap Snapshot, raw string) (Snapshot, error) {
	if storedDocument(old) {
		snap.Cursor = digest(old.SyncCursor + "/classify/" + raw)
		return snap, work.reviseOriginal(ctx, old, snap)
	}
	updated, err := work.sources.UpdateSource(ctx, old)
	if err != nil {
		return Snapshot{}, err
	}
	snap, _, err = work.syncSource(ctx, updated, false)
	return snap, err
}

func classification(config map[string]string, raw string) {
	for _, k := range []string{"schema_id", "topic", "event_id", "@values", "@rules", "@scopes", "scopes", "@basis", "@recheck"} {
		delete(config, k)
	}
	config["@targets"] = raw
}
func storedDocument(s *domain.Source) bool {
	return s.SourceType == "library" || s.SourceType == "file" || s.Config["@parent"] != ""
}

func (work *Workspace) reviseOriginal(ctx context.Context, old *domain.Source, s Snapshot) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	raw := definitionText(old.Config)
	if err := s.updateSource(ctx, work.store.Q(ctx), raw, now); err != nil {
		return err
	}
	if err := work.store.Save(ctx, s); err != nil {
		return err
	}
	if err := ops.SpaceID(s.Space).SourceID(s.ID).
		Cursor(s.Cursor).PreviousCursor(old.SyncCursor).CopyFile(ctx, work.store.Q(ctx)); err != nil {
		return err
	}
	return work.markOutdated(ctx, s.Space, s)
}

func (work *Workspace) validateTargets(ctx context.Context, s Snapshot, targets []*source.Classification) error {
	e, err := work.evolution(ctx, s.Space)
	if err != nil {
		return err
	}
	for _, t := range targets {
		target := e.classificationType(s, t)
		if target == nil {
			return domain.ErrMetaSchemaNotFound
		}
		if err = validateClassifiedValues(target, t.Values); err != nil {
			return err
		}
		if len(targets) > 1 && target.Kind == "record" && strings.TrimSpace(t.EventId) == "" {
			return invalid("一个原稿内的不同事件需要各自的事件标识")
		}
	}
	if len(targets) > 64 {
		return invalid("单份原稿最多指定 64 个目标")
	}
	s.Attributes = maps.Clone(s.Attributes)
	classification(s.Attributes, definitionText(targets))
	_, err = s.routes()
	return err
}

func validateClassifiedValues(schema *blueprint, fields map[string]string) error {
	for key, raw := range fields {
		f := propertyByKey(schema, key)
		rows := valueRows(raw)
		if !validCardinality(f, len(rows)) {
			return invalid("归类属性不存在或取值数量不符")
		}
		for _, row := range rows {
			if !validClassifiedChoice(f, row) {
				return invalid("请核对「" + f.Label + "」的取值和所属对象")
			}
		}
	}
	return nil
}

// Reject malformed local inputs before writing the classification. Actual
// links, live owner lists and membership are checked on the full candidate.
func validClassifiedChoice(f *property, row attributeChoice) bool {
	if blankValue(row.Value) {
		return false
	}
	if orderedProperty(f) {
		return validMemberChoice(f, row)
	}
	if row.Point != nil || row.Owner != "" && f.RefRelationProp == "" {
		return false
	}
	return propertyControl(f) == "relation" || criteria.ValidLiteral(f, row.Value)
}

func validMemberChoice(f *property, row attributeChoice) bool {
	p := row.Point
	return p != nil && p.Kind == "member" && p.Text == "" && p.Revision > 0 && p.SetId == f.OrderedSetId && !blankValue(row.Owner) && !blankValue(p.BranchId) && !blankValue(p.MemberId)
}

func (s Snapshot) requiresReclassification(targets []*source.Classification) bool {
	basis := s.Attributes["@basis"]
	return s.Attributes["@recheck"] == "true" || basis != "" && s.Content != "" && s.basis(targets) != basis
}

func (s Snapshot) routes() ([]Snapshot, error) {
	raw := s.Attributes["@targets"]
	if raw == "" || raw == "[]" {
		return []Snapshot{s}, nil
	}
	targets, err := decodeTargets(raw)
	if err != nil || len(targets) == 0 {
		return nil, invalid("请检查原稿归类")
	}
	if s.requiresReclassification(targets) {
		return nil, invalid("归类所引用的段落已变更，请在来源中重新核对并保存归类")
	}
	seen := map[string]bool{}
	return lo.MapErr(targets, func(t *source.Classification, _ int) (Snapshot, error) {
		if err := validateTarget(t, seen, len(targets) > 1); err != nil {
			return Snapshot{}, err
		}
		return s.target(t)
	})
}

func decodeTargets(raw string) ([]*source.Classification, error) {
	var targets []*source.Classification
	if err := strictSource([]byte(raw), &targets); err != nil || targets == nil || len(targets) > 64 {
		return nil, invalid("请检查原稿归类")
	}
	return targets, nil
}

func validateTarget(t *source.Classification, seen map[string]bool, multiple bool) error {
	if t == nil || seen[t.Key] || t.SchemaId == "" || multiple && (len(t.Anchors) == 0 || t.Key == "") {
		return invalid("多目标归类需要唯一标识及具体证据段落")
	}
	if t.Key != "" && !keySyntax.MatchString(t.Key) {
		return invalid("归类标识无效")
	}
	seen[t.Key] = true
	return nil
}

// Bind selected paragraphs to the observation the operator actually saw.
// A new document is always saved. A positional selection cannot silently
// attach an assertion or a scope to different text after an insertion.
func (s Snapshot) basis(targets []*source.Classification) string {
	anchors := map[string]string{}
	parts := paragraphs(s.Content)
	add := func(key string) {
		if key == "" || key == "*" {
			return
		}
		n, err := anchorNumber(key)
		if err != nil || n > len(parts) {
			anchors[key] = "missing"
			return
		}
		anchors[key] = digestJSON([]string{s.Attributes["@entry."+key+".0"], parts[n-1]})
	}
	for _, t := range lo.Compact(targets) {
		conditions := lo.Map(lo.Compact(t.Conditions), func(row *source.ContextRow, _ int) string { return row.Anchor })
		for _, key := range lo.Union(t.Anchors, conditions, lo.Keys(t.AssertionKeys)) {
			add(key)
		}
	}
	if len(anchors) == 0 {
		return ""
	}
	return digestJSON(anchors)
}

func anchorNumber(anchor string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(anchor, "p"))
	if err != nil || n < 1 || anchor != "p"+strconv.Itoa(n) {
		return 0, invalid("请选择原稿段落")
	}
	return n, nil
}

func (s Snapshot) target(t *source.Classification) (Snapshot, error) {
	s.Attributes = maps.Clone(s.Attributes)
	s.Route = t.Key
	s.Selection = t.Anchors
	a := s.Attributes
	a["schema_id"], a["topic"], a["event_id"] = t.SchemaId, t.Topic, t.EventId
	if t.Values == nil {
		t.Values = map[string]string{}
	}
	values, err := classifiedValues(t.Values)
	if err != nil {
		return s, err
	}
	a["@values"] = values
	if len(t.Comparisons) > 0 {
		a["@rules"] = definitionText(t.Comparisons)
	}
	verify := s.anchorValidator()
	if err := checkAnchors(t, verify); err != nil {
		return s, err
	}
	for anchor, key := range t.AssertionKeys {
		a["@assertion."+anchor] = normalized(key)
	}
	return s.scoped(t, verify)
}

func (s Snapshot) anchorValidator() func(string) error {
	parts := paragraphs(s.Content)
	return func(anchor string) error {
		n, err := anchorNumber(anchor)
		if err != nil {
			return err
		}
		if !s.selected(anchor) || s.Content != "" && n > len(parts) {
			return invalid("请选择有效的原稿段落")
		}
		return nil
	}
}

func checkAnchors(t *source.Classification, verify func(string) error) error {
	if err := readRows(t.Anchors, nil).each(verify); err != nil {
		return err
	}
	for anchor, predicate := range t.AssertionKeys {
		if normalized(predicate) == "" || len(predicate) > 384 {
			return invalid("请填写有效的事实名称")
		}
		if err := verify(anchor); err != nil {
			return err
		}
	}
	return nil
}

func (s Snapshot) scoped(t *source.Classification, verify func(string) error) (Snapshot, error) {
	rows := map[string][]*scope{}
	for _, row := range t.Conditions {
		if row == nil {
			return s, invalid("条件不能为空")
		}
		key := cmp.Or(row.Anchor, "*")
		if key != "*" && verify(key) != nil {
			return s, invalid("适用条件必须指向已选段落")
		}
		rows[key] = append(rows[key], &scope{Subject: row.Subject, Values: row.Values, Unrestricted: row.Unrestricted, Unknown: row.Unknown})
	}
	if len(rows) > 0 {
		s.Attributes["@scopes"] = definitionText(rows)
	}
	return s, nil
}

func (s Snapshot) selected(anchor string) bool {
	return len(s.Selection) == 0 || slices.Contains(s.Selection, anchor)
}
func (s Snapshot) pointer() string {
	if s.Route == "" {
		return s.ID
	}
	return s.ID + "#" + s.Route
}
func (s Snapshot) fieldAnchor(key string) string {
	if s.Route == "" {
		return "field/" + key
	}
	return "field/" + s.Route + "/" + key
}
