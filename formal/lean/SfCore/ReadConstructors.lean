import Lean.Data.Json
import SfCore.Coverage

/-!
# Independent checks on Go constructor evidence

The runtime is the build-selected, gofmt-formatted generated source. The
compiler reports concrete protobuf callback types, not symbolic Go names.
The source text supplies the numeric arguments, link order, and callback
identities at the actual call sites. An unsupported constructor is rejected.
This checks a fixed generated subset, not the semantics of arbitrary Go.
-/
namespace SfCore.ReadConstructors
open Lean Translation

private abbrev Check := Except String

private def expect (p : Bool) (why : String) : Check Unit := do
  unless p do throw s!"Go constructor mismatch: {why}"

private def pick {α : Type} (xs : List α) (n : Nat) : Except String α := do
  let some x := xs[n]? | throw s!"missing Go constructor index {n}"
  return x

private structure Constructor where
  name : String
  lines : List String
  callbacks : List Json

-- Only exported, top-level declarations of the generated forms are valid.
private def extract (j : Json) (src : String) : Check (List Constructor) := do
  let observed := (j.getObjVal? "Constructors").toOption.getD (Json.mkObj [])
  let table ← observed.getObj?
  let mut out := []
  let mut keys := []
  for declText in (("\n" ++ src).splitOn "\nfunc New").drop 1 do
    let name := "New" ++ (declText.takeWhile (fun x => x != '(' && x != '[')).toString
    if !["LocalPipeline", "Mailbox", "CellStage"].any (name.endsWith ·) then continue
    let some data := table.get? name | throw s!"missing Go constructor {name}"
    let callbacks := (← data.getArr?).toList
    let body := (declText.splitOn "\n}\n").headD ""
    let lines := (body.splitOn "\n").map fun l => l.trimAscii.toString
    expect (!keys.contains name && !callbacks.isEmpty && lines.length > 1) name
    keys := name :: keys
    out := (⟨name,lines,callbacks⟩ : Constructor) :: out
  expect (table.size == keys.length) "unmatched compiled signatures"
  return out.reverse

private def service (g : Graph) (index : Nat) : Check String :=
  pick g.services index

private def quoted (s : String) : String := "\"" ++ s ++ "\""

private def pipeline (g : Graph) (ctors : List Constructor) (path : List Binding) : Check String := do
  let first ← pick path 0
  let entry ← service g first.node
  let marker := "checkedPipelineStep(" ++ quoted entry ++ ", step0)"
  let [c] := ctors.filter fun x =>
    x.name.endsWith "LocalPipeline" && x.lines.any (·.contains marker)
    | throw s!"Go constructor mismatch: entry {entry}"
  let n := path.length
  expect (c.callbacks.length == n && c.lines.length == 2*n + 6) s!"pipeline arity {entry}"
  let beginLine ← pick c.lines (n + 2)
  expect (beginLine.startsWith s!"p := newLocalPipeline({first.stage.capacity}, func(link0 pipelineLink[")
    s!"entry capacity {entry}"
  for b in path, i in [:n] do
    let name ← service g b.node
    let input ← pick g.types b.stage.input
    let output ← pick g.types b.stage.output
    let signature ← pick c.callbacks i
    expect (signature == Json.mkObj [("input", input),("output", output)]) s!"signature {name}"
    let param ← pick c.lines (i + 1)
    expect (param.startsWith s!"step{i} func(context.Context, ") s!"parameter {name}"
    let run := "checkedPipelineStep(" ++ quoted name ++ s!", step{i})"
    let goal ← match path[i+1]? with
      | some next => pure (s!"link{i+1} := pipelineNext(link{i}, {b.stage.parallelism}, " ++
          s!"{next.stage.capacity}, {run})")
      | none => pure s!"link{i}.finish({b.stage.parallelism}, {run}, done)"
    expect ((← pick c.lines (i + n + 3)) == goal) s!"callback {name}"
  expect ((← pick c.lines (2*n+3)) == "})" &&
    (← pick c.lines (2*n+4)).startsWith "p.validate = validateWorkerMessage[" &&
    (← pick c.lines (2*n+5)) == "return p") s!"pipeline validation {entry}"
  return c.name

private def worker (g : Graph) (ctors : List Constructor) (w : Mailbox)
    (actor : Bool) : Check String := do
  let name ← service g w.node
  let marker := (if actor then "sup := newArchSupervisor(" else "return newWorkerStage(") ++
    quoted name ++ ", "
  let suffix := if actor then "Mailbox" else "CellStage"
  let [c] := ctors.filter fun x => x.name.endsWith suffix && x.lines.any (·.startsWith marker)
    | throw s!"Go constructor mismatch: worker {name}"
  let [types] := c.callbacks | throw s!"Go constructor mismatch: parameter count {name}"
  let drop := toString (!w.block)
  if actor then
    let getters ← (← types.getObjVal? "getters").getObj?
    expect (types == Json.mkObj [("input",w.command),("state",w.state),("getters",.obj getters)])
      s!"actor types {name}"
    let call ← pick c.lines 2
    let start := s!"return newActorMailbox(sup, {w.shards}, {w.capacity}, {drop}, new("
    expect (c.lines.length == 3 && call.startsWith start && call.endsWith ", handle)") s!"actor {name}"
    if w.key.isEmpty then
      expect (call.endsWith "), nil, handle)") s!"single writer {name}"
    else
      let [_,getter] := call.splitOn ")." | throw s!"missing shard field getter for {name}"
      let field := (getter.dropSuffix ", handle)").toString
      expect (getters.get? field == some (.str w.key)) s!"shard key {name}"
  else
    expect (types == Json.mkObj [("input",w.command)]) s!"worker input {name}"
    let call := marker ++ s!"{w.capacity}, {w.workers}, {drop}, handle)"
    expect (c.lines.length == 2 && (← pick c.lines 1) == call) s!"worker queue {name}"
  return c.name

def check (raw source : String) (g : Graph) (paths : List (List Binding))
    (mailboxes workers : List Mailbox) : Check Unit := do
  let cs ← extract (← Json.parse raw) source
  let chains ← paths.mapM (pipeline g cs)
  let boxes ← mailboxes.mapM fun w => worker g cs w true
  let stages ← workers.mapM fun w => worker g cs w false
  let names := chains ++ boxes ++ stages
  expect (names.length == cs.length && decide names.Nodup) "uncovered or repeated constructor"

end SfCore.ReadConstructors
