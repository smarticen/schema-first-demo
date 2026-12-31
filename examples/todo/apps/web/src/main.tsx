import { mountApp } from "@client/pages/App";
import { TodoList } from "./TodoList";
import "./app.css";

mountApp({
  views: {
    Todo: (route) =>
      route.mode === "list" || route.mode === "detail" ? (
        <TodoList route={route} />
      ) : undefined,
  },
});
