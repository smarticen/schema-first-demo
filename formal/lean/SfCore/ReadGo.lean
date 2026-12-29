import Lean.Data.Json
import SfCore.ReadHTTP
import SfCore.Coverage
import SfCore.Access
import SfCore.Faults

/-!
Read the observer's original JSON in Lean. Registration and policy maps are
unordered. Credential trials for an operation retain order and multiplicity.
The observer links a trusted Go application without invoking its business RPCs.
-/
namespace SfCore.ReadGo

open Lean Translation

private abbrev Check := Except String

private def expect (ok : Bool) (what : String) : Check Unit := do
  unless ok do throw s!"Go observation mismatch: {what}"

private def text (j : Json) (k : String) : Check String := do
  (← j.getObjVal? k).getStr?

-- encoding/json writes nil slices as null. A missing key is still an error.
private def items (j : Json) (k : String) : Check (List Json) := do
  let x ← j.getObjVal? k
  if x.isNull then return []
  return (← x.getArr?).toList

private def slices (j : Json) (keys : List String) : Check Json := do
  let mut result := j
  for k in keys do
    let xs ← items j k
    result := result.setObjVal! k (.arr xs.toArray)
  return result

private def descriptors (j : Json) (k : String) : Check (List (String × String)) := do
  let files ← (← j.getObjVal? k).getObj?
  files.toList.mapM fun (name, data) => do
    let bytes ← data.getStr?
    expect (!name.isEmpty && !bytes.isEmpty) k
    return (name, bytes)

private def noPolicy : Policy := ⟨true, [], [], "", 0, false, 0, "", false, 0, [], false,
  ⟨"", 0, 0, 0, ""⟩⟩

-- Compare at the observed nanosecond precision. Division would allow a
-- non-integral millisecond to disappear during the certificate projection.
private def policy (op : String) (e : Translation.Endpoint) (cached : Bool) (row : Option Json) :
    Check Unit := do
  let p := e.policy
  let some j := row | return ← expect (!cached && decide (p = noPolicy)) s!"missing policy {op}"
  let got ← slices j ["Permissions", "Roles", "CacheKeyFields"]
  let flow := p.workflow
  let base := Json.mkObj [
    ("Public", p.publicAccess), ("Permissions", toJson p.permissions), ("Roles", toJson p.roles),
    ("ScopeField", p.scope), ("Timeout", toJson (p.timeoutMs * 1000000)),
    ("Idempotent", p.idempotent), ("RateLimitPerMinute", p.perMinute), ("RateLimitScope", p.rateScope),
    ("AuditLog", p.audit), ("CacheTTL", toJson (p.ttlSeconds * 1000000000)),
    ("CacheKeyFields", toJson p.cacheKeys), ("Transaction", flow.transaction),
    ("RetryMaxAttempts", flow.attempts), ("RetryInitialBackoffMS", flow.initialMs),
    ("RetryMaxBackoffMS", flow.maxMs), ("CompensationMethod", flow.compensation)]
  -- The plugin emits the two invalidation flags for every service sharing
  -- a file with a cached method.
  let flags := Json.mkObj [("InvalidatesCache", p.invalidatesCache),
    ("ClientStream", p.invalidatesCache && e.clientStream)]
  expect (got == base.mergeObj flags || (!cached && !p.invalidatesCache && got == base)) s!"policy {op}"

private def shortName (s : Site) : String := ((s.name.splitOn ".").getLast?).getD ""

-- protogen prefixes File_ to the sanitized source path and inserts an
-- additional underscore before non-letter initials. For non-ASCII paths
-- the exact Unicode identifier mapping belongs to the official plugin.
private def declaresFile (files : List (String × String)) (pkg metadata : String) : Bool :=
  let stem := pkg ++ ".File_"
  if metadata.toList.any (·.toNat > 127) then files.any (·.1.startsWith stem)
  else
    let extra := if metadata.toList.head?.any Char.isAlpha then "" else "_"
    let symbol := stem ++ extra ++ metadata.map (fun c => if c.isAlphanum then c else '_')
    files.any (·.1 == symbol)

