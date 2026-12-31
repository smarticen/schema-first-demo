/** @jsxRuntime automatic */
import { useContext, useLayoutEffect, useRef, type ReactNode } from "react";
import { clone, create, fromJson, type DescMessage, type DescMethodUnary, type JsonObject, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import { FeatureSet_FieldPresence } from "@bufbuild/protobuf/wkt";
import { isReflectMessage, reflect, type ReflectMessage } from "@bufbuild/protobuf/reflect";
import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import { Fields, Identity, validate, type Choice, type Column } from "./fields.js";
import { can, type Principal } from "../sdk.js";
import { commands, type ViewId } from "../views.js";

export * from "./fields.js";

// Host-selected commands. No routes, subscriptions or writes at import time.
type CommandProps<I extends DescMessage, O extends DescMessage, K extends keyof MessageShape<I> & string> = {
  fields: readonly K[];
  fixed: MessageInitShape<I> & Partial<Record<NoInfer<K>, never>>;
  draft?: Partial<Pick<MessageShape<I>, NoInfer<K>>>;
  transport: Transport;
  principal?: Principal | null;
  invalidate: (view: ViewId) => void;
  onSuccess?: (result: MessageShape<O>) => void;
  labels?: Partial<Record<NoInfer<K>, string>>;
  placeholders?: Partial<Record<NoInfer<K>, string>>;
  choices?: { [P in NoInfer<K>]?: NonNullable<MessageShape<I>[P]> extends string ? readonly Choice[] : never };
  submitLabel?: ReactNode;
  children?: ReactNode;
  className?: string;
  onCancel?: () => void;
};

// Read the actual request scope, including explicit presence and oneof cases.
// An absent optional is different from an implicit zero.
function commandScope(input: ReflectMessage, path: string) {
  if (!path) return "";
  let value: unknown = input;
  for (const name of path.split(".")) {
    if (!isReflectMessage(value)) return "";
    const field = value.fields.find(f => f.name === name);
    if (!field || (field.presence !== FeatureSet_FieldPresence.IMPLICIT && !value.isSet(field))) return "";
    value = value.get(field);
  }
  return String(value);
}

function commandForm<I extends DescMessage, O extends DescMessage, K extends keyof MessageShape<I> & string = never>(
  command: {
    method: DescMethodUnary<I, O>;
    run: (transport: Transport, input: MessageShape<I>, invalidate: (view: ViewId) => void) => Promise<MessageShape<O>>;
  },
  scopeField: string,
  editable: readonly Omit<Column<K>, "descriptor">[],
  required: readonly [name: string, nonZero: boolean][],
) {
  const { input } = command.method;
  return function CommandForm<S extends K>({ fields, fixed, draft, transport, principal, invalidate,
    onSuccess, submitLabel = "提交", ...props }: CommandProps<I, O, S>) {
    const identity = useContext(Identity);
    const user = principal === undefined ? identity : principal;
    const scope = commandScope(reflect(input, create(input, fixed)), scopeField);
    const allowed = can(command.method, user, scope);
    // A grant may be revoked while the validator loads. Never send an old
    // submission or deliver its result to the next signed-in user.
    const session = useRef<AbortController | null>(null);
    useLayoutEffect(() => {
      const active = new AbortController();
      session.current = active;
      return () => active.abort();
    }, [allowed, user?.id, scope, transport]);
    if (!allowed) return null;
    const columns = fields.map((key): Column<S> => {
      const field = editable.find(f => f.key === key);
      const descriptor = input.fields.find(f => f.localName === key);
      if (!field || !descriptor) throw new Error("Not an editable command field: " + key);
      if (Object.hasOwn(fixed, key)) throw new Error("Cannot edit a fixed command field: " + key);
      return { ...field, key, descriptor };
    });
    if (new Set(fields).size !== fields.length) throw new Error("Duplicate command fields");

    async function save(raw: JsonObject) {
      const active = session.current;
      const request = clone(input, create(input, fixed));
      const values = columns.length ? fromJson(input, raw) : undefined;
      for (const { key, descriptor } of columns) {
        if (Object.hasOwn(fixed, key)) throw new Error("Cannot edit a fixed command field: " + key);
        if (Object.hasOwn(raw, descriptor.jsonName)) {
          if (values && raw[descriptor.jsonName] !== null) request[key] = values[key];
        } else if (draft && Object.hasOwn(draft, key) && draft[key] !== undefined) {
          request[key] = draft[key];
        }
      }
      const message = reflect(input, request);
      for (const [name, nonZero] of required) {
        const field = input.fields.find(f => f.name === name);
        if (!field || !message.isSet(field)) throw new Error(name + " is required");
        const value = message.get(field);
        if (nonZero && (!value || value instanceof Uint8Array && !value.length)) throw new Error(name + " must be non-zero");
      }
      await validate(input, request);
      if (!active || active.signal.aborted || commandScope(message, scopeField) !== scope || !can(command.method, user, scope)) {
        throw new ConnectError("Command access changed", Code.PermissionDenied);
      }
      // commands.run owns post-commit invalidation. No mutation retries.
      const stillAllowed = () => !active.signal.aborted && can(command.method, user, scope);
      const output = await command.run(transport, request, view => {
        if (stillAllowed()) return invalidate(view);
      });
      if (stillAllowed() && onSuccess) {
        try { await onSuccess(output); }
        catch (error) { console.error("Command success callback failed", error); }
      }
    }
    return <Fields {...props} key={JSON.stringify([user?.id, scope, fields])} columns={columns} initial={draft ?? {}}
      submitLabel={submitLabel} save={save} />;
  };
}

// Use a React key when changing the host's target or replacing its draft.
export const commandForms = {
  "/metaschema.v1.MetaSchemaService/CreateMetaSchema": /* @__PURE__ */ commandForm(commands["/metaschema.v1.MetaSchemaService/CreateMetaSchema"], "meta_schema.space_id", [
  ], [["meta_schema", true], ]),
  "/metaschema.v1.MetaSchemaService/UpdateMetaSchema": /* @__PURE__ */ commandForm(commands["/metaschema.v1.MetaSchemaService/UpdateMetaSchema"], "meta_schema.space_id", [
  ], [["meta_schema", true], ["update_mask", true], ]),
  "/source.v1.SourceService/CreateSource": /* @__PURE__ */ commandForm(commands["/source.v1.SourceService/CreateSource"], "source.space_id", [
  ], [["source", true], ]),
  "/source.v1.SourceService/UpdateSource": /* @__PURE__ */ commandForm(commands["/source.v1.SourceService/UpdateSource"], "source.space_id", [
  ], [["source", true], ["update_mask", true], ]),
  "/space.v1.SpaceService/AcceptInvitation": /* @__PURE__ */ commandForm(commands["/space.v1.SpaceService/AcceptInvitation"], "", [
    { key: "token", label: "token", kind: "string" },
    { key: "invitationId", label: "invitation id", kind: "string" },
  ], []),
  "/space.v1.SpaceService/IssueAgentToken": /* @__PURE__ */ commandForm(commands["/space.v1.SpaceService/IssueAgentToken"], "space_id", [
    { key: "label", label: "label", kind: "string" },
    { key: "folderId", label: "folder id", kind: "string" },
  ], []),
  "/wiki.v1.WikiService/ReviewCase": /* @__PURE__ */ commandForm(commands["/wiki.v1.WikiService/ReviewCase"], "space_id", [
    { key: "id", label: "id", kind: "string" },
    { key: "tag", label: "tag", kind: "string", min: 64, max: 64 },
    { key: "approve", label: "approve", kind: "bool" },
  ], []),
  "/wiki.v1.WikiService/SaveCompleteDocument": /* @__PURE__ */ commandForm(commands["/wiki.v1.WikiService/SaveCompleteDocument"], "space_id", [
    { key: "id", label: "id", kind: "string" },
    { key: "baseVersion", label: "base version", kind: "string" },
    { key: "sequence", label: "sequence", kind: "int64" },
    { key: "title", label: "title", kind: "string", min: 1, max: 512 },
  ], []),
  "/wiki.v1.WikiService/SyncDocument": /* @__PURE__ */ commandForm(commands["/wiki.v1.WikiService/SyncDocument"], "space_id", [
    { key: "id", label: "id", kind: "string" },
    { key: "after", label: "after", kind: "int64" },
    { key: "mutation", label: "mutation", kind: "string" },
  ], []),
  "/wiki.v1.WikiService/WriteCase": /* @__PURE__ */ commandForm(commands["/wiki.v1.WikiService/WriteCase"], "space_id", [
    { key: "folderId", label: "folder id", kind: "string" },
    { key: "system", label: "system", kind: "string", min: 1, max: 128 },
    { key: "caseId", label: "case id", kind: "string", min: 1, max: 256 },
    { key: "eventId", label: "event id", kind: "string", min: 1, max: 256 },
    { key: "action", label: "action", kind: "string" },
    { key: "baseVersion", label: "base version", kind: "string" },
    { key: "title", label: "title", kind: "string", max: 160 },
    { key: "context", label: "context", kind: "string", max: 32768 },
    { key: "solution", label: "solution", kind: "string", min: 1, max: 65536 },
    { key: "confirmed", label: "confirmed", kind: "bool" },
  ], []),
} as const;
