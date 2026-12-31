package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
)

// A statement and its identity are kept together. New observations cannot
// borrow an old record's publication, even if their text is identical.
type originalDocument struct {
	id, revision, issue     string
	rows                    []occurrence
	derived, marked, staged bool
	brokenLineage           bool
	relies                  []string
}
type inventory struct {
	space   string
	docs    map[string]*originalDocument
	held    map[string]string
	prior   *evidenceSnapshot
	invalid map[string]bool
}

type obligation = queries.PendingEvidenceRow

func openObligation(ctx context.Context, db domain.Statements, space string, t obligation) error {
	return ops.SpaceID(space).SourceID(t.SourceID).
		Attempt(t.Attempt).Detail(t.Detail).DocumentID(t.DocumentID).
		Revision(t.Revision).TopicID(t.TopicID).OpenObligation(ctx, db.Q(ctx))
}
func closeObligation(ctx context.Context, db domain.Statements, space string, t obligation) error {
	return ops.SpaceID(space).SourceID(t.SourceID).
		Attempt(t.Attempt).DocumentID(t.DocumentID).
		Revision(t.Revision).TopicID(t.TopicID).CloseObligation(ctx, db.Q(ctx))
}

func readOriginal(row queries.ObservationsRow) (*originalDocument, error) {
	d := originalDocument{
		id: row.ID, revision: row.SyncCursor, issue: row.Issue,
		derived: row.Exists, staged: row.Exists_2, marked: row.ObservationKind == "marked",
	}
	if row.ObservationKind == "missing" {
		// Only a connector root can have an aggregate cursor without ever
		// owning an original. A mirror, or a source with any version in
		// the immutable ledger, cannot qualify for that exception.
		if !d.derived && isRoot(&domain.Source{SourceType: row.RootType}) {
			return nil, nil
		}
		d.brokenLineage = true
		d.issue = "当前来源修订的原件或修订元数据缺失，请核对来源"
		return &d, nil
	}
	return decodeOriginal(&d, row.Attributes, row.Payload)
}

func decodeOriginal(d *originalDocument, attrs, payload string) (*originalDocument, error) {
	var metadata map[string]string
	if attrs != "[]" {
		if err := json.Unmarshal([]byte(attrs), &metadata); err != nil {
			if d.derived {
				d.checkRetelling(nil, payload)
				return d, nil
			}
			return nil, err
		}
	}
	if d.derived || caseMetadata(metadata) {
		d.checkRetelling(metadata, payload)
		return d, nil
	}
	if payload == "" {
		d.issue = "原件登记未完成"
		return d, nil
	}
	if err := json.Unmarshal([]byte(payload), &d.rows); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *originalDocument) checkRetelling(metadata map[string]string, payload string) {
	registered := d.derived
	d.derived = true
	refs, err := upstreamRefs(Snapshot{Attributes: metadata})
	d.relies, d.brokenLineage = refs, err != nil || refs == nil
	// A legitimate retelling has an empty statement projection, even
	// when it quotes a declaration. A stray marker cannot silently turn
	// an existing counterexample into an ineligible copy.
	if d.marked && (!registered || d.brokenLineage || payload != "[]") {
		d.brokenLineage = true
		d.issue = "原件声明和案例登记不一致，请核对原件及上游依据"
	}
}