private def registrations (j : Json) (graph : Graph) (catalog : Catalog)
    (server : List Translation.Endpoint) (files : List (String × String)) : Check Unit := do
  expect (catalog.sites.map Site.name == graph.services) "service indices"
  let hosts := catalog.sites.zipIdx.filter fun (s, _) => s.owned && s.hosted && !s.hidden
  let grpc ← (← j.getObjVal? "GRPC").getObj?
  let dispatch ← if server.isEmpty then pure (Json.mkObj []) else j.getObjVal? "Dispatch"
  let mut policies ← (← j.getObjVal? "Policies").getObj?
  let mut middleware ← (← items j "Middleware").mapM Json.getStr?
  expect (grpc.size == hosts.length && (← dispatch.getObj?).size == server.length) "gRPC cardinality"
  let mut checked := 0
  for (s, i) in hosts do
    let some service := grpc.get? s.name | throw s!"missing registered Go service {s.name}"
    let metadata ← text service "Metadata"
    let methods ← items service "Methods"
    let expected := server.filter (·.service == i)
    let cached := expected.any (·.policy.ttlSeconds > 0)
    expect (metadata.endsWith ".proto" && methods.length == expected.length &&
      s.methods == expected.map Translation.Endpoint.method && decide s.methods.Nodup) s!"service {s.name}"
    let short := shortName s
    let mut pkg := ""
    for e in expected do
      let op := "/" ++ s.name ++ "/" ++ e.method
      expect (methods.contains (Json.mkObj [("Name", e.method), ("IsClientStream", e.clientStream),
        ("IsServerStream", e.serverStream)])) s!"gRPC method {op}"
      let bound ← dispatch.getObjVal? op
      let handler ← text bound "Handler"
      let suffix := "._" ++ short ++ "_" ++ e.method ++ "_Handler"
      let path := (handler.dropSuffix suffix).toString
      expect (!path.isEmpty && handler.endsWith suffix && (pkg.isEmpty || pkg == path) &&
        declaresFile files path metadata && bound == Json.mkObj [
          ("Handler", handler), ("Input", e.input), ("Output", e.output)]) s!"dispatch {op}"
      pkg := path
      let table := policies.get? (pkg ++ "." ++ short ++ "Policies")
      let entries ← (table.getD (Json.mkObj [])).getObj?
      policy op e cached (entries.get? op)
      checked := checked + 1
    let symbol := pkg ++ "." ++ short ++ "Policies"
    if let some table := policies.get? symbol then
      policies := policies.erase symbol
      let m := pkg ++ ".New" ++ short ++ "Middleware."
      let some fn := middleware.find? (·.startsWith m) | throw s!"missing middleware for {s.name}"
      middleware := middleware.erase fn
      let entries ← table.getObj?
      expect (!entries.isEmpty && entries.all fun op _ =>
        expected.any fun e => op == "/" ++ s.name ++ "/" ++ e.method) s!"extra policy for {s.name}"
  expect (checked == server.length && middleware.isEmpty) "unmatched Go methods or middleware"
  -- A shared API file may also contain internal or remote declarations.
  -- Such a table has no local middleware and cannot claim a hosted RPC.
  let mut seen := []
  for (symbol, table) in policies.toList do
    let entries ← table.getObj?
    let some site := catalog.sites.find? (fun s =>
      (!s.owned || !s.hosted || s.hidden) && symbol.endsWith ("." ++ shortName s ++ "Policies") &&
      entries.all (fun op row => row.getObj?.isOk &&
        s.methods.any (fun m => op == "/" ++ s.name ++ "/" ++ m)))
      | throw s!"unexpected Go policy table {symbol}"
    expect (!entries.isEmpty && !seen.contains site.name) s!"extra policy table {symbol}"
    seen := site.name :: seen

private def trialRow (service : String) (t : Access.Trial) (connect invalid requiresScope : Bool) : Json :=
  let base := Json.mkObj [
    ("Service", service), ("Method", t.method), ("Invalid", invalid),
    ("Authenticated", t.principal.authenticated), ("Permissions", toJson t.principal.permissions),
    ("Roles", toJson t.principal.roles), ("Validations", t.outcome.validations)]
  if !invalid && !requiresScope then base.mergeObj (Json.mkObj [("Calls", 1)])
  else
    let code := if invalid then t.outcome.code else 7
    let reason := if invalid then t.outcome.reason else "SCOPE_DENIED"
    let http := if code == 3 then 400 else if code == 16 then 401 else 403
    let failed := base.mergeObj (Json.mkObj [
      ("Calls", 0), ("HTTP", http), ("Code", code), ("Reason", reason)])
    if !connect then failed
    else failed.setObjVal! "Connect" (Json.mkObj [
      ("Code", code), ("Reason", reason), ("Headers", 1), ("Details", 0)])

/-- Each principal reaching validation has a second, successful-input trial.
    An unresolved scope must still prevent the terminal callback. -/
