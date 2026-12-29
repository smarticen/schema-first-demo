package behavior_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	auditv1 "example.com/todo/api/audit/v1"
	arch "example.com/todo/api/sf/arch/v2"
	todov1 "example.com/todo/api/todo/v1"
	app "example.com/todo/app/internal/biz"
	"example.com/todo/internal/biz"
	"example.com/todo/internal/conf"
	"example.com/todo/internal/data"
	"example.com/todo/internal/service"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type step struct {
	Source string `json:"source"`
	Event  string `json:"event"`
	Target string `json:"target"`
}

type trace struct {
	Service string `json:"service"`
	ID      string `json:"id"`
	Steps   []step `json:"steps"`
}

// The operations below are independent of the descriptors. Compare both
// directions so a new edge without an execution witness fails the test.
func checkBehavior(t *testing.T, svc protoreflect.ServiceDescriptor, initial string, terminal []string, observed []step) {
	t.Helper()
	if svc == nil || !proto.HasExtension(svc.Options(), arch.E_Cell) {
		t.Fatal("missing service or cell declaration in generated descriptors")
	}
	cell := proto.GetExtension(svc.Options(), arch.E_Cell).(*arch.CellOptions)
	b := cell.GetBehavior()
	if b == nil || b.Initial != initial || !slices.Equal(b.Terminal, terminal) {
		t.Fatalf("%s: expected initial %q and terminal %v, got %v", svc.FullName(), initial, terminal, b)
	}
	seen := make(map[step]bool)
	states := map[string]bool{initial: true}
	for _, s := range observed {
		seen[s] = true
		states[s.Source], states[s.Target] = true, true
	}
	for _, edge := range b.Transitions {
		s := step{edge.Source, edge.Event, edge.Target}
		if !seen[s] {
			t.Errorf("%s: unobserved or duplicate transition %+v", svc.FullName(), s)
		}
		delete(seen, s)
	}
	for s := range seen {
		t.Errorf("%s: undeclared transition %+v", svc.FullName(), s)
	}
	for _, name := range b.States {
		if !states[name] {
			t.Errorf("%s: unobserved or duplicate state %q", svc.FullName(), name)
		}
		delete(states, name)
	}
	if len(states) != 0 {
		t.Errorf("%s: undeclared states %v", svc.FullName(), states)
	}
}

// Use the same migration history and generated repository as the application.
// A separate connection observes the committed row, including the tombstone.
func todoStore(t *testing.T) (*sql.DB, biz.TodoRepo) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todo.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	files, err := filepath.Glob("../../../schema/sql/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("missing migrations: %v", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	store, closeStore, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Source: path}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeStore)
	return db, data.NewTodoRepo(store)
}

func storedState(t *testing.T, db *sql.DB, id string) string {
	t.Helper()
	var status todov1.TodoStatus
	var completed bool
	if err := db.QueryRowContext(t.Context(), "SELECT status, completed FROM todos WHERE id = ?", id).Scan(&status, &completed); err != nil {
		t.Fatal(err)
	}
	switch status {
	case todov1.TodoStatus_TODO_STATUS_DELETED:
		return "deleted"
	case todov1.TodoStatus_TODO_STATUS_ACTIVE:
		if completed {
			return "completed"
		}
		return "open"
	default:
		t.Fatalf("unexpected persisted status %v", status)
		return ""
	}
}

