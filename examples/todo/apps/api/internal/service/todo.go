package service

import (
	"context"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/aipquery"
	"example.com/todo/internal/domain"
	"github.com/google/uuid"
	"go.einride.tech/aip/fieldbehavior"
	"go.einride.tech/aip/fieldmask"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultTodoPageSize = 20

// TodoService implements todov1.TodoServiceServer.
type TodoService struct {
	todov1.UnimplementedTodoServiceServer

	uc  domain.TodoActions
	app domain.Application
}

// NewTodoService creates a TodoService.
func NewTodoService(uc domain.TodoActions, app domain.Application) *TodoService {
	return &TodoService{uc: uc, app: app}
}

func (s *TodoService) CreateTodo(ctx context.Context, req *todov1.CreateTodoRequest) (*todov1.Todo, error) {
	// Ignore server-owned input without mutating the request used for auditing.
	req = proto.CloneOf(req)
	fieldbehavior.ClearFields(req, annotations.FieldBehavior_OUTPUT_ONLY)
	in := convertTodo(req.GetTodo())
	var item *domain.Todo
	err := s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			if err := s.app.BeforeCreateTodo(ctx, in); err != nil {
				return err
			}
		}
		var err error
		item, err = s.uc.CreateTodo(ctx, in)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterCreateTodo(ctx, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertTodoReply(item), nil
}

func (s *TodoService) GetTodo(ctx context.Context, req *todov1.GetTodoRequest) (*todov1.Todo, error) {
	id, err := parseTodoID(req.GetId())
	if err != nil {
		return nil, err
	}
	item, err := s.uc.GetTodo(ctx, id)
	if err != nil {
		return nil, err
	}
	return convertTodoReply(item), nil
}

func (s *TodoService) ListTodos(ctx context.Context, req *todov1.ListTodosRequest) (*todov1.TodoSet, error) {
	if req.PageSize <= 0 {
		req.PageSize = defaultTodoPageSize
	}
	opts, token, err := todoQuery.Options(req, domain.ErrTodoInvalidArgument)
	if err != nil {
		return nil, err
	}
	items, err := s.uc.ListTodos(ctx, opts...)
	if err != nil {
		return nil, err
	}
	resp := &todov1.TodoSet{}
	resp.Todos, resp.NextPageToken = aipquery.Page(req, token, items, convertTodoReply)
	return resp, nil
}

func (s *TodoService) UpdateTodo(ctx context.Context, req *todov1.UpdateTodoRequest) (*todov1.Todo, error) {
	in := req.GetTodo()
	mask, err := todoFields.UpdateMask(in, req.GetUpdateMask(), domain.ErrTodoInvalidArgument)
	if err != nil {
		return nil, err
	}
	id, err := parseTodoID(in.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.Todo
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.uc.GetTodo(ctx, id)
		if err != nil {
			return err
		}
		current := convertTodoReply(stored)
		// fieldmask.Update(empty) would otherwise apply every populated field.
		if len(mask.Paths) == 0 {
			item = stored
			return nil
		}
		fieldmask.Update(mask, current, in)
		next := convertTodo(current)
		if s.app != nil {
			if err := s.app.BeforeUpdateTodo(ctx, next); err != nil {
				return err
			}
		}
		item, err = s.uc.UpdateTodo(ctx, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return convertTodoReply(item), nil
}

func (s *TodoService) DeleteTodo(ctx context.Context, req *todov1.DeleteTodoRequest) (*emptypb.Empty, error) {
	id, err := parseTodoID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := s.uc.DeleteTodo(ctx, id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseTodoID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrTodoInvalidArgument
	}
	return parsed, nil
}

func convertTodo(in *todov1.Todo) *domain.Todo {
	if in == nil {
		return nil
	}
	id, _ := uuid.Parse(in.GetId())
	out := &domain.Todo{
		ID:        id,
		Title:     in.GetTitle(),
		Content:   in.GetContent(),
		Completed: in.GetCompleted(),
	}
	return out
}

func convertTodoReply(in *domain.Todo) *todov1.Todo {
	if in == nil {
		return nil
	}
	out := &todov1.Todo{
		Id:        in.ID.String(),
		Title:     in.Title,
		Content:   in.Content,
		Completed: in.Completed,
		Status:    todov1.TodoStatus(in.Status),
		CreatedAt: timestamppb.New(in.CreatedAt),
		UpdatedAt: timestamppb.New(in.UpdatedAt),
	}
	return out
}
