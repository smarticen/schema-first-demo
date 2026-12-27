import Lean.Data.Json
import SfCore.Proto
import SfCore.Coverage

/-!
Reconstruct the Kratos REST and Connect route set from original method
options. The reported mux regexp and winning static path are observations
to check. Neither supplies the expected template.
-/
namespace SfCore.ReadHTTP

open Lean Protobuf

private abbrev Check := Except String
private abbrev Route := String × String

private def need {α : Type} (value : Option α) (atName : String) : Check α :=
  match value with
  | some v => .ok v
  | none => .error s!"malformed Protobuf HTTP binding at {atName}"

-- regexp.QuoteMeta escapes these ASCII characters only.
private def quoteMeta (s : String) : String :=
  s.foldl (fun acc c => (if "\\.+*?()|[]{}^$".contains c then acc.push '\\' else acc).push c) ""

-- Preserve nested braces in a custom mux constraint, e.g. a repeat count.
private def transform (path : String) (literal : String → String)
    (variablePart : String → Nat → Check String) : Check String := do
  let mut result := ""
  let mut token := ""
  let mut index := 0
  let mut depth := 0
  for c in path.toList do
    if c == '{' then
      if depth == 0 then
        result := result ++ literal token
        token := ""
      else token := token.push c
      depth := depth + 1
    else if c == '}' then
      if depth == 0 then throw s!"unmatched brace in HTTP path {path}"
      depth := depth - 1
      if depth == 0 then
        result := result ++ (← variablePart token index)
        token := ""
        index := index + 1
      else token := token.push c
    else token := token.push c
  if depth != 0 then throw s!"unmatched brace in HTTP path {path}"
  return result ++ literal token

private def segment : String → String
  | "*" => "[^/]+"
  | "**" => ".*"
  | s => quoteMeta s

-- Kratos first expands google.api.HttpRule path variables, then registers
-- the result using path.Join("/", template), including trailing slash cleanup.
private def routePath (path : String) : Check String := do
  let expanded ← transform path id fun token _ => do
    let name :: rhs := token.splitOn "=" | throw "empty HTTP path variable"
    let name := name.trimAscii.toString
    if rhs.isEmpty || name.length ≤ 1 || rhs == [""] then return "{" ++ token ++ "}"
    let terms := ((String.intercalate "=" rhs).splitOn "/").map segment
    return "{" ++ name ++ ":" ++ String.intercalate "/" terms ++ "}"
  let mut parts := []
  for part in expanded.splitOn "/" do
    if part.isEmpty || part == "." then continue
    if part == ".." then parts := parts.tail
    else parts := part :: parts
  return "/" ++ String.intercalate "/" parts.reverse

private def muxPattern (path : String) : Check String := do
  let inner ← transform (path.dropSuffix "/").toString quoteMeta fun token i => do
    let name :: terms := token.splitOn ":" | throw "empty HTTP capture"
    let pattern := if terms.isEmpty then "[^/]+" else String.intercalate ":" terms
    if name.isEmpty || pattern.isEmpty then throw s!"invalid HTTP capture in {path}"
    return "(?P<v" ++ toString i ++ ">" ++ pattern ++ ")"
  return "^" ++ inner ++ "[/]?$"

-- HttpRule.pattern is a oneof. Reject ambiguous encodings instead of
-- choosing a verb by trial order. WebSocket uploads use a GET handshake.
private def binding (op : String) (clientStream : Bool) (rule : Fields) : Check Route := do
  let verbs := [(2,"GET"), (3,"PUT"), (4,"POST"), (5,"DELETE"), (6,"PATCH")]
  let choices := rule.filter fun f => f.tag == 8 || (verbs.lookup f.tag).isSome
  let (verb, path) ← match choices with
    | [] => pure ("", "")
    | [.block 8 b] => do
      let custom ← need b.fields op
      pure (← need (custom.str 1) op, ← need (custom.str 2) op)
    | [.block n b] => do pure (← need (verbs.lookup n) op, ← need b.text op)
    | _ => throw s!"ambiguous HTTP pattern for {op}"
  let method := if clientStream then "GET" else if verb.isEmpty then "POST" else verb.toUpper
  return (method, ← routePath (if path.isEmpty then op else path))

