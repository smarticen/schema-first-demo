package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	strictjson "sigs.k8s.io/json"
)

const (
	declarationParser   = "ares-facts/1"
	declarationLanguage = "ares-facts"
	statementFence      = "```" + declarationLanguage
)

// A declaration is decoded only from an immutable paragraph, never from
// page metadata, a classifier suggestion, a quotation or an LLM summary.
type declaration struct {
	Topic    string               `json:"topic_id"`
	Question string               `json:"question_id"`
	Owner    string               `json:"owner_id"`
	Primary  *meta.Point          `json:"primary,omitempty"`
	Axes     []*meta.Dimension    `json:"axes,omitempty"`
	Ranges   []*meta.OrderedRange `json:"ranges,omitempty"`
	Value    string               `json:"value"`
	Requires []string             `json:"requires,omitempty"`
}

type occurrence struct {
	Index     int
	Anchor    string
	Statement declaration
	Joint     []string
}

func strictSource(data []byte, target any) error {
	if !utf8.Valid(data) {
		return invalid("来源声明需要有效的 UTF-8 文本")
	}
	issues, err := strictjson.UnmarshalStrict(data, target)
	if err != nil || len(issues) != 0 {
		return invalid("来源声明存在重复键、未知字段或不合法的 JSON")
	}
	return nil
}

func isDeclaration(body string) bool {
	return strings.HasPrefix(strings.TrimSpace(body), statementFence)
}

// A Markdown renderer can recognize a fenced block even without a blank
// paragraph, with indentation, a longer fence, or tildes. Such a block may
// contain counterevidence. Hold it for correction, never parse it as a fact.
func misplacedDeclaration(body string) bool {
	if !strings.Contains(body, declarationLanguage) {
		return false
	}
	space := func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }
	for line := range strings.FieldsFuncSeq(body, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimLeftFunc(line, space)
		if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
			continue
		}
		info := strings.TrimLeftFunc(strings.TrimLeft(line, line[:1]), space)
		words := strings.Fields(info)
		if strings.HasPrefix(line, statementFence) || len(words) != 0 && words[0] == declarationLanguage {
			return true
		}
	}
	return false
}

func newDeclarationEntry(s Snapshot, b *section, anchor, body string) *entry {
	ref := s.ID + "@" + s.Cursor + "#" + anchor
	return &entry{Rule: b.Rule, BlockKey: b.Key, SectionTitle: b.Title, Text: body, Quality: "quoted",
		Evidence: []string{ref}, SourceIdentity: sourceIdentity(s, anchor, 0),
		Support: []*wiki.EvidenceGroup{{Required: []string{ref}, Excerpt: body}}}
}

func parseBlock(text string) ([]declaration, error) {
	raw, open := strings.CutPrefix(strings.TrimSpace(text), statementFence+"\n")
	raw, closed := strings.CutSuffix(raw, "\n```")
	if !open || !closed {
		return nil, invalid("结构化声明需要完整的 ares-facts 代码块")
	}
	var claims []declaration
	if err := strictSource([]byte(raw), &claims); err != nil {
		return nil, err
	}
	if len(claims) == 0 {
		return nil, invalid("声明列表不能为空")
	}
	return claims, nil
}

func (d declaration) validate() error {
	for _, value := range []string{d.Topic, d.Question, d.Owner, d.Value} {
		if strings.TrimSpace(value) == "" {
			return invalid("来源声明缺少主题、问题、所属对象或原值")
		}
	}
	if (d.Primary == nil) == (len(d.Ranges) == 0) {
		return invalid("请明确且仅指定一个主条件或一个区间列表")
	}
	return nil
}

func occurrenceAt(s Snapshot, d declaration, anchor string, i int) (occurrence, error) {
	item := occurrence{Index: i, Anchor: anchor, Statement: d, Joint: []string{s.ID + "@" + s.Cursor + "#" + anchor}}
	if err := d.validate(); err != nil {
		return item, err
	}
	for _, raw := range d.Requires {
		ref := raw
		if !strings.Contains(raw, "@") {
			ref = s.ID + "@" + s.Cursor + "#" + raw
		}
		id, ver, loc := splitRef(ref)
		if id == "" || ver == "" || loc == "" || slices.Contains(item.Joint, ref) {
			return item, invalid("共同证据缺少修订、锚点或重复")
		}
		// Only this exact revision can be checked in memory. A citation of
		// another revision of the same original needs the historical ledger.
		if id == s.ID && ver == s.Cursor {
			excerpt, err := s.Section(loc)
			if err != nil || strings.TrimSpace(excerpt) == "" {
				return item, invalid("声明所引的本地锚点无效")
			}
		}
		item.Joint = append(item.Joint, ref)
	}
	return item, nil
}

