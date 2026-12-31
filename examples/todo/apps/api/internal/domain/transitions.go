package domain

import (
	"fmt"

	"github.com/qmuntal/stateless"
)

const (
	AuditInitialState                = "empty"
	AuditStateEmpty                  = "empty"
	AuditStateNonempty               = "nonempty"
	AuditEventTodoV1TodoCreatedEvent = "todo.v1.TodoCreatedEvent"
)

var behaviorAudit = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("empty").Permit("todo.v1.TodoCreatedEvent", "nonempty")
	sm.Configure("nonempty").PermitReentry("todo.v1.TodoCreatedEvent")
	return sm
}()

// AuditStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func AuditStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case AuditStateEmpty, AuditStateNonempty:
		return behaviorStep(behaviorAudit, from, event, target)
	default:
		return from, fmt.Errorf("unknown Audit state %q", from)
	}
}

const (
	TodoInitialState             = "absent"
	TodoStateAbsent              = "absent"
	TodoStateOpen                = "open"
	TodoStateCompleted           = "completed"
	TodoStateDeleted             = "deleted"
	TodoEventCreateTodoOpen      = "CreateTodo.open"
	TodoEventCreateTodoCompleted = "CreateTodo.completed"
	TodoEventUpdateTodoEdit      = "UpdateTodo.edit"
	TodoEventUpdateTodoComplete  = "UpdateTodo.complete"
	TodoEventUpdateTodoReopen    = "UpdateTodo.reopen"
	TodoEventDeleteTodo          = "DeleteTodo"
)

var behaviorTodo = func() *stateless.StateMachine {
	sm := newBehaviorMachine()
	sm.Configure("absent").Permit("CreateTodo.open", "open")
	sm.Configure("absent").Permit("CreateTodo.completed", "completed")
	sm.Configure("open").PermitReentry("UpdateTodo.edit")
	sm.Configure("open").Permit("UpdateTodo.complete", "completed")
	sm.Configure("open").PermitReentry("UpdateTodo.reopen")
	sm.Configure("open").Permit("DeleteTodo", "deleted")
	sm.Configure("completed").PermitReentry("UpdateTodo.edit")
	sm.Configure("completed").PermitReentry("UpdateTodo.complete")
	sm.Configure("completed").Permit("UpdateTodo.reopen", "open")
	sm.Configure("completed").Permit("DeleteTodo", "deleted")
	return sm
}()

// TodoStep returns a legal next state without applying any effects.
// Supply the target when several transitions share the same source and event.
// Rejected transitions preserve the caller's state.
func TodoStep(from, event string, target ...string) (string, error) {
	// Never allow unknown state names into stateless's representation cache.
	switch from {
	case TodoStateAbsent, TodoStateOpen, TodoStateCompleted, TodoStateDeleted:
		return behaviorStep(behaviorTodo, from, event, target)
	default:
		return from, fmt.Errorf("unknown Todo state %q", from)
	}
}
