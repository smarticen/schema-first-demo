package server_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "example.com/todo/api/todo/v1"
	app "example.com/todo/app/internal/biz"
	"example.com/todo/internal/biz"
	"example.com/todo/internal/conf"
	"example.com/todo/internal/server"
	"example.com/todo/internal/service"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

const testTodoID = "0190a2f6-6e3e-7c3b-9a1c-1e2f3a4b5c6d"

func TestProtoValidatorTodoRules(t *testing.T) {
	validator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatalf("NewProtoValidator() error = %v", err)
	}

	cases := []struct {
		name    string
		req     proto.Message
		wantErr bool
	}{
		{"create rejects blank title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "  "}}, true},
		{"create accepts title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "ship it"}}, false},
		{"create rejects overlong title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: strings.Repeat("a", 201)}}, true},
		{"get rejects malformed id", &v1.GetTodoRequest{Id: "not-a-uuid"}, true},
		{"get accepts uuid", &v1.GetTodoRequest{Id: testTodoID}, false},
		{"delete rejects malformed id", &v1.DeleteTodoRequest{Id: "not-a-uuid"}, true},
		{"list accepts page size 100", &v1.ListTodosRequest{PageSize: 100}, false},
		{"list rejects page size 101", &v1.ListTodosRequest{PageSize: 101}, true},
		{"update requires mask paths", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Title: "x"}, UpdateMask: &fieldmaskpb.FieldMask{}}, true},
		{"update accepts partial mask", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Completed: true}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"completed"}}}, false},
		{"update rejects blank title in mask", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Title: "  "}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validator.Validate(tc.req)
			if tc.wantErr && err == nil {
				t.Fatal("expected a validation error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

type testRepo struct{ biz.TodoRepo }

func (testRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (testRepo) FindByID(_ context.Context, id uuid.UUID) (*biz.Todo, error) {
	return &biz.Todo{ID: id, Title: "ship it"}, nil
}

func (testRepo) CreateTodo(_ context.Context, item *biz.Todo) (*biz.Todo, error) {
	item.ID = uuid.MustParse(testTodoID)
	return item, nil
}

func TestValidatorMiddlewareRejectsInvalidRequest(t *testing.T) {
	t.Setenv("SF_DEV_LOCAL", "1")
	t.Setenv("SF_TODO_TOKEN", "test-token")
	validator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	repo := testRepo{}
	events := biz.NewEventBus()
	audit := biz.NewAuditUsecase(events)
	todo := biz.NewTodoUsecase(repo, events, audit)
	work := app.Build(biz.Dependencies{TodoRepo: repo, Todo: todo, Events: events})
	opts := server.NewServerOptions(slog.Default(), work)
	reg := server.NewRegistrar(opts, service.NewTodoService(todo, work))
	handler := server.NewHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, reg, work, validator)

	for _, tc := range []struct {
		name, id string
		headers  map[string]string
		want     int
	}{
		{"missing credentials", testTodoID, nil, http.StatusUnauthorized},
		{"malformed id", "not-a-uuid", map[string]string{"X-SF-Local": "1"}, http.StatusBadRequest},
		{"local request", testTodoID, map[string]string{"X-SF-Local": "1"}, http.StatusOK},
		{"bearer token", testTodoID, map[string]string{"Authorization": "Bearer test-token"}, http.StatusOK},
		{"invalid bearer cannot fall back to local", testTodoID, map[string]string{"Authorization": "Bearer wrong", "X-SF-Local": "1"}, http.StatusUnauthorized},
		{"forwarded request", testTodoID, map[string]string{"X-SF-Local": "1", "X-Forwarded-For": "192.0.2.1"}, http.StatusUnauthorized},
		{"other origin", testTodoID, map[string]string{"X-SF-Local": "1", "Origin": "https://example.test"}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://localhost/v1/todos/"+tc.id, nil)
			req.RemoteAddr = "127.0.0.1:12345"
			for key, value := range tc.headers {
				req.Header.Set(key, value)
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("GET returned %d, want %d: %s", res.Code, tc.want, res.Body)
			}
		})
	}

	// A blank title must be rejected before the request can reach the repository.
	req := httptest.NewRequest(http.MethodPost, "http://localhost/v1/todos/create", strings.NewReader(`{"title":"  "}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("blank title returned %d: %s", res.Code, res.Body)
	}
}

// Bind only the current role. The generated policy must resolve its grants.
type roleApplication struct {
	biz.Application
	role string
}

func (a roleApplication) Principal(context.Context) (string, []string, []string, []string, error) {
	return "user", []string{a.role}, nil, nil, nil
}

func TestRoleOnlyRequests(t *testing.T) {
	validator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	repo := testRepo{}
	events := biz.NewEventBus()
	todo := biz.NewTodoUsecase(repo, events, biz.NewAuditUsecase(events))
	work := app.Build(biz.Dependencies{TodoRepo: repo, Todo: todo, Events: events})
	for _, tc := range []struct {
		role        string
		read, write int
	}{
		{"reader", http.StatusOK, http.StatusForbidden},
		{"writer", http.StatusOK, http.StatusOK},
		{"unknown", http.StatusForbidden, http.StatusForbidden},
	} {
		t.Run(tc.role, func(t *testing.T) {
			bound := roleApplication{Application: work, role: tc.role}
			opts := server.NewServerOptions(slog.Default(), bound)
			reg := server.NewRegistrar(opts, service.NewTodoService(todo, bound))
			handler := server.NewHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, reg, bound, validator)
			read := httptest.NewRequest(http.MethodGet, "/v1/todos/"+testTodoID, nil)
			write := httptest.NewRequest(http.MethodPost, "/v1/todos/create", strings.NewReader(`{"title":"ship it"}`))
			write.Header.Set("Content-Type", "application/json")
			check := func(req *http.Request, want int) {
				t.Helper()
				res := httptest.NewRecorder()
				handler.ServeHTTP(res, req)
				if res.Code != want {
					t.Errorf("%s returned %d, want %d: %s", req.Method, res.Code, want, res.Body)
				}
			}
			check(read, tc.read)
			check(write, tc.write)
		})
	}
}