func TestTodoAndAuditBehavior(t *testing.T) {
	db, repo := todoStore(t)
	bus := biz.NewEventBus()
	var published []*todov1.TodoCreatedEvent
	bus.Subscribe(string(proto.MessageName((*todov1.TodoCreatedEvent)(nil))), func(_ context.Context, raw any) error {
		event, ok := raw.(*todov1.TodoCreatedEvent)
		if !ok || event == nil {
			t.Fatalf("invalid TodoCreatedEvent %T", raw)
		}
		published = append(published, proto.CloneOf(event))
		return nil
	})
	uc := biz.NewTodoUsecase(repo, bus, biz.NewAuditUsecase(bus))
	application := app.Build(biz.Dependencies{TodoRepo: repo, Todo: uc, Events: bus})
	svc := service.NewTodoService(uc, application)
	var records bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&records, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	rt := biz.NewApplicationRuntimes(application)[0]
	done := make(chan error, 1)
	ctx := t.Context()
	go func() { done <- rt.Start(ctx) }()

	var created []*todov1.Todo
	var writes []step
	var traces []trace
	todos := todov1.File_todo_v1_todo_proto.Services().ByName("TodoService")
	for _, initial := range []string{"open", "completed"} {
		item, steps := traceTodo(t, svc, db, initial == "completed")
		created = append(created, item)
		writes = append(writes, steps...)
		// Give each row its own deterministic name. Never export the real ID.
		traces = append(traces, trace{string(todos.FullName()), initial, steps})
	}
	checkBehavior(t, todos, "absent", []string{"deleted"}, writes)

	// Drain accepted events before reading the single writer's actual log.
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rt.Stop(deadline); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.Done():
		t.Fatal(deadline.Err())
	}
	handled := checkAudit(t, &records, created, published)
	if path := os.Getenv("SF_BEHAVIOR_TRACES"); path != "" {
		audit := auditv1.File_audit_v1_audit_proto.Services().ByName("AuditService")
		traces = append(traces, trace{string(audit.FullName()), "writer", handled})
		data, err := json.Marshal(traces)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func traceTodo(t *testing.T, svc *service.TodoService, db *sql.DB, completed bool) (*todov1.Todo, []step) {
	t.Helper()
	item, err := svc.CreateTodo(t.Context(), &todov1.CreateTodoRequest{Todo: &todov1.Todo{Title: "plan", Content: "notes", Completed: completed}})
	if err != nil {
		t.Fatal(err)
	}
	id := item.GetId()
	var writes []step
	state := "absent" // A fresh server-assigned ID begins its own trace.
	observe := func(event string) {
		next := storedState(t, db, id)
		writes = append(writes, step{state, event, next})
		state = next
	}
	if completed {
		observe("CreateTodo.completed")
	} else {
		observe("CreateTodo.open")
	}
	// Send the opposite completion value outside the mask, then write
	// the current value explicitly and finally toggle it.
	for _, change := range []struct {
		field string
		value bool
	}{{"title", !completed}, {"completed", completed}, {"completed", !completed}} {
		patch := &todov1.Todo{Id: id, Title: "ignored", Content: "ignored", Completed: change.value}
		if change.field == "title" {
			patch.Title = "  revised  "
		}
		req := &todov1.UpdateTodoRequest{
			Todo:       patch,
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{change.field}},
		}
		got, err := svc.UpdateTodo(t.Context(), req)
		if err != nil || got.GetTitle() != "revised" || got.GetContent() != "notes" ||
			got.GetId() != id || !proto.Equal(got.GetCreatedAt(), item.GetCreatedAt()) {
			t.Fatalf("masked update %s: %v, %v", change.field, got, err)
		}
		switch {
		case change.field != "completed":
			observe("UpdateTodo.edit")
		case change.value:
			observe("UpdateTodo.complete")
		default:
			observe("UpdateTodo.reopen")
		}
	}
	if _, err := svc.DeleteTodo(t.Context(), &todov1.DeleteTodoRequest{Id: id}); err != nil {
		t.Fatal(err)
	}
	observe("DeleteTodo")
	checkDeleted(t, svc, id)
	return item, writes
}

func checkDeleted(t *testing.T, svc *service.TodoService, id string) {
	t.Helper()
	if _, err := svc.GetTodo(t.Context(), &todov1.GetTodoRequest{Id: id}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("get deleted todo: %v", err)
	}
	if _, err := svc.UpdateTodo(t.Context(), &todov1.UpdateTodoRequest{
		Todo: &todov1.Todo{Id: id, Completed: true}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"completed"}},
	}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("update deleted todo: %v", err)
	}
	if _, err := svc.DeleteTodo(t.Context(), &todov1.DeleteTodoRequest{Id: id}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("delete deleted todo: %v", err)
	}
}

func checkAudit(t *testing.T, records *bytes.Buffer, created []*todov1.Todo, published []*todov1.TodoCreatedEvent) []step {
	t.Helper()
	if len(published) != len(created) {
		t.Fatalf("got %d published events for %d creates", len(published), len(created))
	}
	decoder := json.NewDecoder(records)
	var handled []step
	state := "empty"
	for i, item := range created {
		event := published[i]
		if event.GetId() != item.GetId() || !proto.Equal(event.GetCreatedAt(), item.GetCreatedAt()) || event.GetTitle() != "" {
			t.Fatalf("unexpected audit snapshot for %s", item.GetId())
		}
		var record struct {
			Message   string    `json:"msg"`
			Ordinal   int       `json:"ordinal"`
			ID        string    `json:"todo_id"`
			CreatedAt time.Time `json:"created_at"`
		}
		if err := decoder.Decode(&record); err != nil || record.Message != "todo.created" || record.ID != item.GetId() ||
			record.Ordinal != i+1 || !record.CreatedAt.Equal(item.GetCreatedAt().AsTime()) {
			t.Fatalf("expected audit %d for %s, got %+v, %v", i+1, item.GetId(), record, err)
		}
		handled = append(handled, step{state, string(proto.MessageName(event)), "nonempty"})
		state = "nonempty"
	}
	if decoder.More() {
		t.Fatal("unexpected extra audit record")
	}
	checkBehavior(t, auditv1.File_audit_v1_audit_proto.Services().ByName("AuditService"), "empty", nil, handled)
	return handled
}
