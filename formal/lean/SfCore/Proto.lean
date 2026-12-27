/-!
# Binary inputs for translation validation

This is a read-only specification of the Protobuf primitives needed by
FileDescriptorSet. It is independent of generated accessor code. A block
stores bytes in little-endian order. Length is explicit even for all-zero
payloads. Every checked block must be consumed in full. Length-delimited
fields stay opaque until their containing message requests a typed view.
-/
namespace SfCore.Protobuf

structure Bytes where
  size : Nat
  value : Nat
  deriving DecidableEq, Repr

def Bytes.empty : Bytes := ⟨0, 0⟩

def Bytes.done (b : Bytes) : Bool := b.size == 0 && b.value == 0

def Bytes.cut (b : Bytes) (n : Nat) : Option (Bytes × Bytes) :=
  if n ≤ b.size then
    let scale := 1 <<< (8 * n)
    some (⟨n, b.value % scale⟩, ⟨b.size - n, b.value / scale⟩)
  else none

/-- No padding, truncation or overlapping bytes are permitted in a slice. -/
theorem Bytes.cut_exact {b head tail : Bytes} {n : Nat} (h : b.cut n = some (head, tail)) :
    head.size = n ∧ b.size = n + tail.size ∧
    head.value + (1 <<< (8 * n)) * tail.value = b.value := by
  unfold cut at h
  split at h
  · simp only [Option.some.injEq, Prod.mk.injEq] at h
    obtain ⟨rfl, rfl⟩ := h
    exact ⟨rfl, (Nat.add_sub_of_le (by assumption)).symm, Nat.mod_add_div _ _⟩
  · contradiction

def varint : Nat → Bytes → Option (Nat × Bytes)
  | 0, _ => none
  | n+1, b => do
    guard (b.size > 0)
    let v := b.value % 256
    let rest : Bytes := ⟨b.size - 1, b.value / 256⟩
    if v < 128 then return (v, rest)
    let (hi, tail) ← varint n rest
    return (v - 128 + 128 * hi, tail)

def Bytes.number (b : Bytes) : Option (Nat × Bytes) := do
  let (n, tail) ← varint 10 b
  guard (n < 18446744073709551616)
  return (n, tail)

inductive Field
  | int (tag n : Nat)
  | block (tag : Nat) (b : Bytes)
  | fixed (tag width n : Nat)
  deriving DecidableEq, Repr

abbrev Fields := List Field

def Bytes.field (b : Bytes) : Option (Field × Bytes) := do
  let (key, tail) ← b.number
  let tag := key / 8
  guard (0 < tag && tag < 536870912)
  match key % 8 with
  | 0 =>
    let (n, more) ← tail.number
    return (.int tag n, more)
  | 2 =>
    let (n, rest) ← tail.number
    let (v, more) ← rest.cut n
    return (.block tag v, more)
  | 1 | 5 =>
    let width := if key % 8 == 1 then 8 else 4
    let (v, more) ← tail.cut width
    return (.fixed tag width v.value, more)
  | _ => none

def message : Nat → Bytes → Option Fields
  | 0, b => if b.done then some [] else none
  | n+1, b => do
    if b.done then return []
    let (f, rest) ← b.field
    return f :: (← message n rest)

def Bytes.fields (b : Bytes) : Option Fields := message b.size b

theorem message_empty {n : Nat} {b : Bytes} :
    message n b = some [] ↔ b = Bytes.empty := by
  rcases b with ⟨len, bits⟩
  cases n with
  | zero =>
    simp [message, Bytes.done, Bytes.empty]
  | succ n =>
    simp only [message]
    split
    · simp_all [Bytes.done, Bytes.empty]
    · cases e : (Bytes.mk len bits).field <;> simp
      · simp_all [Bytes.done, Bytes.empty]
      · rename_i p
        cases e' : message n p.2 <;> simp_all [Bytes.done, Bytes.empty]

/-- The outer spine consists of single field blocks, never a tag plus an
    unchecked suffix. Inner messages are parsed by the same specification. -/
def Bytes.single (b : Bytes) : Option Field := do
  let (f, tail) ← b.field
  if tail.done then return f else none

theorem single_exact {b : Bytes} {f : Field} (h : b.single = some f) :
    b.field = some (f, Bytes.empty) := by
  unfold Bytes.single at h
  cases e : b.field with
  | none => simp [e] at h
  | some pair =>
    rcases pair with ⟨x, ⟨n,v⟩⟩
    simp only [e, Option.bind_eq_bind, Option.bind] at h
    split at h <;> simp_all [Bytes.empty, Bytes.done]

def Bytes.listAux : Nat → Nat → List UInt8
  | 0, _ => []
  | n+1, v => UInt8.ofNat (v % 256) :: listAux n (v / 256)

/-- Protobuf identifiers are ASCII. Avoid converting an entire buffer
    through Array operations during kernel reduction for that common case.
    Non-ASCII text is still validated with Lean's standard UTF-8 decoder. -/
