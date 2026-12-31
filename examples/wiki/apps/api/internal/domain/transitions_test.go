package domain

import "testing"

func TestAuditBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"empty", "RecordAudit.publish", "nonempty", false},
		{"nonempty", "RecordAudit.publish", "nonempty", false},
	} {
		state, err := AuditStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = AuditStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := AuditStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "empty", "nonempty"} {
		if state, err := AuditStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestCompilerBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"pending", "CompileSpace.commit", "published", false},
		{"pending", "CompileSpace.rollback", "rolledBack", false},
	} {
		state, err := CompilerStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = CompilerStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := CompilerStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "pending", "published", "rolledBack"} {
		if state, err := CompilerStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestSpaceBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"absent", "CreateSpace", "active", false},
		{"active", "UpdateSpace", "active", false},
		{"active", "DeleteSpace", "deleted", false},
	} {
		state, err := SpaceStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = SpaceStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := SpaceStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "absent", "active", "deleted"} {
		if state, err := SpaceStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestMetaSchemaBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"absent", "CreateMetaSchema", "active", false},
		{"active", "UpdateMetaSchema", "active", false},
		{"active", "DeleteMetaSchema", "deleted", false},
	} {
		state, err := MetaSchemaStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = MetaSchemaStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := MetaSchemaStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "absent", "active", "deleted"} {
		if state, err := MetaSchemaStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestRefreshBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"pending", "TriggerRefresh", "running", false},
		{"running", "finish.success", "succeeded", false},
		{"running", "finish.partial", "partial", false},
		{"running", "finish.failure", "failed", false},
	} {
		state, err := RefreshStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = RefreshStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := RefreshStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "pending", "running", "succeeded", "partial", "failed"} {
		if state, err := RefreshStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestSourceBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"absent", "CreateSource", "pending", false},
		{"pending", "SyncSource.saved", "synced", false},
		{"synced", "SyncSource.saved", "synced", false},
		{"synced", "SyncSource.unchanged", "synced", false},
	} {
		state, err := SourceStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = SourceStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := SourceStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "absent", "pending", "synced"} {
		if state, err := SourceStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestWikiPageBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"absent", "CreateWikiPage", "active", false},
		{"active", "UpdateWikiPage", "active", false},
		{"active", "DeleteWikiPage", "deleted", false},
	} {
		state, err := WikiPageStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = WikiPageStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := WikiPageStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "absent", "active", "deleted"} {
		if state, err := WikiPageStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}

func TestRetrievalBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"pending", "SearchKnowledge.found", "hit", false},
		{"pending", "SearchKnowledge.empty", "miss", false},
	} {
		state, err := RetrievalStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = RetrievalStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := RetrievalStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "pending", "hit", "miss"} {
		if state, err := RetrievalStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}