private def admission (j : Json) (connect : Bool) (g : Graph) (server : List Translation.Endpoint)
    (grants : List Roles.Grant) (trials : List Access.Trial) : Check Unit := do
  expect (decide (trials = Access.expected grants server)) "challenge coverage"
  let rows ← (← (← j.getObjVal? "Access").getArr?).toList.mapM
    (slices · ["Permissions", "Roles"])
  let mut checked := 0
  for e in server do
    let some name := g.services[e.service]? | throw "invalid service index"
    let observed := rows.filter fun r =>
      r.getObjValD "Service" == Json.str name && r.getObjValD "Method" == Json.str e.method
    let expected := (trials.filter fun t => t.service == e.service && t.method == e.method).flatMap fun t =>
      let row := trialRow name t connect
      if t.outcome.validations == 1 then [row true false, row false (!e.policy.scope.isEmpty)]
      else [row true false]
    expect (observed == expected) s!"request admission {name}/{e.method}"
    checked := checked + observed.length
  expect (rows.length == checked) "unmatched credential trials"

private def errorStatus (f : Faults.Fault) (message : String) (metadata : Bool) : Json := Id.run do
  let mut fields : List (String × Json) := []
  if !f.key.isEmpty then fields := ("i18n_key", f.key) :: fields
  if f.retryable then fields := ("retryable", "true") :: fields
  if f.faultClass != 0 then fields := ("fault_class", toString f.faultClass) :: fields
  let mut status := Json.mkObj [("code", f.status), ("reason", f.reason)]
  if !message.isEmpty then status := status.setObjVal! "message" message
  if metadata && !fields.isEmpty then status := status.setObjVal! "metadata" (Json.mkObj fields)
  return status

private def response (r : Faults.Response) : Json :=
  Json.mkObj [("Enum", r.enumeration), ("Name", r.name), ("Code", r.code), ("Message", r.message),
    ("Reason", r.reason), ("I18nKey", r.key), ("Retryable", r.retryable), ("FaultClass", r.faultClass)]

private def errors (j : Json) (connect : Bool) (faults : List Faults.Fault)
    (replies : List Faults.Response) : Check Unit := do
  expect (decide (replies = if connect then faults.map Faults.Fault.response else [])) "Connect replies"
  let mut seen := []
  let mut count := 0
  for row in ← (← j.getObjVal? "Errors").getArr? do
    let en ← text row "Enum"
    let name ← text row "Name"
    let num ← (← row.getObjVal? "Number").getInt?
    let reason ← text row "Reason"
    let custom ← row.getObjVal? "Custom"
    let code ← (← custom.getObjVal? "code").getNat?
    let id := en ++ "." ++ name
    expect (!en.isEmpty && !name.isEmpty && !reason.isEmpty && !seen.contains id) s!"duplicate error {id}"
    seen := id :: seen
    -- Kratos also emits helpers for officially annotated sentinel values.
    -- They have no DefaultError constructor and are absent from Faults.Decl.
    let sentinel := num == 0 || name.endsWith "_UNSPECIFIED"
    let f : Faults.Fault ← if sentinel then
        pure ⟨en, name, reason, num, code, Faults.rpcCode code, "", "", false, 0⟩
      else do
        let some f := faults.find? (fun f => f.enumeration == en && f.name == name)
          | throw s!"unknown Go error {id}"
        pure f
    if !sentinel then count := count + 1
    -- The official custom formatter carries only the status and reason.
    -- SF-only formatters additionally return the declared metadata.
    let msg := "quota 95% % 7"
    expect (custom == errorStatus f msg false || custom == errorStatus f msg true) s!"formatter {id}"
    let expected := Json.mkObj [
      ("Enum", f.enumeration), ("Name", f.name), ("Reason", f.reason), ("Number", f.number),
      ("GRPCCode", f.rpc), ("Custom", custom), ("Matches", true),
      ("Default", if sentinel then Json.null else errorStatus f f.message true)]
    let extra := if connect then Json.mkObj [("ConnectDetails", 0), ("Response", response f.response)]
                 else Json.mkObj []
    expect (row == expected.mergeObj extra) s!"error helper or response {id}"
  expect (count == faults.length) "missing error helpers"

/-- Validate raw Go observations against the certificate rows, returning
    each original descriptor value with its Go symbol or import path. -/
def check (raw : String) (connect : Bool) (graph : Translation.Graph)
    (catalog : Translation.Catalog) (server : List Translation.Endpoint)
    (grants : List Roles.Grant) (access : List Access.Trial) (faults : List Faults.Fault) (replies : List Faults.Response)
    (input : Protobuf.Image) (roots : List String) :
    Except String (List (String × String)) := do
  -- The Lean JSON parser rejects duplicate object keys, including map keys.
  let j ← Json.parse raw
  let fields ← j.getObj?
  let count := if server.isEmpty then 8 else 9
  expect (fields.size == count + (if fields.contains "Constructors" then 1 else 0)) "observation fields"
  let files ← descriptors j "Files"
  let imports ← descriptors j "Imports"
  registrations j graph catalog server files
  ReadHTTP.check j connect input roots catalog
  admission j connect graph server grants access
  errors j connect faults replies
  return files ++ imports

end SfCore.ReadGo
