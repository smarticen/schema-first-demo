package biz

import (
	"iter"
	"slices"
	"strings"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

// The questions define HOW to use the owner's list. Each actual link and
// each member of the list still needs an identifiable source observation.
func (c *factCatalog) dropSuperseded(inv *inventory) {
	for id, t := range c.topics {
		t.facts = slices.DeleteFunc(slices.Clone(t.facts), func(f *wiki.AttributeFact) bool {
			return f == nil || len(f.Evidence) == 0 || slices.ContainsFunc(f.Evidence, inv.unusableObservation)
		})
		c.topics[id] = t
	}
}

func (inv *inventory) unusableObservation(ref string) bool {
	id, _, _ := splitRef(ref)
	return inv.expired(ref) || inv.docs[id].derived
}

type factSlot struct {
	Subject, Field, Selected string
}
type factNeed struct {
	Slot    factSlot
	Choices []string
}

func (c *factCatalog) dependencies(k factKey) ([]factNeed, error) {
	q, _ := c.Question(k.Question)
	if q.OwnerRelation == "" {
		return nil, nil
	}
	t, owner := c.topics[k.Topic], c.topics[k.Owner]
	var required []factNeed
	add := func(slot factSlot, lookup string) error {
		alternatives := c.topics[slot.Subject].observations(slot.Field, lookup)
		if len(alternatives) == 0 {
			return invalid("所属关系或关联取值缺少当前原件依据")
		}
		required = append(required, factNeed{slot, alternatives})
		return nil
	}
	if err := add(factSlot{k.Topic, q.OwnerRelation, k.Owner}, owner.key); err != nil {
		return nil, err
	}
	for name, value := range k.literalTerms(q) {
		f := propertyByKey(c.definitions[t.schema], name)
		if f == nil || f.RefRelationProp == "" {
			continue
		}
		_, key, _ := strings.Cut(f.RefRelationProp, ".")
		if err := add(factSlot{k.Owner, key, value}, value); err != nil {
			return nil, err
		}
	}
	return required, nil
}

// Only one explicitly keyed original is admissible per observation.
// Ordinary prose headers cannot establish an owner or a condition.
func (t servingTopic) fieldEvidence(key string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, f := range t.facts {
			if f == nil || f.Key != key || len(f.Evidence) != 1 {
				continue
			}
			ref := f.Evidence[0]
			if _, _, anchor := splitRef(ref); strings.HasPrefix(anchor, "field/") && !yield(f.Value, ref) {
				return
			}
		}
	}
}

func (t servingTopic) observations(key, value string) []string {
	var refs []string
	for raw, ref := range t.fieldEvidence(key) {
		if slices.Contains(choices(raw), value) {
			refs = uniqueAppend(refs, ref)
		}
	}
	slices.Sort(refs)
	return refs
}

func (r factRecord) references() []string {
	refs := slices.Clone(r.Joint)
	for _, need := range r.Needs {
		refs = append(refs, need.Choices...)
	}
	return refs
}

// The alternatives of a dynamic field are separate from the conjunction
// declared by the original author. Preserve their intersection across cuts.
func (v factView) group(old, now factRecord) []string {
	if len(old.Needs) != len(now.Needs) || !v.fits(now.Joint) {
		return nil
	}
	options := make([][]string, 0, len(now.Needs))
	for i, available := range now.Needs {
		if old.Needs[i].Slot != available.Slot {
			return nil
		}
		var retained []string
		for _, ref := range available.Choices {
			if slices.Contains(old.Needs[i].Choices, ref) && v.fits([]string{ref}) {
				retained = append(retained, ref)
			}
		}
		if len(retained) == 0 {
			return nil
		}
		options = append(options, retained)
	}
	return coverDependencies(slices.Clone(now.Joint), options, v.budget)
}

// A later choice can also discharge an earlier obligation. Keep the whole
// source-declared conjunction and remove only choices no longer needed by
// any slot. This also prevents unnecessary documents in the source footer.
func coverDependencies(group []string, options [][]string, budget int) []string {
	chosen := chooseDependencies(group, options, budget)
	for i := len(group); i < len(chosen); {
		if necessaryAnchor(chosen, options, i) {
			i++
			continue
		}
		chosen = slices.Delete(chosen, i, i+1)
	}
	return chosen
}

func necessaryAnchor(chosen []string, options [][]string, i int) bool {
	for _, choices := range options {
		if !slices.ContainsFunc(choices, func(ref string) bool {
			return ref != chosen[i] && slices.Contains(chosen, ref)
		}) {
			return true
		}
	}
	return false
}

// One catalog anchor can witness more than one selection. Try alternatives
// with different remaining obligations before declaring the budget too small.
func chooseDependencies(group []string, options [][]string, budget int) []string {
	var todo [][]string
	for _, choices := range options {
		if !slices.ContainsFunc(choices, func(ref string) bool { return slices.Contains(group, ref) }) {
			todo = append(todo, choices)
		}
	}
	if len(todo) == 0 {
		return group
	}
	if len(group) >= budget {
		return nil
	}
	tried := map[string]bool{}
	for _, ref := range todo[0] {
		var pattern []int
		for i, choices := range todo {
			if slices.Contains(choices, ref) {
				pattern = append(pattern, i)
			}
		}
		key := definitionText(pattern)
		if tried[key] {
			continue
		}
		tried[key] = true
		if ready := chooseDependencies(append(group, ref), todo[1:], budget); len(ready) > 0 {
			return ready
		}
	}
	return nil
}
