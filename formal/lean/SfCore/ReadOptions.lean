import SfCore.ProtoExtensions
import SfCore.ProtoSchema

/-!
# Extension resolution over the complete descriptor set

The kernel checks reserved top-level slot identities in the proof image.
Here an independent pass also checks imports, nested declarations and the
payloads actually interpreted. The reference is the pinned compiler ABI;
it is never obtained from the application being checked.
-/
namespace SfCore.ReadOptions
open Protobuf

private abbrev Check := Except String
private def need {α : Type} (x : Option α) (atName : String) : Except String α :=
  match x with
  | some v => pure v
  | none => throw s!"malformed option declaration in {atName}"

private def expect (p : Bool) (why : String) : Check Unit := do
  unless p do throw s!"Protobuf option mismatch: {why}"

private def children (r : Fields) (tag : Nat) := need (r.children tag) s!"field {tag}"
private def nameOf (r : Fields) := need (r.str 1) "name"

private def declarations (parent : String) (fields : List Fields) : Check (List Slot) := do
  let mut result := []
  for r in fields do
    let d ← need (Slot.ofField parent r) parent
    expect d.compatible s!"extension {d.name} on {d.owner} at tag {d.tag}"
    if slots.any (·.name == d.name) then
      let opt ← need (r.child 8) d.name
      expect ((← need (opt.num 17) d.name) ≤ 1) s!"extension retention {d.name}"
      result := d :: result
  return result

private def nestedSlots : Nat → String → List Fields → Check (List Slot)
  | 0, _, _ => throw "excessive option type nesting"
  | fuel+1, parent, rs => do
    let mut found := []
    for r in rs do
      let name := qualify parent (← nameOf r)
      found := found ++ (← declarations name (← children r 6)) ++
        (← nestedSlots fuel name (← children r 3))
    return found

private def inFile (f : File) : Check (List Slot) := do
  return (← declarations f.packageName (← children f.fields 7)) ++
    (← nestedSlots 128 f.packageName (← children f.fields 4))

private def imports (f : File) : Check (List String) := need (f.fields.strings 3) f.name

-- Imported definitions are visible directly and through public reexports.
private def visible (fs : List File) (f : File) : Check (List String) := do
  let mut names := f.name :: (← imports f) ++ (← need (f.fields.strings 15) f.name)
  let mut todo := names
  let mut visited := []
  for _ in [:fs.length + 1] do
    if todo.isEmpty then break
    let mut next := []
    for n in todo do
      if visited.contains n then continue
      visited := n :: visited
      let some dep := fs.find? (·.name == n) | throw s!"missing imported file {n}"
      let direct ← imports dep
      for field in dep.fields.many 10 do
        let indices ← match field with
          | .int _ i => pure [i]
          | .block _ b => need (unpackPath b.size b) "public import index"
          | _ => throw "invalid public import index"
        for i in indices do
          let name ← need direct[i]? n
          if !names.contains name then
            names := name :: names
            next := name :: next
    todo := next
  return names

private def types (fs : List File) : Check Wire.Schema := do
  let parts ← fs.mapM fun f => do
    need (nested 128 f.name f.packageName (← children f.fields 4) (← children f.fields 5)) f.name
  return ⟨[],parts.flatMap Prod.fst,parts.flatMap Prod.snd⟩

private def groupOf (f : Wire.Field) (m : Wire.Message) :=
  f.groupIndex.bind (fun i => m.groups[i]?)

private def sameField (f k : Wire.Field) (m ref : Wire.Message) : Bool :=
  f.number == k.number && f.name == k.name && f.kind == k.kind &&
  f.cardinality == k.cardinality && f.typeName == k.typeName &&
  groupOf f m == groupOf k ref && f.proto3Optional == k.proto3Optional &&
  f.defaultValue == k.defaultValue

/-- Compare by number AND name. A permutation of two string fields is
    observable, even though each separately has the expected wire type. -/
private def checkTypes (actual spec : Wire.Schema) : Check Unit := do
  for m in actual.messages do
    let some ref := spec.messages.find? (·.name == m.name) | continue
    expect (m.mapEntry == ref.mapEntry) s!"map entry {m.name}"
    for f in m.fields do
      expect (ref.fields.any fun k => sameField f k m ref) s!"field {m.name}.{f.name} at tag {f.number}"
  for e in actual.enums do
    let some ref := spec.enums.find? (·.name == e.name) | continue
    expect (e.values.all ref.values.contains) s!"enumeration {e.name}"

