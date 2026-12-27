import Lean.Data.Json
import SfCore.Proto
import SfCore.Wire

/-!
# Independent check of the binary Protobuf-ES challenge

The probe decodes a Go sample, writes it, merges that serialization into
the decoded message, then writes the result. Check that relation on wire
values, without loading either runtime or using a projected Go result.
-/
namespace SfCore.ReadWire
open Protobuf

private abbrev Check := Except String

private def expect (p : Bool) (why : String) : Check Unit := do
  unless p do throw s!"binary evidence mismatch: {why}"

private def digit64 (x : Nat) : Check Nat :=
  if 65 ≤ x && x ≤ 90 then return x - 65
  else if 97 ≤ x && x ≤ 122 then return x - 71
  else if 48 ≤ x && x ≤ 57 then return x + 4
  else if x == 43 then return 62
  else if x == 47 then return 63
  else throw "invalid base64 character in observation"

/-- Probes carry bytes using padded, canonical RFC 4648 base64.
    Do not use the result of the CLI's own JSON/base64 decoder here. -/
def payload (data : String) : Check ByteArray := do
  let b := data.toUTF8
  expect (b.size > 0 && b.size % 4 == 0) "base64 length"
  let mut output := ByteArray.emptyWithCapacity (3 * (b.size / 4))
  for i in [:b.size/4] do
    let p := i*4
    let a ← digit64 b[p]!.toNat
    let c ← digit64 b[p+1]!.toNat
    let d := b[p+2]!.toNat
    let e := b[p+3]!.toNat
    output := output.push (UInt8.ofNat (4*a + c/16))
    if d == 61 then
      expect (p+4 == b.size && e == 61 && c%16 == 0) "base64 tail"
    else
      let x ← digit64 d
      output := output.push (UInt8.ofNat (16*(c%16) + x/4))
      if e == 61 then
        expect (p+4 == b.size && x%4 == 0) "base64 padding"
      else
        output := output.push (UInt8.ofNat (64*(x%4) + (← digit64 e)))
  return output

def parse (b : ByteArray) : Check Fields := do
  let mut n := 0
  for i in [:b.size] do
    n := (n <<< 8) + b[b.size - i - 1]!.toNat
  let some fs := (Bytes.mk b.size n).fields | throw "malformed wire sample"
  return fs

-- The sample uses finite floats. Keep the exact little-endian bits, including
-- the sign, and compare 64-bit integers without passing through JS numbers.
private def width (kind : Nat) : Nat :=
  if [1,6,16].contains kind then 8
  else if [2,7,15].contains kind then 4
  else 0

private def compatible (kind : Nat) : Field → Bool
  | .fixed _ w _ => width kind == w
  | .block _ b => match kind with
    | 9 => b.text.isSome
    | 11 => b.fields.isSome
    | 12 => true
    | _ => false
  | .int _ value => [3,4,5,8,13,14,17,18].contains kind && (kind != 8 || value ≤ 1)

-- Flatten legal packed and unpacked occurrences in encounter order.
private def elements (f : Wire.Field) (fs : Fields) : Option Fields := do
  let mut out := []
  for value in fs do
    if compatible f.kind value then
      out := value :: out
    else
      let .block tag b := value | none
      guard (b.size > 0 && ![9,10,11,12].contains f.kind)
      let mut rest := b
      for _ in [:b.size] do
        if rest.done then break
        let w := width f.kind
        let (item, tail) ← if w == 0 then do
            let (v, tail) ← rest.number
            pure (Field.int tag v, tail)
          else do
            let (v, tail) ← rest.cut w
            pure (Field.fixed tag w v.value, tail)
        guard (compatible f.kind item)
        out := item :: out
        rest := tail
      guard rest.done
  return out.reverse

private def entries (entry : Wire.Message) (fs : Fields) : Option (List (Field × Field)) := do
  let [k,v] := entry.fields | none
  fs.mapM fun x => do
    let .block _ data := x | none
    let row ← data.fields
    let [key] := row.many 1 | none
    let [value] := row.many 2 | none
    guard (row.length == 2 && compatible k.kind key && compatible v.kind value)
    return (key,value)

private def proto3 (s : Wire.Schema) (file : String) : Bool :=
  s.files.any fun row => row.1 == file && row.2.1 == "proto3"

-- A single-valued closed enum cannot supply two distinct numeric samples.
-- A zero-only open enum can: the reader must preserve the unrecognized value.
private def enumeration (s : Wire.Schema) (f : Wire.Field) (n : Nat) (defaultOnly : Bool) : Bool :=
  s.enums.any fun e => Id.run do
    if "." ++ e.name != f.typeName then return false
    let some (_,first) := e.values.head? | return false
    let v := int32 n
    if defaultOnly then return v == first
    if e.values.any (·.2 != first) then
      return v != first && e.values.any (·.2 == v)
    if f.groupIndex.isSome then return v == first
    if proto3 s e.file then return v == 1
    return v == first || (first == 0 && v == 1)

