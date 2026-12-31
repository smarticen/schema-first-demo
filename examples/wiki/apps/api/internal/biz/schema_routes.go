package biz

import (
	"encoding/json"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// The published definition and its final disposition are sealed together.
// A later draft cannot supply or redirect the route of a retired type.
type sealedDefinition struct {
	meta.MetaSchema
	Strategy string `json:"exit_strategy,omitempty"`
	Target   string `json:"exit_target,omitempty"`
}

func sealedJSON(t *blueprint, exit retirement) json.RawMessage {
	return definitionJSON(sealedDefinition{*t, exit.strategy, exit.target})
}

func (h schemaHistory) readArchived(raw string) error {
	var row sealedDefinition
	if err := json.Unmarshal([]byte(raw), &row); err != nil {
		return err
	}
	move := retirement{row.Strategy, row.Target}
	if row.Id == "" || validateRetirement(move) != nil || move.target == row.Id {
		return invalid("已生效的类型处置记录不完整")
	}
	h.archived[row.Id] = &row.MetaSchema
	h.exits[row.Id] = move
	return nil
}

// A type restored *after* a release froze can be stale when that release
// succeeds. Discard only the stale target. Reapply exactly the published
// disposition to affected fields, using the same preview and consent checks.
func (e *evolution) effectiveExit(id string, requested retirement) (retirement, error) {
	if requested.strategy == "" {
		return requested, nil
	}
	if e.ledger.archived[id] == nil {
		return requested, validateRetirement(requested)
	}
	if requested.strategy != "restore" || requested.target != "" {
		return retirement{}, invalid("类型已退役，请移除过期目标，不能更改已生效的处置方式")
	}
	route := e.ledger.exits[id]
	if validateRetirement(route) != nil {
		return retirement{}, invalid("无法确认已生效的处置方式，请核对历史记录")
	}
	return route, nil
}

func (e *evolution) markObsolete(report *meta.SchemaChange, move retirement) {
	report.Strategy = "obsolete"
	message := "移除过期目标不会更改已生效的处置方式"
	if into := e.queued[move.target]; into != nil {
		message += "。原类型已经并入「" + into.Title + "」"
	}
	report.Warnings = append(report.Warnings, message)
}
