import Lean.Data.Json
import SfCore.Coverage
import SfCore.Access
import SfCore.Faults
import SfCore.ReadWire

/-!
# Independent reader for the TypeScript observation

Read probe.mjs stdout before any Go decoding, projection or sorting. Resolve
names against the certified symbol tables, including services without methods.
Only independent method rows need reordering. Preserve the order of trials for
each method, the stages of each path, repeated grants and all multiplicities.
-/
namespace SfCore.ReadTS

open Lean Translation
variable {α : Type}

private abbrev Result := Except String

-- Json.parse rejects duplicate keys. Reject unknown keys, missing fields
-- and explicit nulls as well. Only the five workflow fields may be omitted.
private def shape (j : Json) (required : List String) (optional : List String := []) :
    Result Unit := do
  let obj ← j.getObj?
  for k in required do
    unless obj.contains k do throw s!"missing field {k}"
  for k in obj.keys do
    unless required.contains k || optional.contains k do throw s!"unexpected field {k}"

private def field [FromJson α] (j : Json) (key : String) : Result α := do
  let v ← j.getObjVal? key
  (fromJson? v).mapError fun _ => s!"invalid field {key}"

private def optional [FromJson α] (j : Json) (key : String) (fallback : α) : Result α := do
  if (← j.getObj?).contains key then field j key else return fallback

private def rows (j : Json) (key : String) (read : Json → Result α) : Result (List α) := do
  let values : List Json ← field j key
  values.mapIdxM fun i v => (read v).mapError fun e => s!"{key}[{i}] {e}"

private def same [DecidableEq α] (label : String) (got want : List α) : Result Unit := do
  unless got.length = want.length do throw s!"{label} count differs from certificate"
  for x in got, y in want, i in [:got.length] do
    unless x = y do throw s!"{label}[{i}] differs from certificate"

private def index (names : List String) (name : String) : Result Nat := do
  let some id := names.idxOf? name | throw s!"unknown symbol {name}"
  return id

private def policy (j : Json) : Result Policy := do
  shape j ["public", "permissions", "roles", "scopeField", "timeoutMs", "idempotent",
    "requestsPerMinute", "rateScope", "auditLog", "cacheTtlSeconds", "cacheKeyFields",
    "invalidatesCache"] ["transaction", "retryMaxAttempts", "retryInitialBackoffMs",
    "retryMaxBackoffMs", "compensationMethod"]
  return {
    publicAccess := ← field j "public"
    permissions := ← field j "permissions"
    roles := ← field j "roles"
    scope := ← field j "scopeField"
    timeoutMs := ← field j "timeoutMs"
    idempotent := ← field j "idempotent"
    perMinute := ← field j "requestsPerMinute"
    rateScope := ← field j "rateScope"
    audit := ← field j "auditLog"
    ttlSeconds := ← field j "cacheTtlSeconds"
    cacheKeys := ← field j "cacheKeyFields"
    invalidatesCache := ← field j "invalidatesCache"
    workflow := ⟨← optional j "transaction" "", ← optional j "retryMaxAttempts" 0,
      ← optional j "retryInitialBackoffMs" 0, ← optional j "retryMaxBackoffMs" 0,
      ← optional j "compensationMethod" ""⟩
  }

private def endpoint (g : Graph) (j : Json) : Result Translation.Endpoint := do
  shape j ["service", "method", "input", "output", "clientStream", "serverStream", "policy"]
  return ⟨← index g.services (← field j "service"), ← field j "method",
    ← field j "input", ← field j "output", ← field j "clientStream", ← field j "serverStream",
    ← policy (← j.getObjVal? "policy")⟩

private def trial (g : Graph) (j : Json) : Result Access.Trial := do
  shape j ["service", "method", "authenticated", "permissions", "roles", "validations", "code", "reason"]
  return ⟨← index g.services (← field j "service"), ← field j "method",
    ⟨← field j "authenticated", ← field j "permissions", ← field j "roles"⟩,
    ⟨← field j "validations", ← field j "code", ← field j "reason"⟩⟩

private def fault (j : Json) : Result Faults.Fault := do
  shape j ["enum", "name", "reason", "number", "status", "grpcCode", "message", "i18nKey",
    "retryable", "faultClass"]
  return ⟨← field j "enum", ← field j "name", ← field j "reason", ← field j "number",
    ← field j "status", ← field j "grpcCode", ← field j "message", ← field j "i18nKey",
    ← field j "retryable", ← field j "faultClass"⟩

private def response (j : Json) : Result Faults.Response := do
  shape j ["enum", "name", "code", "message", "reason", "i18nKey", "retryable", "faultClass"]
  return ⟨← field j "enum", ← field j "name", ← field j "code", ← field j "message",
    ← field j "reason", ← field j "i18nKey", ← field j "retryable", ← field j "faultClass"⟩