private def zero (s : Wire.Schema) (f : Wire.Field) : Field → Bool
  | .int _ n => if f.kind == 14 then enumeration s f n true else n == 0
  | .fixed _ _ bits => bits == 0
  | .block _ b => b.done

-- Check the diagnostic properties of a challenge independently of the Go
-- sample builder. In particular integer width must exercise the unsafe range
-- of JS Number, and the chosen floating-point values are finite and nonzero.
private def live (s : Wire.Schema) (f : Wire.Field) (v : Field) : Bool := Id.run do
  match v with
  | .int _ n =>
    match f.kind with
    | 14 => return enumeration s f n false
    | 3 => return 2^53 < n && n < 2^64 - 2^53
    | 4 => return n > 2^53
    | 18 => return (n+1)/2 > 2^53
    | _ => return n != 0
  | .fixed _ _ bits =>
    match f.kind with
    | 1 => return 0 < bits % 2^63 && bits % 2^63 < 0x7ff0000000000000
    | 2 => return 0 < bits % 2^31 && bits % 2^31 < 0x7f800000
    | 6 => return bits > 2^53
    | 16 => return 2^53 < bits && bits < 2^64 - 2^53
    | _ => return bits != 0
  | .block _ b =>
    if f.kind != 11 then return !b.done
    -- Child samples initialize only required subfields. Each child type
    -- receives its own complete challenge, including recursive types.
    let some child := s.messages.find? (fun m => "." ++ m.name == f.typeName) | return false
    let some fields := b.fields | return false
    let required := child.fields.filter (·.cardinality == 2)
    return fields.length == required.length && required.all fun r =>
      match fields.many r.number with
      | [item] => compatible r.kind item
      | _ => false

private def repeated (s : Wire.Schema) (f : Wire.Field) (before after : Fields) : Bool := Id.run do
  if let some entry := s.messages.find? (fun m => m.mapEntry && "." ++ m.name == f.typeName) then
    -- Two distinct keys are overwritten on merge. Entry order is immaterial.
    let [key,value] := entry.fields | return false
    let some [a,b] := entries entry before | return false
    let some [c,d] := entries entry after | return false
    let (x,y) := if zero s key a.1 then (b,a) else (a,b)
    return live s key x.1 && zero s key y.1 && live s value x.2 &&
      (if value.kind == 11 then live s value y.2 else zero s value y.2) &&
      decide ((a = c ∧ b = d) ∨ (a = d ∧ b = c))
  let some xs := elements f before | return false
  let some ys := elements f after | return false
  let sampled := match xs with
    | [x] => f.kind == 11 && live s f x
    | [x,y] => f.kind != 11 && live s f x && zero s f y
    | _ => false
  return sampled && decide (xs ++ xs = ys)

private def shadow (kind : Nat) : Field → Field
  | .int tag n => .int tag (if kind == 14 then n else 0)
  | .fixed tag w _ => .fixed tag w 0
  | .block tag _ => .block tag Bytes.empty

private def singular (s : Wire.Schema) (m : Wire.Message) (f : Wire.Field)
    (before after : Fields) : Bool := Id.run do
  let [v] := after | return false
  let expected := if f.kind == 11 then [v] else [shadow f.kind v, v]
  let isOptional := f.kind != 11 && (f.proto3Optional ||
    (f.cardinality == 1 && f.groupIndex.isNone && !proto3 s m.file))
  let sampled := if isOptional then f.defaultValue.isSome || zero s f v ||
      (s.files.any (fun row => row.1 == m.file && row.2.1 == "editions") && live s f v)
    else live s f v
  return compatible f.kind v && sampled && decide (before = expected)

def sentinel (m : Wire.Message) : Field := Id.run do
  let known := m.fields.map Wire.Field.number
  let mut marker := 536870911
  for _ in [:known.length] do
    if !known.contains marker then break
    marker := marker - 1
  return Field.int marker 321

def unknown (m : Wire.Message) (xs : Fields) : Fields :=
  let known := m.fields.map Wire.Field.number
  xs.filter fun x => !known.contains x.tag

def selected (m : Wire.Message) (n : Nat) (xs : Fields) : List Wire.Field :=
  m.fields.filter fun f => f.groupIndex == some n && decide (xs.many f.number ≠ [])

private abbrev FieldRule (s : Wire.Schema) (m : Wire.Message) (f : Wire.Field)
    (xs ys : Fields) : Prop :=
  (f.groupIndex.isSome = true ∧ xs = [] ∧ ys = []) ∨
  (xs ≠ [] ∧ ys ≠ [] ∧
    (if f.cardinality == 3 then repeated s f xs ys else singular s m f xs ys) = true)

