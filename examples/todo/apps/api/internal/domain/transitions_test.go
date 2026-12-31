package domain

import "testing"

func TestAuditBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"empty", "todo.v1.TodoCreatedEvent", "nonempty", false},
		{"nonempty", "todo.v1.TodoCreatedEvent", "nonempty", false},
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

func TestTodoBehavior(t *testing.T) {
	for _, edge := range []struct {
		from, event, to string
		choice          bool
	}{
		{"absent", "CreateTodo.open", "open", false},
		{"absent", "CreateTodo.completed", "completed", false},
		{"open", "UpdateTodo.edit", "open", false},
		{"open", "UpdateTodo.complete", "completed", false},
		{"open", "UpdateTodo.reopen", "open", false},
		{"open", "DeleteTodo", "deleted", false},
		{"completed", "UpdateTodo.edit", "completed", false},
		{"completed", "UpdateTodo.complete", "completed", false},
		{"completed", "UpdateTodo.reopen", "open", false},
		{"completed", "DeleteTodo", "deleted", false},
	} {
		state, err := TodoStep(edge.from, edge.event, edge.to)
		if err != nil || state != edge.to {
			t.Errorf("explicit %+v: got %q, %v", edge, state, err)
		}
		state, err = TodoStep(edge.from, edge.event)
		if edge.choice {
			if err == nil || state != edge.from {
				t.Errorf("ambiguous %+v: got %q, %v", edge, state, err)
			}
		} else if err != nil || state != edge.to {
			t.Errorf("automatic %+v: got %q, %v", edge, state, err)
		}
		if state, err := TodoStep(edge.from, edge.event, ""); err == nil || state != edge.from {
			t.Errorf("accepted invalid outcome %+v", edge)
		}
	}
	for _, from := range []string{"", "absent", "open", "completed", "deleted"} {
		if state, err := TodoStep(from, ""); err == nil || state != from {
			t.Errorf("accepted empty event in %q", from)
		}
	}
}
