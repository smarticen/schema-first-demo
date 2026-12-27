import { type Field, first, type Model, models, recordId } from "./fields.js";

export type Panel = { kind: "create" } | { kind: "detail" | "edit"; id: string };
export type Scope = { field: Field; id: string };
export type Route = { model: Model; scope?: Scope; panel?: Panel };

export function href(model: Model, panel?: Panel, scope?: Scope) {
  const path =
    panel?.kind === "create" ? "/new" : panel ? `/${panel.id}${panel.kind === "edit" ? "/edit" : ""}` : "";
  const search = scope ? `?${new URLSearchParams([[scope.field.name, scope.id]])}` : "";
  return `#/${model.name}${path}${search}`;
}

// Only a declared relation and a UUID can form a server-side filter.
// Never turn an invalid deep link into an unfiltered query.
export function routeFor(hash: string): Route | undefined {
  if (!hash || hash === "#" || hash === "#/") return { model: first };
  const match = /^#\/([a-z][a-z0-9_]*)(?:\/([^/?]+)(\/edit)?)?(?:\?([^?]*))?$/.exec(hash);
  if (!match) return;
  const [, name, id, edit, search] = match;
  const model = models.find((item) => item.name === name);
  if (!model) return;
  let panel: Panel | undefined;
  if (id === "new" && !edit) panel = { kind: "create" };
  else if (id) {
    if (!recordId.test(id) || (edit && !model.editable)) return;
    panel = { kind: edit ? "edit" : "detail", id };
  }
  if (!search) return { model, panel };
  const params = new URLSearchParams(search);
  if (params.size !== 1) return;
  const field = model.fields.find((item) => item.reference && item.filterable && params.has(item.name));
  const parent = field && params.get(field.name);
  if (!field || !parent || !recordId.test(parent) || (panel?.kind === "create" && field.outputOnly)) return;
  return { model, panel, scope: { field, id: parent } };
}

export function filterFor(scope?: Scope) {
  return scope ? `${scope.field.name} = ${JSON.stringify(scope.id)}` : "";
}
