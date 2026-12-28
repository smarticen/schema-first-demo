import assert from "node:assert/strict";
import { test } from "node:test";
import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import { childrenOf, first, models, referenced } from "../.build/src/fields.js";
import { ResourceSchema, ResourceService, resource, resources } from "../.build/src/gen/resource.js";
import { can, services } from "../.build/src/gen/sdk.js";
import { accessFor, filterFor, href, routeFor } from "../.build/src/routes.js";

const id = "8ab1126c-9544-411b-9c0b-a11a8de728ff";

test("the initial route and the single-resource client use the first contract", () => {
  assert.equal(resource.name, first.name);
  assert.equal(ResourceSchema, first.schema);
  assert.equal(ResourceService, first.service);
  assert.equal(routeFor("").model, first);
  assert.deepEqual(
    models.map((m) => m.name),
    resources.map((r) => r.name),
  );
});

for (const model of models) {
  test(`${model.name} uses the registered service and the same fields as its schema`, () => {
    assert.equal(services[model.service.typeName], model.service);
    if (model.displayField) {
      assert.equal(model.primary.name, model.displayField);
      assert.equal(model.primary.kind, "string");
      assert.equal(model.primary.reference, undefined);
    }
    const fields = model.schema.fields.filter(
      (field) => !["id", "status", "created_at", "updated_at"].includes(field.name),
    );
    assert.deepEqual(
      model.fields.map((f) => [f.name, f.localName]),
      fields.map((f) => [f.name, f.localName]),
    );
    const record = create(model.schema, { id });
    assert.deepEqual(fromBinary(model.schema, toBinary(model.schema, record)), record);
  });

  test(`${model.name} navigation and actions follow the resource's RPC permissions`, () => {
    const methods = model.methods;
    for (const method of Object.values(methods)) {
      assert.equal(method.parent, model.service);
    }
    for (const principal of [null, { id: "reader", permissions: [`${model.name}:read`] }]) {
      const grants = accessFor(model, principal);
      assert.equal(grants.list, can(methods.list, principal));
      assert.equal(grants.detail, can(methods.get, principal));
      assert.equal(grants.create, can(methods.create, principal));
      assert.equal(grants.edit, model.editable && grants.detail && can(methods.update, principal));
      assert.equal(grants.remove, can(methods.remove, principal));
    }
    // A reference filter is never an access grant.
    assert.equal(routeFor("/?invalid=1"), undefined);
    assert.equal(routeFor("", model).model, model);
    assert.equal(routeFor(`#/${model.name}/${id}`).panel.id, id);
  });

  test(`${model.name} links round trip and unrelated filters fail closed`, () => {
    const panels = [undefined, { kind: "create" }, { kind: "detail", id }];
    if (model.editable) panels.push({ kind: "edit", id });
    for (const panel of panels) {
      const url = href(model, panel);
      const parsed = routeFor(url);
      assert.equal(parsed.model, model);
      assert.deepEqual(parsed.panel, panel);
      assert.equal(filterFor(parsed.scope), "");
      assert.equal(routeFor(`${url}?id=${id}`), undefined);
    }
    assert.equal(routeFor(`${href(model)}/new/edit`), undefined);
    assert.equal(routeFor(`${href(model)}/invalid`), undefined);
    for (const field of model.fields.filter((f) => f.reference)) {
      const scope = { field, id };
      const url = href(model, undefined, scope);
      const target = referenced(field);
      assert.equal(target.name, field.reference.name);
      if (!field.filterable) {
        assert.equal(routeFor(url), undefined);
        continue;
      }
      assert.ok(childrenOf(target).some((c) => c.model === model && c.field === field));
      assert.equal(filterFor(routeFor(url).scope), `${field.name} = "${id}"`);
      assert.equal(routeFor(`${url}%22%20OR%20true`), undefined);
      assert.equal(routeFor(`${url}&${field.name}=${id}`), undefined);
      const createUrl = href(model, { kind: "create" }, scope);
      assert.deepEqual(routeFor(createUrl)?.scope, field.outputOnly ? undefined : scope);
    }
  });
}
