import SfCore.Proto
import SfCore.Coverage

/-!
# Reconstructing API operations directly from method options

V2 overrides an entire auth/rate/cache message when present. In particular
an explicitly empty auth message requires identity. A missing one on both
layers is public. The effective write flag is derived across the service.
-/
namespace SfCore.Protobuf
open Translation

def prefer (first fallback : String) : String := if first.isEmpty then fallback else first
def nonzero (n fallback : Nat) : Nat := if n == 0 then fallback else n

def primaryVerb (opt : Fields) : Option String := do
  let rule ← opt.child 72295728
  let verbs ← [(2,"GET"),(3,"PUT"),(4,"POST"),(5,"DELETE"),(6,"PATCH")].mapM fun (i,name) => do
    return if (← rule.str i).isEmpty then [] else [name]
  let custom ← rule.child 8
  let extra ← if (← custom.str 2).isEmpty then some [] else do pure [← custom.str 1]
  match verbs.flatten ++ extra with
  | [] => return ""
  | [v] => return v
  | _ => none

def fromPolicy (old port : Fields) : Option Policy := do
  let p ← port.child 6
  let legacy ← old.child? 1
  let auth := (← p.child? 1).or legacy
  let a := auth.getD []
  let rate := (← p.child? 2).getD (← old.child 2)
  let cache := (← p.child? 3).getD (← old.child 3)
  let retry ← p.child 7
  let workflow : Workflow := ⟨prefer (← p.str 8) (← old.str 7), ← retry.num 1,
    ← retry.num 2, ← retry.num 3, ← p.str 9⟩
  return ⟨auth.isNone || (← a.flag 1), ← a.strings 2, ← a.strings 3, ← a.str 4,
    nonzero (← p.num 6) (← old.num 6), (← p.flag 4) || (← old.flag 4),
    ← rate.num 1, ← rate.str 2, (← p.flag 5) || (← old.flag 5), ← cache.num 1,
    ← cache.strings 2, false, workflow⟩

structure Operation where
  name : String
  input : String
  output : String
  clientStream : Bool
  serverStream : Bool
  policy : Policy
  verb : String
  emits : List String
  deriving DecidableEq

def operation (r : Fields) : Option Operation := do
  let opt ← r.child 4
  let old ← opt.child 50002
  let port ← opt.child 51002
  return ⟨← r.str 1, ((← r.str 2).dropPrefix ".").toString,
    ((← r.str 3).dropPrefix ".").toString, ← r.flag 5, ← r.flag 6,
    ← fromPolicy old port, ← primaryVerb opt, (← old.strings 8) ++ (← port.strings 7)⟩

def Operation.expose (i : Nat) (s : Site) (hasCache : Bool) (op : Operation) : Method :=
  let write := hasCache && op.policy.ttlSeconds == 0 && op.verb != "GET" && op.verb != "HEAD"
  ⟨s.owned, s.hidden, s.hosted, op.verb, ⟨i,op.name,op.input,op.output,op.clientStream,op.serverStream,
    { op.policy with invalidatesCache := write }⟩⟩

def portDecl (r : Fields) : Option Port := do
  let bp ← r.child 6
  return ⟨← r.str 1, ← r.str 3, ← r.num 2, ← r.num 4, ← r.num 5, ← r.num 7,
    ← r.num 8, ← bp.num 1, ← bp.num 2⟩

structure UnitDecl where
  name : String
  language : Nat
  members : List String
  deriving DecidableEq

structure Service where
  site : Site
  ops : List Operation
  parent : String
  depends : List String
  consumes : List String
  deriving DecidableEq

def sortedStrings (values : List String) : List String :=
  (orderBy values fun a b => decide (a ≤ b)).eraseDups

def store (s : String) : Bool :=
  ["db:", "cache:", "mq:", "ext:", "log:", "kv:"].any (s.startsWith ·)

structure Packet where
  packageName : String
  owned : Bool
  payload : Bytes
  deriving DecidableEq

def service (units : List UnitDecl) (target : Nat) (packet : Packet) : Option Service := do
  let r ← packet.payload.fields
  let name := qualify packet.packageName (← r.str 1)
  let options ← r.child 3
  let old ← options.child 50001
  let cell ← options.child 51001
  let placement ← cell.child 10
  let member := (units.find? fun u => u.members.contains name).map UnitDecl.name
  let unitName := prefer (← placement.str 1) (prefer (← old.str 6) (member.getD "monolith"))
  let unitLang := ((units.find? (·.name == unitName)).map UnitDecl.language).getD 0
  let language := nonzero (← placement.num 2) (nonzero unitLang target)
  let co ← cell.child 7
  let state ← cell.child 6
  let durable ← state.child 3
  let parent ← cell.child 8
  let supervisor ← parent.str 4
  let breaker ← parent.child 5
  let watched := !supervisor.isEmpty || (← parent.num 1) != 0 || (← parent.num 2) != 0 ||
    (← parent.num 3) != 0 || (← breaker.num 1) != 0 || (← breaker.num 2) != 0
  let table ← (← old.child 4).str 2
  let deps ← old.strings 5
  let db := if table.isEmpty then (deps.find? (·.startsWith "db:")).getD "" else "db:" ++ table
  let mode := nonzero (← state.num 2) (if db.isEmpty then 1 else 5)
  let ops := orderBy (← (← r.children 2).mapM operation) fun a b => decide (a.name ≤ b.name)
  let site : Site := ⟨name, packet.owned, language == target, (← cell.flag 5) || (← old.flag 7),
    unitName, ops.map Operation.name, ← (← cell.children 11).mapM portDecl,
    nonzero (← co.num 1) 1, mode, ← state.str 1, ← co.str 2, ← co.num 3, ← co.num 7,
    ← co.num 4, ← co.num 5, ← co.flag 6, (← (← cell.child 9).num 1) == 3,
    prefer (← durable.str 3) db, ← durable.flag 1, ← durable.num 2, watched,
    if language == target then 0 else language⟩
  return ⟨site, ops, supervisor, sortedStrings ((deps ++ (← cell.strings 12)).filter (!store ·)),
    sortedStrings ((← old.strings 8) ++ (← cell.strings 13))⟩

end SfCore.Protobuf