private def enumValue (s : Wire.Schema) (name : String) (n : Nat) : Check Unit := do
  let some e := s.enums.find? (·.name == name)
    | throw s!"unresolved option enum {name}"
  expect (e.values.any (·.2 == int32 n)) s!"unrecognized {name} value {n}"

/-- Every actual option tag, including a nested tag, must have a field in
    the supplied schema. This prevents an older declaration with a newer,
    otherwise decodable payload from silently acquiring new behavior. -/
private def value (s : Wire.Schema) : Nat → String → Nat → Nat → Field → Check Unit
  | 0, _, _, _, _ => throw "excessive nested option data"
  | fuel+1, typeName, kind, label, field => do
    let name := (typeName.dropPrefix ".").toString
    match field with
    | .int _ i =>
      expect (![1,2,6,7,9,10,11,12,15,16].contains kind) s!"integer type {name}"
      if kind == 14 then enumValue s name i
    | .fixed _ width _ =>
      expect (if width == 8 then [1,6,16].contains kind else [2,7,15].contains kind)
        s!"fixed width {name}"
    | .block _ b =>
      if kind == 9 || kind == 12 then return ()
      if kind == 14 && label == 3 then
        for i in ← need (unpackPath b.size b) name do enumValue s name i
        return ()
      expect (kind == 11) s!"message type {name}"
      let [m] := s.messages.filter (·.name == name)
        | throw s!"unresolved option message {name}"
      let mut seen := []
      let mut groups := []
      for actual in ← need b.fields name do
        let some f := m.fields.find? (·.number == actual.tag)
          | throw s!"option {name} has no declared tag {actual.tag}"
        if f.cardinality != 3 then
          expect (!seen.contains f.number) s!"repeated singular field {name}.{f.name}"
          seen := f.number :: seen
        if let some one := f.groupIndex then
          expect (!groups.contains one) s!"multiple oneof values in {name}"
          groups := one :: groups
        value s fuel f.typeName f.kind f.cardinality actual

private structure Context where
  schema : Wire.Schema
  file : String
  available : List Slot

private def uses (c : Context) (kind : String) (r : Fields) (n : Nat) : Check Unit := do
  let opts ← need (r.child n) c.file
  if opts.isEmpty then return ()
  let owner := ".google.protobuf." ++ kind ++ "Options"
  for d in slots do
    if d.owner != owner then continue
    let occurrences := opts.many d.tag
    if occurrences.isEmpty then continue
    expect (decide (d ∈ c.available)) s!"{c.file} has no visible declaration for {d.name}"
    expect (d.label == 3 || occurrences.length == 1) s!"duplicate {d.name}"
    for actual in occurrences do
      if d.name.startsWith "buf.validate." then
        -- Only the outer slot is pinned. Protovalidate owns the rule language.
        let .block .. := actual | throw s!"invalid {d.name} wire type"
      else
        value c.schema 128 d.typeName d.kind d.label actual

private def enumUses (c : Context) (rows : List Fields) : Check Unit := do
  for e in rows do
    uses c "Enum" e 3
    for v in ← children e 2 do uses c "EnumValue" v 3

private def messageUses (c : Context) : Nat → List Fields → Check Unit
  | 0, _ => throw "excessive nested option declarations"
  | fuel+1, rows => do
    for r in rows do
      uses c "Message" r 7
      for f in (← children r 2) ++ (← children r 6) do uses c "Field" f 8
      for o in ← children r 8 do uses c "Oneof" o 2
      enumUses c (← children r 4)
      messageUses c fuel (← children r 3)

def check (fs reference : List File) : Check Unit := do
  let pinned ← reference.mapM inFile
  expect (slots.all fun slot => slot.name.startsWith "buf.validate." ||
    decide (slot ∈ pinned.flatten)) "incomplete reference ABI"
  let declared ← fs.mapM fun f => do return (f.name, ← inFile f)
  expect (decide (declared.flatMap (·.2)).Nodup) "ambiguous extension declaration"
  let schema ← types fs
  checkTypes schema (← types reference)
  for f in fs do
    let visibleFiles ← visible fs f
    let slotsInScope := (declared.filter fun d => visibleFiles.contains d.1).flatMap (·.2)
    let c : Context := ⟨schema,f.name,slotsInScope⟩
    uses c "File" f.fields 8
    for ext in ← children f.fields 7 do uses c "Field" ext 8
    for s in ← children f.fields 6 do
      uses c "Service" s 3
      for op in ← children s 2 do uses c "Method" op 4
    messageUses c 128 (← children f.fields 4)
    enumUses c (← children f.fields 5)

end SfCore.ReadOptions
