import SfCore.Proto
import SfCore.Faults
import SfCore.Coverage

/-!
# Descriptor syntax and error annotations

The field numbers below are the numbers in descriptor.proto, errors.proto,
sf/v1/options.proto and sf/arch/v2/arch.proto. No generated record accessor
is used here. Imported sibling types can be pruned by a compiler. All local
declarations, nested types and enum values are mandatory.
-/
namespace SfCore.Protobuf

def fieldRow (r : Fields) : Option Wire.Field := do
  let options ← r.child 8
  let packed := (← options.scalar? 2).map (· != 0)
  return ⟨← r.num 3, ← r.str 1, ← r.str 10, ← r.num 5 1, ← r.num 4 1,
    ← r.str 6, ← r.scalar? 9, ← r.flag 17, packed, ← r.str? 7⟩

def enumRow (file parent : String) (r : Fields) : Option Wire.Enum := do
  let values ← (← r.children 2).mapM fun v => do
    return (← v.str 1, int32 (← v.num 2))
  return ⟨qualify parent (← r.str 1), file, values⟩

abbrev Types := List Wire.Message × List Wire.Enum

def nested : Nat → String → String → List Fields → List Fields → Option Types
  | 0, _, _, _, _ => none
  | fuel+1, file, parent, messages, enums => do
    let es ← enums.mapM (enumRow file parent)
    let branches ← messages.mapM fun r => do
      let name := qualify parent (← r.str 1)
      let fields ← (← r.children 2).mapM fieldRow
      let groups ← (← r.children 8).mapM (·.str 1)
      let mapEntry ← (← r.child 7).flag 7
      let (ms, children) ← nested fuel file name (← r.children 3) (← r.children 4)
      let row : Wire.Message := ⟨name, file, mapEntry, groups, fields⟩
      return (row :: ms, children)
    return (branches.flatMap Prod.fst, es ++ branches.flatMap Prod.snd)

private def namesFrom (ms : List Wire.Message) : List String :=
  ms.flatMap fun m => m.fields.filterMap fun f =>
    if f.typeName.isEmpty then none else some (f.typeName.dropPrefix ".").toString

/-- Keep following imported field references until no new message can
    be selected. Cycles are finite because each step removes the newly
    selected declarations from the search space. -/
def closure : Nat → List Wire.Message → List String → Option (List String)
  | 0, _, _ => none
  | n+1, candidates, roots => do
    let (seen,rest) := candidates.partition fun m => roots.contains m.name
    if seen.isEmpty then return roots
    closure n rest (namesFrom seen ++ roots)

def typedRoots (catalog : Translation.Catalog) (g : Translation.Graph)
    (methods : List Translation.Method) (available : Wire.Schema) : List String :=
  let publicRPCs := (Translation.expose .sdk methods).flatMap fun e => [e.input, e.output]
  let boxes := (catalog.actors g available).flatMap fun a => [a.command,a.state]
  let stages := (catalog.operators g).map fun a => a.ingress.payload
  publicRPCs ++ boxes ++ stages ++ g.types

/-- Start with every owned declaration and the types required by the
    executable surfaces. No proposed schema, probe rows or Go type
    selection is consulted to decide which symbols to keep. -/
def schemaOf (fs : List File) (g : Translation.Graph) (catalog : Translation.Catalog)
    (methods : List Translation.Method) : Option Wire.Schema := do
  let parts ← fs.mapM fun f => do
    let (ms, es) ← nested 128 f.name f.packageName (← f.fields.children 4) (← f.fields.children 5)
    return (f,ms,es)
  let available : Wire.Schema := ⟨[],parts.flatMap (·.2.1),parts.flatMap (·.2.2)⟩
  let locals := (parts.filter (·.1.input)).flatMap (·.2.1)
  let imported := (parts.filter (!·.1.input)).flatMap (·.2.1)
  let roots := namesFrom locals ++ typedRoots catalog g methods available
  let keep ← closure (imported.length + 1) imported roots
  let selected := parts.map fun (f,ms,es) =>
    let messages := if f.input then ms else ms.filter fun m => keep.contains m.name
    let enums := if f.input then es else es.filter fun e => keep.contains e.name
    let includeFile := f.input || !messages.isEmpty || !enums.isEmpty
    let headers := if includeFile then [(f.name, f.syntaxName, f.edition)] else []
    (headers, messages, enums)
  return ⟨orderBy (selected.flatMap Prod.fst) (fun a b => decide (a.1 ≤ b.1)),
    orderBy (selected.flatMap (·.2.1)) (fun a b => decide (a.name ≤ b.name)),
    orderBy (selected.flatMap (·.2.2)) (fun a b => decide (a.name ≤ b.name))⟩