func (work *Workspace) loadInventory(ctx context.Context, space string) (*inventory, error) {
	prior, err := priorSnapshot(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	q := work.store.Q(ctx)
	held, err := queryMap(readRows(q.PendingEvidence(ctx, space)), func(t obligation) (string, string) {
		return t.TopicID, t.Detail
	})
	if err != nil {
		return nil, err
	}
	inv := &inventory{space: space, docs: map[string]*originalDocument{}, held: held, prior: prior, invalid: map[string]bool{}}
	err = readRows(ops.SpaceID(space).Observations(ctx, q, declarationParser)).each(func(record queries.ObservationsRow) error {
		d, err := readOriginal(record)
		if d != nil {
			inv.docs[d.id] = d
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := inv.checkCopyAnchors(ctx, work.store); err != nil {
		return nil, err
	}
	inv.checkCopies()
	return inv, nil
}

// Start at observations. Derived text can be made available only after
// all its parents have been checked. The fixed point excludes every cycle.
func (inv *inventory) checkCopies() {
	todo := lo.PickBy(inv.docs, func(id string, d *originalDocument) bool {
		pending := d.derived && len(d.relies) > 0
		if pending || d.brokenLineage {
			inv.invalid[id] = true
		}
		return pending && !d.brokenLineage
	})
	for len(todo) > 0 {
		count := len(todo)
		for id, d := range todo {
			if inv.current(d.relies) {
				// Temporary holds block current delivery, never permanent
				// removal of an otherwise complete reference chain.
				d.staged = d.staged || slices.ContainsFunc(d.relies, inv.expired)
				delete(inv.invalid, id)
				delete(todo, id)
			}
		}
		if len(todo) == count {
			return
		}
	}
}

func (inv *inventory) current(refs []string) bool {
	return len(refs) > 0 && lo.EveryBy(refs, func(ref string) bool { return inv.currentOriginal(ref) != nil })
}

func (inv *inventory) currentOriginal(ref string) *originalDocument {
	id, cursor, anchor := splitRef(ref)
	if d := inv.docs[id]; d != nil && !inv.invalid[id] && d.revision == cursor && anchor != "" {
		return d
	}
	return nil
}

// The owner and local anchors were checked when re-reading the declaration.
// Only a fully verified joint group can be classified as withdrawn. A missing
// original later in the group must still suspend an unresolved rival.
func (inv *inventory) validateJoint(ctx context.Context, db domain.Statements, o occurrence) (bool, error) {
	own, revision, _ := splitRef(o.Joint[0])
	present := true
	for _, ref := range o.Joint[1:] {
		id, cursor, anchor := splitRef(ref)
		if id == own && cursor == revision {
			continue
		}
		if err := inv.verifyOriginal(ctx, db, id, cursor, anchor); err != nil {
			return false, err
		}
		d := inv.docs[id]
		if d == nil || d.revision != cursor || inv.invalid[id] {
			present = false
		}
	}
	return present, nil
}

func (work *Workspace) checkedInventory(ctx context.Context, space string) (*inventory, error) {
	inv, err := work.loadInventory(ctx, space)
	if err != nil {
		return nil, err
	}
	return inv, inv.checkEvidence(ctx, work.store)
}

func (inv *inventory) checkEvidence(ctx context.Context, db domain.Statements) error {
	for _, id := range slices.Sorted(maps.Keys(inv.docs)) {
		d := inv.docs[id]
		if err := inv.reread(ctx, db, d); err != nil {
			return err
		}
		valid := make([]occurrence, 0, len(d.rows))
		for _, o := range d.rows {
			if len(o.Joint) == 0 {
				return invalid("声明缺少可核验的观察")
			}
			ok, err := inv.validateJoint(ctx, db, o)
			if err != nil {
				d.issue = err.Error()
				break
			}
			if ok {
				valid = append(valid, o)
			}
		}
		d.rows = valid
	}
	return nil
}

// Compare the parser projection with the immutable observation. The SQL
// input also identifies a marked source whose projection was emptied.
func (inv *inventory) reread(ctx context.Context, db domain.Statements, d *originalDocument) error {
	if (!d.marked && len(d.rows) == 0) || d.derived {
		return nil
	}
	snap, err := (&State{Statements: db}).Read(ctx, inv.space, d.id, d.revision)
	if err != nil {
		return err
	}
	original, err := extractDeclarations(snap)
	if err != nil {
		d.rows, d.issue = nil, err.Error()
		return nil
	}
	if !slices.Equal(definitionJSON(original), definitionJSON(d.rows)) {
		d.rows = nil
		d.issue = "声明索引与原件不一致，请重新同步"
		return nil
	}
	// The partial indexes find candidates, including ordinary prose about
	// ares-facts beside unrelated code. Only the original can disambiguate.
	if len(original) == 0 && d.issue == "" {
		d.marked = false
	}
	return nil
}

func (inv *inventory) hasUnverified() bool {
	_, found := lo.FindKeyBy(inv.docs, func(_ string, d *originalDocument) bool { return d.issue != "" })
	return found
}

// Only the integrity check may consult withdrawn originals. Nothing from
// this query can be used as a delivered excerpt or as proof of access.
func (inv *inventory) verifyOriginal(ctx context.Context, db domain.Statements, id, cursor, anchor string) error {
	row, err := ops.SpaceID(inv.space).ID(id).AuditJoint(ctx, db.Q(ctx), cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid("联合依据无法定位到原文修订")
	}
	if err != nil {
		return err
	}
	s := Snapshot{Space: inv.space, ID: id, Cursor: cursor, Content: row.Content,
		Origin: row.Origin, Asset: row.Asset, Name: row.Name, SourceType: row.SourceType}
	if err = s.loadMetadata(row.Attributes); err != nil {
		return err
	}
	if row.Exists || s.Attributes["@case"] == "true" {
		return invalid("声明需要引用上游原件，转述不能充当独立依据")
	}
	text, err := s.Section(anchor)
	if err != nil || strings.TrimSpace(text) == "" {
		return invalid("联合依据的原文锚点不存在")
	}
	return nil
}
