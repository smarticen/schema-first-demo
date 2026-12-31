package server

import (
	"github.com/go-kratos/kratos/v3/transport/http"
)

func (r *Registrar) registerConnect(srv *http.Server) {
	routes := srv.Route("/rpc")

	connectUnary(routes, "/todo.v1.TodoService/CreateTodo", r.todo.CreateTodo)

	connectUnary(routes, "/todo.v1.TodoService/ListTodos", r.todo.ListTodos)

	connectUnary(routes, "/todo.v1.TodoService/GetTodo", r.todo.GetTodo)

	connectUnary(routes, "/todo.v1.TodoService/UpdateTodo", r.todo.UpdateTodo)

	connectUnary(routes, "/todo.v1.TodoService/DeleteTodo", r.todo.DeleteTodo)

}
