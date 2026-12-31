package biz

import "testing"

func TestPublishedRoutesPreferSuccessfulFrozenDisposition(t *testing.T) {
	e := orderPlan(1)
	t1 := e.published["product"]
	e.ledger = schemaHistory{archived: definitions{}, exits: map[string]retirement{}}
	earlier := retirement{"merge", "other"}
	if err := e.ledger.readArchived(string(sealedJSON(t1, earlier))); err != nil {
		t.Fatal(err)
	}
	e.retired[t1.Id] = retirement{"archive", ""}
	current, err := e.effectiveExit(t1.Id, retirement{"restore", ""})
	if err != nil || current != earlier || e.ledger.archived[t1.Id].Title != t1.Title {
		t.Fatal(current, err)
	}
	if _, err := e.effectiveExit(t1.Id, retirement{"merge", "guide"}); err == nil {
		t.Fatal("reassigned a frozen exit")
	}
	if err := e.ledger.readArchived(string(definitionJSON(e.published["guide"]))); err == nil {
		t.Fatal("accepted an archived definition without a disposition")
	}
	if e.ledger.archived["guide"] != nil || len(e.ledger.exits) != 1 {
		t.Fatal("invalid archive changed the published routes")
	}
	if err := e.ledger.readArchived(string(sealedJSON(t1, retirement{"merge", "product"}))); err == nil {
		t.Fatal("accepted a self-loop")
	}
}