private def stage (g : Graph) (j : Json) : Result Binding := do
  shape j ["service", "input", "output", "parallelism", "capacity"]
  return ⟨← index g.services (← field j "service"),
    ⟨← index g.types (← field j "input"), ← index g.types (← field j "output"),
      ← field j "parallelism", ← field j "capacity"⟩⟩

private def route (g : Graph) (j : Json) : Result (List Binding) := do
  shape j ["entry", "stages"]
  let entry ← index g.services (← field j "entry")
  let stages ← rows j "stages" (stage g)
  unless stages.head?.map Binding.node = some entry do throw "wrong pipeline entry"
  return stages

private def mailbox (g : Graph) (j : Json) : Result Mailbox := do
  shape j ["service", "input", "state", "keyField", "capacity", "parallelism", "shards", "block"]
  return ⟨← index g.services (← field j "service"), ← field j "input", ← field j "state",
    ← field j "keyField", ← field j "capacity", ← field j "parallelism", ← field j "shards",
    ← field j "block"⟩

-- The certified graph uses increasing full names. Equal keys retain the
-- original order (in particular, no sorting by outcome or principal).
private def orderedByMethod (xs : List α) (service : α → Nat) (method : α → String) : List α :=
  xs.mergeSort fun a b =>
    if service a == service b then method a ≤ method b else service a < service b

private def checkNode (j : Json) (g : Graph) (sites : List Site) (server : List Translation.Endpoint)
    (grants : List Roles.Grant) (access : List Access.Trial) (paths : List (List Binding)) (mailboxes workers : List Mailbox) :
    Result Unit := do
  same "hosted" (← field j "hosted") ((sites.filter Site.hosted).map Site.name)
  let actual ← rows j "registered" (endpoint g)
  same "registered" (orderedByMethod actual Translation.Endpoint.service Translation.Endpoint.method) server
  let log ← rows j "access" (trial g)
  -- Check the actual registration order first. A stable sort alone could
  -- conceal a trial split out of the block for its method.
  same "access in registration order" log (Access.expected grants actual)
  same "access" (orderedByMethod log Access.Trial.service Access.Trial.method) access
  same "routes" (← rows j "routes" (route g)) paths
  let actualWorkers ← rows j "workers" (mailbox g)
  -- The probe emits both kinds in one service-ordered list. Check that
  -- order before splitting, then independently check both classifications.
  for a in actualWorkers, b in actualWorkers.drop 1 do
    unless a.node < b.node do throw "duplicate or out-of-order worker"
  let (stateful, standalone) := actualWorkers.partition fun w => !w.state.isEmpty
  same "mailboxes" stateful mailboxes
  same "workers" standalone workers

private def strings (j : Json) (key : String) : Result (List (String × String)) := do
  let obj ← (← j.getObjVal? key).getObj?
  obj.toList.mapM fun (name, value) => do
    let payload ← value.getStr?
    if name.isEmpty || payload.isEmpty then throw s!"empty entry in {key}"
    return (name, payload)

/-- Check the raw observation against the certified TS surface. In a
    fullstack project, Node-only records belong to the separate Go reader.
    Return descriptor payloads unmodified for the binary reader. -/
def check (raw : String) (node : Bool) (graph : Translation.Graph) (catalog : Translation.Catalog)
    (server sdk browser : List Translation.Endpoint) (grants : List Roles.Grant) (access : List Access.Trial)
    (faults : List Faults.Fault) (replies : List Faults.Response)
    (paths : List (List Translation.Binding)) (mailboxes workers : List Translation.Mailbox)
    (challenge : String) (schema : Wire.Schema) :
    Except String (List (String × String)) := do
  let j ← Json.parse raw
  shape j (["files", "builtins", "wire", "services", "sdk", "browser", "faults", "responses"] ++
    if node then ["hosted", "registered", "access", "routes", "workers"] else [])
  same "catalog" (catalog.sites.map Site.name) graph.services
  let sites := catalog.sites.filter fun s => s.owned && !s.hidden
  same "services" (← field j "services") (sites.map Site.name)
  let clients ← rows j "sdk" (endpoint graph)
  let web ← rows j "browser" (endpoint graph)
  same "sdk" (orderedByMethod clients Translation.Endpoint.service Translation.Endpoint.method) sdk
  same "browser" (orderedByMethod web Translation.Endpoint.service Translation.Endpoint.method) browser
  same "browser in SDK order" web (clients.filter fun e => !e.clientStream)
  same "faults" (← rows j "faults" fault) faults
  same "responses" (← rows j "responses" response) replies
  if node then checkNode j graph sites server grants access paths mailboxes workers
  let files ← strings j "files"
  let builtins : List String ← field j "builtins"
  unless builtins.Nodup ∧ ∀ f ∈ builtins, f ∈ files.map Prod.fst do throw "invalid builtins"
  ReadWire.check challenge (← strings j "wire") schema
  return files

end SfCore.ReadTS