private def methodRoutes (name : String) (connect : Bool) (m : Fields) : Check (List Route) := do
  let op := "/" ++ name ++ "/" ++ (← need (m.str 1) name)
  let upload ← need (m.flag 5) op
  let rpc := if connect && !upload then [("POST", "/rpc" ++ op)] else []
  let options ← need (m.child 4) op
  let some rule ← need (options.child? 72295728) op | return rpc
  let extra ← need (rule.children 11) op
  if extra.any (fun r => !(r.many 11).isEmpty) then
    throw s!"nested additional HTTP binding for {op}"
  return rpc ++ (← (extra ++ [rule]).mapM (binding op upload))

private def declarations (j : Json) (connect : Bool) (input : Image) (roots : List String)
    (catalog : Translation.Catalog) : Check (List Route) := do
  let mut hosts := (catalog.sites.filter fun s => s.owned && s.hosted && !s.hidden).map (·.name)
  let grpc ← j.getObjVal? "GRPC"
  let mut rows := []
  for file in ← need (files input roots) "API root files" do
    if !file.input then continue
    for svc in ← need (file.fields.children 6) file.name do
      let name := qualify file.packageName (← need (svc.str 1) file.name)
      if !hosts.contains name then continue
      hosts := hosts.erase name
      let registered ← grpc.getObjVal? name
      unless (← registered.getObjVal? "Metadata") == Json.str file.name do
        throw s!"Go service {name} was not registered from {file.name}"
      for method in ← need (svc.children 2) name do
        rows := (← methodRoutes name connect method) ++ rows
  if !hosts.isEmpty then throw s!"missing Go API declarations {hosts}"
  return rows

-- For ordinary whole-segment captures, independently detect an earlier
-- template hiding a concrete route, even if Matched claims otherwise.
-- Constrained expressions retain the actual mux match as their witness.
private def captures (template path : String) : Bool :=
  let expected := template.splitOn "/"
  let actual := path.splitOn "/"
  expected.length == actual.length && (expected.zip actual).all fun (a, b) =>
    a == b || (!b.isEmpty && a.startsWith "{" && a.endsWith "}" && !a.contains ':' &&
      !(a.drop 1).toString.contains '{' && !(a.dropEnd 1).toString.contains '}')

/-- Every declared REST binding and browser-callable Connect method has a
    single registered route. Health handlers without an HTTP method are
    outside Kratos WalkRoute and are absent from both lists. -/
def check (j : Json) (connect : Bool) (input : Image) (roots : List String)
    (catalog : Translation.Catalog) : Check Unit := do
  let http ← j.getObjVal? "HTTP"
  let actual ← if http.isNull then pure #[] else http.getArr?
  let mut required : Std.HashMap Route Json := {}
  let mut seen : Std.HashSet Route := {}
  for (verb, path) in ← declarations j connect input roots catalog do
    let pattern ← muxPattern path
    if seen.contains (verb, pattern) then throw s!"shadowed HTTP route {verb} {path}"
    seen := seen.insert (verb, pattern)
    let matched := if path.contains '{' then "" else path
    required := required.insert (verb, path) (Json.mkObj [("Method", verb), ("Path", path),
      ("Pattern", pattern), ("Matched", matched)])
  let mut previous : List Route := []
  for row in actual do
    let verb ← (← row.getObjVal? "Method").getStr?
    let path ← (← row.getObjVal? "Path").getStr?
    let some expected := required.get? (verb, path) | throw s!"unexpected Go HTTP route {verb} {path}"
    unless row == expected do throw s!"changed Go HTTP route {verb} {path}"
    required := required.erase (verb, path)
    if path.contains '{' then previous := (verb, path) :: previous
    else if previous.any (fun (v, p) => v == verb && captures p path) then
      throw s!"unreachable Go HTTP route {verb} {path}"
  if let (verb, path) :: _ := required.keys then throw s!"missing Go HTTP route {verb} {path}"

end SfCore.ReadHTTP
