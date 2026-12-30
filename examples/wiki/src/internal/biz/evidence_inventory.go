package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	queries "example.com/wiki/internal/queries"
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

type obligation struct{ source, document, revision, attempt, topic, detail string }

func obligations(ctx context.Context, db gen.Statements, space string) ([]obligation, error) {
	var tasks []obligation
	err := readRows(db.Q(ctx).PendingEvidence(ctx, space)).each(func(record queries.PendingEvidenceRow) error {
		var t obligation
		t.source = record.SourceID
		t.document = record.DocumentID
		t.revision = record.Revision
		t.attempt = record.Attempt
		t.topic = record.TopicID
		t.detail = record.Detail
		tasks = append(tasks, t)
		return nil
	})
	return tasks, err
}
func (t obligation) open(ctx context.Context, db gen.Statements, space string) error {
	return db.Q(ctx).OpenObligation(ctx, queries.OpenObligationParams{
		SpaceID:    space,
		SourceID:   t.source,
		DocumentID: t.document,
		Revision:   t.revision,
		Attempt:    t.attempt,
		TopicID:    t.topic,
		Detail:     t.detail,
	})
}
func (t obligation) close(ctx context.Context, db gen.Statements, space string) error {
	return db.Q(ctx).CloseObligation(ctx, queries.CloseObligationParams{
		SpaceID:    space,
		SourceID:   t.source,
		DocumentID: t.document,
		Revision:   t.revision,
		Attempt:    t.attempt,
		TopicID:    t.topic,
	})
}

func readOriginal(row queries.ObservationsRow) (*originalDocument, error) {
	var d originalDocument
	var kind, attrs, payload, possibleRoot string
	d.id, d.revision, kind, attrs, payload, d.issue, d.derived, d.staged, possibleRoot = row.ID, row.SyncCursor, row.ObservationKind, row.Attributes, row.Payload, row.Issue, row.Exists, row.Exists_2, row.RootType
	if kind == "missing" {
		// Only a connector root can have an aggregate cursor without ever
		// owning an original. A mirror, or a source with any version in
		// the immutable ledger, cannot qualify for that exception.
		if !d.derived && isRoot(&gen.Source{SourceType: possibleRoot}) {
			return nil, nil
		}
		d.brokenLineage = true
		d.issue = "当前来源修订的原件或修订元数据缺失，请核对来源"
		return &d, nil
	}
	d.marked = kind == "marked"
	return decodeOriginal(&d, attrs, payload)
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
	inv := &inventory{space: space, docs: map[string]*originalDocument{}, held: map[string]string{}, prior: prior, invalid: map[string]bool{}}
	tasks, err := obligations(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		inv.held[t.topic] = t.detail
	}
	err = readRows(ops.SpaceID(space).Observations(ctx, work.store.Q(ctx), declarationParser)).each(func(record queries.ObservationsRow) error {
		d, err := readOriginal(record)
		if err != nil {
			return err
		}
		if d != nil {
			inv.docs[d.id] = d
		}
		return nil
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
	todo := map[string]*originalDocument{}
	for id, d := range inv.docs {
		if d.brokenLineage {
			inv.invalid[id] = true
			continue
		}
		if d.derived && len(d.relies) > 0 {
			todo[id] = d
			inv.invalid[id] = true
		}
	}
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
	for _, ref := range refs {
		id, cursor, anchor := splitRef(ref)
		d := inv.docs[id]
		if d == nil || inv.invalid[id] || d.revision != cursor || anchor == "" {
			return false
		}
	}
	return len(refs) > 0
}

// The owner and local anchors were checked when re-reading the declaration.
// Only a fully verified joint group can be classified as withdrawn. A missing
// original later in the group must still suspend an unresolved rival.
func (inv *inventory) validateJoint(ctx context.Context, db gen.Statements, o occurrence) (bool, error) {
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

func (inv *inventory) checkEvidence(ctx context.Context, db gen.Statements) error {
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
func (inv *inventory) reread(ctx context.Context, db gen.Statements, d *originalDocument) error {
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
	for _, d := range inv.docs {
		if d.issue != "" {
			return true
		}
	}
	return false
}

// Only the integrity check may consult withdrawn originals. Nothing from
// this query can be used as a delivered excerpt or as proof of access.
func (inv *inventory) verifyOriginal(ctx context.Context, db gen.Statements, id, cursor, anchor string) error {
	s := Snapshot{Space: inv.space, ID: id, Cursor: cursor}
	var attrs string
	var derived bool
	auditJointRow, err := ops.SpaceID(inv.space).ID(id).AuditJoint(ctx, db.Q(ctx), cursor)
	if err == nil {
		s.Content = auditJointRow.Content
		s.Origin = auditJointRow.Origin
		s.Asset = auditJointRow.Asset
		s.Name = auditJointRow.Name
		s.SourceType = auditJointRow.SourceType
		attrs = auditJointRow.Attributes
		derived = auditJointRow.Exists
	}
	if errors.Is(err, sql.ErrNoRows) {
		return invalid("联合依据无法定位到原文修订")
	}
	if err != nil {
		return err
	}
	if err = s.loadMetadata(attrs); err != nil {
		return err
	}
	if derived || s.Attributes["@case"] == "true" {
		return invalid("声明需要引用上游原件，转述不能充当独立依据")
	}
	text, err := s.Section(anchor)
	if err != nil || strings.TrimSpace(text) == "" {
		return invalid("联合依据的原文锚点不存在")
	}
	return nil
}
