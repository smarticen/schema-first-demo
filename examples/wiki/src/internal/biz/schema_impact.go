package biz

import (
	"maps"
	"slices"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Follow both graphs, since removing a dependency does not remove the
// need to review its previous consumers.
func (e *evolution) dependencyGraph(target definitions) map[string][]string {
	reverse := map[string][]string{}
	appendDependencies(reverse, e.published, e.topicTypes)
	appendDependencies(reverse, target, e.targetTopicTypes())
	return reverse
}

func appendDependencies(reverse map[string][]string, graph definitions, topics map[string]string) {
	for id, t := range graph {
		targets := map[string]bool{}
		for _, f := range t.Properties {
			if f != nil && f.TargetType != "" {
				targets[f.TargetType] = true
			}
		}
		// Lists can be maintained on a different type than their owners,
		// even before a relation property has been bound to the list.
		for _, set := range t.OrderedSets {
			if set != nil && topics[set.OwnerId] != "" {
				targets[topics[set.OwnerId]] = true
			}
		}
		for next := range targets {
			reverse[next] = append(reverse[next], id)
		}
	}
}

func includeDependents(ids map[string]bool, reverse map[string][]string) {
	queue := slices.Collect(maps.Keys(ids))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, next := range reverse[id] {
			if !ids[next] {
				ids[next] = true
				queue = append(queue, next)
			}
		}
	}
}

// Preview the complete proposed batch. Changes in questions, ordered sets
// and ranges require checking all candidates, even unclassified carriers.
func (e *evolution) affectedTypes(change *meta.SchemaChange, types definitions) (map[string]bool, bool) {
	all := definitions{}
	maps.Copy(all, e.published)
	maps.Copy(all, types)
	seen := map[string]bool{}
	for id := range all {
		if criteriaChanged(e.published[id], types[id]) {
			for key := range all {
				seen[key] = true
			}
			return seen, true
		}
		if e.change(id, types[id], e.retired[id]).Strategy != "unchanged" {
			seen[id] = true
		}
	}
	if change.Strategy != "unchanged" {
		seen[change.SchemaId] = true
	}
	for id, r := range e.retired {
		if r.strategy == "merge" && e.published[id] != nil {
			seen[r.target] = true
		}
	}
	if change.Strategy == "merge" {
		seen[change.TargetId] = true
	}
	includeDependents(seen, e.dependencyGraph(types))
	return seen, false
}

// A merge exits the original type and rebuilds the same stable topic.
// Both lists use its current address, so the editor can find it before
// publishing. New material has no authoritative address until publication.
func (e *evolution) impact(change *meta.SchemaChange, types definitions) {
	affected, all := e.affectedTypes(change, types)
	if all {
		change.ReviewPageKeys = slices.Clone(e.visiblePageKeys(""))
		change.IndirectPageCount = int32(min(len(change.ReviewPageKeys), 1<<31-1))
	}
	for _, id := range slices.Sorted(maps.Keys(affected)) {
		if id == "" {
			continue
		}
		e.appendImpact(change, types, id)
	}
	slices.Sort(change.AffectedTypes)
	slices.Sort(change.ReviewPageKeys)
	slices.Sort(change.ExitingPageKeys)
}

// A suspended page keeps its internal row to prevent changing a live
// entity into an event. It contributes neither a public key nor a count.
// Filter before slicing samples; never overwrite the internal row set.
func (e *evolution) visiblePageKeys(id string) []string {
	keys := e.pages[id]
	if !slices.Contains(keys, "") {
		return keys
	}
	return slices.DeleteFunc(slices.Clone(keys), func(key string) bool { return key == "" })
}

func (e *evolution) appendImpact(change *meta.SchemaChange, types definitions, id string) {
	current := types[id]
	titleSource := current
	if titleSource == nil {
		titleSource = e.published[id]
	}
	if titleSource == nil {
		return
	}
	pages := e.visiblePageKeys(id)
	if current == nil {
		change.ExitingPageKeys = append(change.ExitingPageKeys, pages...)
	}
	merge := e.retired[id].strategy == "merge"
	if id == change.SchemaId {
		merge = change.Strategy == "merge"
	}
	if current != nil || merge {
		change.ReviewPageKeys = append(change.ReviewPageKeys, pages...)
	}
	if id != change.SchemaId {
		change.AffectedTypes = append(change.AffectedTypes, titleSource.Title)
		change.IndirectPageCount += int32(min(len(pages), 1<<31-1))
	}
}