func extractDeclarations(s Snapshot) ([]occurrence, error) {
	rows := []occurrence{}
	if s.Attributes["@case"] == "true" {
		return rows, nil
	}
	for n, body := range paragraphs(s.Content) {
		if !isDeclaration(body) {
			if misplacedDeclaration(body) {
				return nil, invalid("声明代码块应单独成段")
			}
			continue
		}
		claims, err := parseBlock(body)
		if err != nil {
			return nil, err
		}
		anchor := "p" + strconv.Itoa(n+1)
		for i, claim := range claims {
			item, err := occurrenceAt(s, claim, anchor, i)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", anchor, err)
			}
			rows = append(rows, item)
		}
	}
	return rows, nil
}

func (data *State) confirmObservation(ctx context.Context, s Snapshot) error {
	var text, origin, asset, name, kind, attrs string
	rawObservationRow, err := ops.SourceID(s.ID).RawObservation(ctx, data.Q(ctx), s.Cursor)
	if err != nil {
		return err
	}
	text = rawObservationRow.Content
	origin = rawObservationRow.Origin
	asset = rawObservationRow.Asset
	name = rawObservationRow.Name
	kind = rawObservationRow.SourceType
	attrs = rawObservationRow.Attributes
	if text != s.Content || origin != s.Origin || asset != s.Asset ||
		name != s.Name || kind != s.SourceType || attrs != string(definitionJSON(s.Attributes)) {
		return invalid("同一来源修订返回了不同原件，请核对来源")
	}
	return nil
}

// Keep malformed input as a durable blocking observation. Rolling back
// the source write would silently resurrect the superseded claims.
func recordDeclarations(ctx context.Context, db gen.Statements, s Snapshot) error {
	rows, err := extractDeclarations(s)
	issue := ""
	if err != nil {
		issue = err.Error()
	}
	raw := string(definitionJSON(rows))
	if err = db.Q(ctx).RecordStatements(ctx, queries.RecordStatementsParams{
		SourceID: s.ID,
		Cursor:   s.Cursor,
		Parser:   declarationParser,
		Payload:  raw,
		Issue:    issue,
	}); err != nil {
		return err
	}
	var stored, problem string
	recordedStatementsRow, err := db.Q(ctx).RecordedStatements(ctx, queries.RecordedStatementsParams{
		SourceID: s.ID,
		Cursor:   s.Cursor,
		Parser:   declarationParser,
	})
	if err != nil {
		return err
	}
	stored, problem = recordedStatementsRow.Payload, recordedStatementsRow.Issue
	if stored != raw || problem != issue {
		return invalid("同一原稿的结构化声明前后不一致")
	}
	return nil
}

// Recover missing projections from immutable originals before compilation.
// An incomplete ledger is never evidence that no competing claim exists.
func (work *Workspace) catchUpDeclarations(ctx context.Context, space string) error {
	var todo [][2]string
	err := readRows(ops.SpaceID(space).MissingStatements(ctx, work.store.Q(ctx), declarationParser)).each(func(record queries.MissingStatementsRow) error {
		var pair [2]string
		pair[0], pair[1] = record.ID, record.SyncCursor
		todo = append(todo, pair)
		return nil
	})
	if err != nil {
		return err
	}
	for _, pair := range todo {
		s, err := work.store.Read(ctx, space, pair[0], pair[1])
		if err != nil {
			return err
		}
		if err = recordDeclarations(ctx, work.store, s); err != nil {
			return err
		}
	}
	return nil
}

func priorSnapshot(ctx context.Context, db gen.Statements, space string) (*evidenceSnapshot, error) {
	last := newEvidence()
	raw, err := db.Q(ctx).FrozenFacts(ctx, space)
	if errors.Is(err, sql.ErrNoRows) {
		return last, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal([]byte(raw), last); err != nil {
		return nil, err
	}
	for _, rows := range last.Rows {
		for _, record := range rows {
			last.Bindings[record.Occurrence] = record.Key.Topic
		}
	}
	return last, nil
}
