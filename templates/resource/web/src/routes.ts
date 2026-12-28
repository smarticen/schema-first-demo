import { generatePath, matchRoutes, type Path, parsePath } from "react-router";
import { type Field, first, type Model, models, recordId } from "./fields.js";
import { mayAccess, type Principal } from "./gen/sdk.js";

export type Panel = { kind: "create" } | { kind: "detail" | "edit"; id: string };
export type Scope = { field: Field; id: string };
export type Route = { model: Model; scope?: Scope; panel?: Panel };

// The starter's reference filter is not an authorization scope.
export function accessFor({ methods, editable }: Model, principal?: Principal | null) {
  const detail = mayAccess(methods.get, principal);
  return {
    list: mayAccess(methods.list, principal),
    detail,
    create: mayAccess(methods.create, principal),
    edit: editable && detail && mayAccess(methods.update, principal),
    remove: mayAccess(methods.remove, principal),
  };
}

const patterns = {
  list: "/:name",
  create: "/:name/new",
  detail: "/:name/:id",
  edit: "/:name/:id/edit",
} as const;

const routes = Object.entries(patterns).map(([id, path]) => ({ id, path, caseSensitive: true }));

export function href(model: Model, panel?: Panel, scope?: Scope) {
  const path = generatePath(patterns[panel?.kind ?? "list"], {
    name: model.name,
    id: panel && "id" in panel ? panel.id : null,
  });
  const search = scope ? `?${new URLSearchParams([[scope.field.name, scope.id]])}` : "";
  return path + search;
}

// Only a declared relation and a UUID can form a server-side filter.
// Never turn an invalid deep link into an unfiltered query.
export function routeFor(location: string | Partial<Path>, start = first): Route | undefined {
  const path = typeof location === "string" ? parsePath(location.replace(/^#/, "")) : location;
  if (path.hash) return;
  if (!path.pathname || path.pathname === "/") return path.search ? undefined : { model: start };
  const match = matchRoutes(routes, path)?.[0];
  if (!match) return;
  const { name, id } = match.params;
  const model = models.find((item) => item.name === name);
  if (!model) return;
  let panel: Panel | undefined;
  if (match.route.id === "create") panel = { kind: "create" };
  else if (id) {
    const edit = match.route.id === "edit";
    if (!recordId.test(id) || (edit && !model.editable)) return;
    panel = { kind: edit ? "edit" : "detail", id };
  }
  if (!path.search) return { model, panel };
  const params = new URLSearchParams(path.search);
  if (params.size !== 1) return;
  const field = model.fields.find((item) => item.reference && item.filterable && params.has(item.name));
  const parent = field && params.get(field.name);
  if (!field || !parent || !recordId.test(parent) || (panel?.kind === "create" && field.outputOnly)) return;
  return { model, panel, scope: { field, id: parent } };
}

export function filterFor(scope?: Scope) {
  return scope ? `${scope.field.name} = ${JSON.stringify(scope.id)}` : "";
}