private abbrev Markers (m : Wire.Message) (before after : Fields) : Prop :=
  unknown m before = [sentinel m] ∧ unknown m after = [sentinel m, sentinel m]

private abbrev Accepted (s : Wire.Schema) (m : Wire.Message) (before after : Fields) : Prop :=
  Markers m before after ∧
  (∀ n ∈ List.range m.groups.length, (selected m n before).length = 1) ∧
  (∀ f ∈ m.fields, FieldRule s m f (before.many f.number) (after.many f.number))

private def mismatch (s : Wire.Schema) (m : Wire.Message) (before after : Fields) : String := Id.run do
  unless Markers m before after do return s!"wire {m.name}: unknown field mismatch"
  for i in [:m.groups.length] do
    unless (selected m i before).length == 1 do return s!"wire {m.name}: oneof {i} mismatch"
  for f in m.fields do
    unless FieldRule s m f (before.many f.number) (after.many f.number) do
      return s!"wire {m.name}.{f.name}: field mismatch"
  return s!"wire {m.name}: invalid sample"

/-- A single sample as transmitted before and after codec processing. -/
def checkMessage (s : Wire.Schema) (m : Wire.Message) (input output : ByteArray) : Check Unit :=
  if input = output then .error s!"wire {m.name}: unchanged challenge" else
  match parse input, parse output with
  | .ok before, .ok after =>
    if Accepted s m before after then .ok () else .error (mismatch s m before after)
  | .error e, _ | _, .error e => .error e

/-- Every accepted exchange changes the bytes, retains one unknown witness
    twice, exercises every ordinary field and preserves the exact selected
    case of each oneof. These conclusions apply to arbitrary byte strings. -/
theorem coverage {s : Wire.Schema} {m : Wire.Message} {input output : ByteArray}
    (h : checkMessage s m input output = .ok ()) :
    input ≠ output ∧ ∃ before after : Fields,
      parse input = .ok before ∧ parse output = .ok after ∧
      unknown m before = [sentinel m] ∧ unknown m after = [sentinel m, sentinel m] ∧
      (∀ f ∈ m.fields, f.groupIndex = none →
        before.many f.number ≠ [] ∧ after.many f.number ≠ []) ∧
      (∀ i < m.groups.length, (selected m i before).length = 1 ∧
        selected m i before = selected m i after) := by
  unfold checkMessage at h
  split at h
  · contradiction
  rename_i different
  split at h
  · rename_i before after hin hout
    split at h
    · rename_i valid
      obtain ⟨⟨a,b⟩,groups,fields⟩ := valid
      refine ⟨different,before,after,hin,hout,a,b,?_,?_⟩
      · intro f hf ordinary
        rcases fields f hf with ⟨present,_,_⟩ | ⟨x,y,_⟩
        · simp [ordinary] at present
        · exact ⟨x,y⟩
      · intro i hi
        refine ⟨groups i (List.mem_range.mpr hi), List.filter_congr ?_⟩
        intro f hf
        rcases fields f hf with ⟨_,x,y⟩ | ⟨x,y,_⟩ <;> simp [x,y]
    · contradiction
  all_goals contradiction

/-- Require exactly the entire observed wire closure, including DTOs that are
    only referenced transitively. Map-entry records have no public codec. -/
def check (challenge : String) (actual : List (String × String)) (schema : Wire.Schema) : Check Unit :=
  match (Lean.Json.parse challenge).bind Lean.Json.getObj? with
  | .error e => .error e
  | .ok inputs =>
    if inputs.keys ≠ Wire.available schema then .error "wire challenge types differ from schema"
    else if actual.map Prod.fst ≠ Wire.available schema then .error "wire response types differ from schema"
    else do
      for m in schema.messages do
        if m.mapEntry then continue
        let some input := inputs.get? m.name | throw s!"missing challenge {m.name}"
        let some output := actual.lookup m.name | throw s!"missing wire sample {m.name}"
        checkMessage schema m (← payload (← input.getStr?)) (← payload output)

/-- Jointly omitting a DTO from both reports cannot discharge the check. -/
theorem exactTypes {raw : String} {actual : List (String × String)} {s : Wire.Schema}
    (h : check raw actual s = .ok ()) :
    ∃ inputs, (Lean.Json.parse raw).bind Lean.Json.getObj? = .ok inputs ∧
      inputs.keys = Wire.available s ∧ actual.map Prod.fst = Wire.available s := by
  unfold check at h
  split at h
  · contradiction
  rename_i inputs parsed
  split at h
  · contradiction
  rename_i request
  split at h
  · contradiction
  rename_i response
  exact ⟨inputs,parsed,by simpa using request,by simpa using response⟩

end SfCore.ReadWire