def errorMeta (current : Bool) (fields : Option Fields) : Option (Option Faults.Metadata) := do
  let some r := fields | return none
  let category ← if current then r.num 5 else some 0
  return some ⟨← r.num 1, ← r.str 2, ← r.str 4, ← r.flag 3, category⟩

def unpackPath : Nat → Bytes → Option (List Nat)
  | 0, b => if b.done then some [] else none
  | n+1, b => do
    if b.done then return []
    let (i, rest) ← b.number
    return i :: (← unpackPath n rest)

def location (r : Fields) : Option (List Nat × String) := do
  let parts ← (r.many 1).mapM fun
    | .int _ i => some [i]
    | .block _ b => unpackPath b.size b
    | _ => none
  return (parts.flatten, ← r.str 3)

private def statusMarker : List Char → Option Nat
  | [] => none
  | '@' :: 'c' :: 'o' :: 'd' :: 'e' :: '=' :: a :: b :: c :: more =>
    if a.isDigit && b.isDigit && c.isDigit then
      some ((a.toNat - 48) * 100 + (b.toNat - 48) * 10 + c.toNat - 48)
    else statusMarker (a :: b :: c :: more)
  | _ :: xs => statusMarker xs

def inferred (name comment : String) : Nat :=
  let n := (statusMarker comment.toList).getD 0
  if 400 ≤ n && n < 600 then n
  else if name.endsWith "NOT_FOUND" then 404
  else if name.endsWith "INVALID_ARGUMENT" || name.endsWith "BAD_REQUEST" then 400
  else if name.endsWith "UNAUTHENTICATED" || name.endsWith "UNAUTHORIZED" then 401
  else if name.endsWith "PERMISSION_DENIED" || name.endsWith "FORBIDDEN" then 403
  else if name.endsWith "ALREADY_EXISTS" || name.endsWith "CONFLICT" then 409
  else if name.endsWith "TOO_MANY_REQUESTS" || name.endsWith "RATE_LIMITED" then 429
  else if name.endsWith "UNAVAILABLE" then 503
  else 500

def errorsIn (f : File) : Option (List Faults.Decl) := do
  if !f.input then return []
  let comments ← f.comments.mapM location
  let enums ← (← f.fields.children 5).zipIdx.mapM fun (e,i) => do
    let name := qualify f.packageName (← e.str 1)
    let base ← (← e.child 3).num 1108
    let values ← (← e.children 2).zipIdx.mapM fun (v,j) => do
      let value ← v.str 1
      let number := int32 (← v.num 2)
      let opts ← v.child 3
      let code ← opts.num 1109
      let old ← errorMeta false (← opts.child? 50004)
      let current ← errorMeta true (← opts.child? 51006)
      if number == 0 || value.endsWith "_UNSPECIFIED" ||
          (code == 0 && base == 0 && old.isNone && current.isNone) then return []
      let comment := (comments.lookup [5,i,2,j]).getD ""
      let row : Faults.Decl := ⟨name,value,number,code,base,inferred value comment,old,current⟩
      return [row]
    return values.flatten
  return enums.flatten

def errorsOf (fs : List File) : Option (List Faults.Decl) := do
  let rows := (← fs.mapM errorsIn).flatten
  return orderBy rows fun a b => if a.enumeration == b.enumeration then decide (a.name ≤ b.name)
    else decide (a.enumeration < b.enumeration)

end SfCore.Protobuf
