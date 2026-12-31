package biz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"
	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

// A case is a retelling even when it has no local evidence references.
// External evidence descriptions are preserved verbatim as reference text.
type caseBasis struct{ refs []string }

func caseMetadata(attrs map[string]string) bool {
	return lo.HasKey(attrs, "@case") || lo.HasKey(attrs, "@upstream")
}

// A nil slice denotes an ordinary original. An explicit empty JSON array
// denotes a confirmed external-only reference. An absent or inconsistent
// marker on a registered case cannot establish either of those facts.
func upstreamRefs(s Snapshot) ([]string, error) {
	if !caseMetadata(s.Attributes) {
		return nil, nil
	}
	var refs []string
	if s.Attributes["@case"] != "true" || json.Unmarshal([]byte(s.Attributes["@upstream"]), &refs) != nil || refs == nil {
		return nil, invalid("案例的上游依据无法读取")
	}
	for _, ref := range refs {
		id, version, anchor := splitRef(ref)
		if uuid.Validate(id) != nil || version == "" || strings.TrimSpace(anchor) == "" {
			return nil, invalid("案例的上游依据缺少有效修订或锚点")
		}
	}
	return refs, nil
}

// Legacy event rows contain only a payload digest. A registered case
// without both markers cannot safely be assumed to have no local parents.
func (data *State) checkCaseRegistry(ctx context.Context, s Snapshot) error {
	marked := caseMetadata(s.Attributes)
	if !marked && s.SourceType != "library" && s.SourceType != "reference" {
		return nil
	}
	registered, err := ops.SpaceID(s.Space).RegisteredCase(ctx, data.Q(ctx), s.ID)
	if err == nil && registered != marked {
		return domain.ErrSourceNotFound
	}
	return err
}

func readUpstream(s Snapshot, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	return upstreamRefs(s)
}

func (data *State) attachCaseBasis(ctx context.Context, d draft, attrs map[string]string, basis *caseBasis) error {
	if basis == nil && d.version != "" {
		// A human editing a case does not turn it into a new observation.
		refs, err := readUpstream(data.Read(ctx, d.key.Space, d.key.ID, d.version))
		if err != nil {
			return err
		}
		if refs != nil {
			basis = &caseBasis{refs: refs}
		}
	}
	if basis != nil {
		attrs["@case"] = "true"
		attrs["@upstream"] = definitionText(basis.refs)
	}
	return nil
}

func (work *Workspace) caseEvidence(ctx context.Context, req *wiki.WriteCaseRequest, target string) (*caseBasis, error) {
	basis := &caseBasis{refs: []string{}}
	if req.Action == "append" {
		var err error
		basis.refs, err = readUpstream(work.Read(ctx, req.SpaceId, target, req.BaseVersion))
		if err != nil {
			return nil, err
		}
	}
	for _, raw := range req.Evidence {
		ref := strings.TrimSpace(raw)
		id, _, _ := splitRef(ref)
		if uuid.Validate(id) == nil && !slices.Contains(basis.refs, ref) {
			basis.refs = append(basis.refs, ref)
		}
	}
	chain := caseChain{work: work, space: req.SpaceId, target: target, seen: make(map[string]bool)}
	return discardOnError(basis, chain.checkRefs(ctx, readRows(basis.refs, nil)))
}

func (c *caseChain) checkRefs(ctx context.Context, refs queryRows[string]) error {
	return refs.each(func(ref string) error { return c.check(ctx, ref) })
}

// A missing map entry is unseen, false is on the current path and true is
// a fully checked source revision. Each anchor is verified even when its
// document occurs several times in a batch.
type caseChain struct {
	work          *Workspace
	space, target string
	seen          map[string]bool
	historical    bool
}

func (c *caseChain) current(ctx context.Context, ref string) (Snapshot, error) {
	id, version, anchor := splitRef(ref)
	if id == c.target || version == "" || strings.TrimSpace(anchor) == "" {
		return Snapshot{}, invalid("请提供原始证据的完整修订和锚点，不能引用案例自身")
	}
	// A temporary hold clears Latest. Only an explicit historical read
	// may follow that observation, and only while its recorded head still
	// matches. Replacement or revocation invalidates the entire copy.
	doc, err := c.work.store.Read(ctx, c.space, id, "")
	if err != nil || doc.Cursor != version || (!c.historical && doc.Latest != version) {
		return Snapshot{}, invalid("请引用当前空间内仍然有效的原文修订")
	}
	if c.historical {
		if err = c.work.checkHistoricalAccess(ctx, doc); err != nil {
			return Snapshot{}, err
		}
	}
	if !doc.hasCaseAnchor(anchor) {
		return Snapshot{}, invalid("原始证据的锚点无效")
	}
	return doc, nil
}

func (s Snapshot) hasCaseAnchor(anchor string) bool {
	excerpt, err := s.Section(anchor)
	return err == nil && strings.TrimSpace(excerpt) != ""
}

func (c *caseChain) check(ctx context.Context, ref string) error {
	doc, err := c.current(ctx, ref)
	if err != nil {
		return err
	}
	id := doc.ID
	if done, ok := c.seen[id]; ok {
		if !done {
			return invalid("案例依据不能形成循环")
		}
		return nil
	}
	c.seen[id] = false
	if err := c.checkRefs(ctx, readRows(upstreamRefs(doc))); err != nil {
		return err
	}
	c.seen[id] = true
	return nil
}