def Bytes.characters : Nat → Nat → Option (List Char)
  | 0, _ => some []
  | n+1, v => do
    if v % 256 < 128 then
      return Char.ofNat (v % 256) :: (← characters n (v / 256))
    let rest ← String.fromUTF8? ⟨(listAux (n+1) v).toArray⟩
    return rest.toList

def Bytes.text (b : Bytes) : Option String :=
  (characters b.size b.value).map String.ofList

/-- One file per row. Each element retains a complete protobuf field
    including its original tag, wire type, length, and unmodified payload. -/
structure FileBlock where
  fields : List Bytes
  /-- SourceCodeInfo.Location wire records for enum values with comments. -/
  comments : List Bytes
  deriving DecidableEq

abbrev Image := List FileBlock

/-- Structural recursion keeps sorting reducible in the kernel. The
    permutation theorem guards against dropping a record or a duplicate. -/
def place {α : Type} (le : α → α → Bool) (a : α) : List α → List α
  | [] => [a]
  | b :: xs => if le a b then a :: b :: xs else b :: place le a xs

def orderBy {α : Type} (xs : List α) (le : α → α → Bool) : List α :=
  xs.foldr (place le) []

theorem place_perm {α : Type} (le : α → α → Bool) (a : α) (xs : List α) :
    (place le a xs).Perm (a :: xs) := by
  induction xs with
  | nil => exact .refl _
  | cons b bs ih =>
    rw [place]
    split
    · exact .refl _
    · exact (List.Perm.cons b ih).trans (.swap _ _ _)

theorem orderBy_perm {α : Type} (xs : List α) (le : α → α → Bool) :
    (orderBy xs le).Perm xs := by
  induction xs with
  | nil => exact .refl _
  | cons a as ih => exact (place_perm le a _).trans (.cons a ih)

def Field.tag : Field → Nat
  | .int i _ | .block i _ | .fixed i _ _ => i

def Fields.many (r : Fields) (i : Nat) : List Field := r.filter (·.tag == i)

/-- Singular scalar options use their actual wire type. An ambiguous
    duplicate scalar is not considered a certificate for a single value. -/
def Fields.scalar? (r : Fields) (i : Nat) : Option (Option Nat) :=
  match r.many i with
  | [] => some none
  | [.int _ n] => some (some n)
  | _ => none

def Fields.num (r : Fields) (i : Nat) (fallback : Nat := 0) : Option Nat :=
  (r.scalar? i).map (·.getD fallback)

def Fields.flag (r : Fields) (i : Nat) : Option Bool :=
  (r.num i).map (· != 0)

def Fields.blobs (r : Fields) (i : Nat) : Option (List Bytes) :=
  (r.many i).mapM fun
    | .block _ v => some v
    | _ => none

def Fields.strings (r : Fields) (i : Nat) : Option (List String) := do
  (← r.blobs i).mapM Bytes.text

def Fields.str? (r : Fields) (i : Nat) : Option (Option String) := do
  match ← r.strings i with
  | [] => return none
  | [s] => return some s
  | _ => none

def Fields.str (r : Fields) (i : Nat) : Option String :=
  (r.str? i).map (·.getD "")

def Fields.children (r : Fields) (i : Nat) : Option (List Fields) := do
  (← r.blobs i).mapM Bytes.fields

def Fields.child? (r : Fields) (i : Nat) : Option (Option Fields) := do
  match ← r.children i with
  | [] => return none
  | [o] => return some o
  | _ => none

def Fields.child (r : Fields) (i : Nat) : Option Fields :=
  (r.child? i).map (·.getD [])

def int32 (x : Nat) : Int :=
  if x % 4294967296 < 2147483648 then ↑(x % 4294967296) else ↑(x % 4294967296) - 4294967296

def qualify (parent name : String) : String :=
  if parent.isEmpty then name else parent ++ "." ++ name

structure File where
  name : String
  packageName : String
  syntaxName : String
  edition : Nat
  input : Bool
  fields : Fields
  comments : List Fields
  deriving DecidableEq

def FileBlock.decode (roots : List String) (b : FileBlock) : Option File := do
  let r : Fields ← b.fields.mapM Bytes.single
  let name ← r.str 1
  guard (!name.isEmpty)
  let cs ← b.comments.mapM fun c => do
    let .block 1 comment ← c.single | none
    comment.fields
  return ⟨name, ← r.str 2, ← r.str 12, ← r.num 14, roots.contains name, r, cs⟩

def files (input : Image) (roots : List String) : Option (List File) := do
  let fs ← input.mapM (FileBlock.decode roots)
  let names := fs.map File.name
  guard (decide (names.Nodup ∧ roots.Nodup))
  guard (!roots.isEmpty && roots.all (names.contains ·))
  return fs


end SfCore.Protobuf
