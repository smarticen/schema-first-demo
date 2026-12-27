import SfCore.ProtoProofs

/-!
# Validating a proposed split of a binary message

Offsets, lengths and payload starts may come from any scanner. The checker
has no access to its tags or decoded values. All fields, including the ones
later left out of an application certificate, must account for the entire
byte sequence in order. Submessages are read only from checked payloads.
-/
namespace SfCore.Protobuf

def Bytes.ofOctets (xs : List UInt8) : Bytes :=
  xs.foldr (fun x b => Bytes.cons x.toNat b) Bytes.empty

theorem Bytes.ofOctets_append (xs ys : List UInt8) :
    ofOctets (xs ++ ys) = (ofOctets xs).append (ofOctets ys) := by
  induction xs with
  | nil => simp [ofOctets, append, empty]
  | cons x xs ih =>
    change cons x.toNat (ofOctets (xs ++ ys)) = (cons x.toNat (ofOctets xs)).append _
    rw [ih]
    exact (cons_append _).symm

theorem Bytes.ofOctets_injective {xs ys : List UInt8} (h : ofOctets xs = ofOctets ys) :
    xs = ys := by
  induction xs generalizing ys with
  | nil => cases ys <;> simp_all [ofOctets, empty, cons]
  | cons x xs ih =>
    cases ys with
    | nil => simp [ofOctets, empty, cons] at h
    | cons y ys =>
      change cons x.toNat (ofOctets xs) = cons y.toNat (ofOctets ys) at h
      generalize hx : ofOctets xs = a at h
      generalize hy : ofOctets ys = b at h
      cases a; cases b
      simp only [cons, mk.injEq] at h
      have ax : x.toNat < 256 := x.toNat_lt
      have ay : y.toNat < 256 := y.toNat_lt
      rw [show x = y from UInt8.toNat_inj.mp (by omega), ih (ys := ys) (by rw [hx,hy]; simp; omega)]

/-- Balanced packing avoids successively shifting the entire input by
    one octet for large descriptors. Fuel only changes the cost. -/
def Bytes.pack : Nat → List UInt8 → Bytes
  | 0, xs => ofOctets xs
  | n+1, xs =>
    if xs.length ≤ 128 then ofOctets xs else
      let i := xs.length / 2
      (pack n (xs.take i)).append (pack n (xs.drop i))

theorem Bytes.pack_eq (n : Nat) (xs : List UInt8) : pack n xs = ofOctets xs := by
  induction n generalizing xs with
  | zero => rfl
  | succ n ih =>
    simp only [pack]
    split
    · rfl
    · rw [ih, ih, ← ofOctets_append, List.take_append_drop]

namespace Partition

structure Cut where
  octets : List UInt8
  payload : List UInt8

structure Row where
  raw : Bytes
  field : Field
  payload : List UInt8

def Row.validBody (r : Row) : Bool :=
  match r.field with
  | .block _ b => decide (Bytes.pack 24 r.payload = b)
  | _ => true

def read (c : Cut) : Option Row := do
  let b := Bytes.pack 24 c.octets
  let r := Row.mk b (← b.single) c.payload
  if r.validBody then return r else none

def check (input : List UInt8) (cuts : List Cut) : Option (List Row) :=
  if cuts.flatMap Cut.octets == input then cuts.mapM read else none

def select (rows : List Row) (p : Field → Bool) : List Bytes :=
  (rows.filter fun r => p r.field).map Row.raw

variable {input : List UInt8} {cuts : List Cut} {rows : List Row}

private theorem read_ok {c : Cut} {r : Row} (h : read c = some r) :
    r.raw = Bytes.ofOctets c.octets ∧ r.raw.single = some r.field ∧ r.validBody = true := by
  simp only [read, Bytes.pack_eq, Option.bind_eq_bind] at h
  cases e : (Bytes.ofOctets c.octets).single with
  | none => simp [e] at h
  | some f =>
    simp only [e, Option.bind] at h
    split at h
    · cases h
      exact ⟨rfl,e,by assumption⟩
    · contradiction

private theorem reassemble (h : cuts.mapM read = some rows) :
    (rows.map Row.raw).foldr Bytes.append Bytes.empty = Bytes.ofOctets (cuts.flatMap Cut.octets) ∧
    rows.length = cuts.length ∧
    ∀ r ∈ rows, r.raw.single = some r.field ∧ r.validBody = true := by
  induction cuts generalizing rows with
  | nil => simp at h; subst rows; exact ⟨rfl,rfl,by simp⟩
  | cons c cs ih =>
    cases e : read c with
    | none => simp [e] at h
    | some r =>
      cases t : cs.mapM read with
      | none => simp [e,t] at h
      | some rs =>
        simp [e,t] at h
        subst rows
        obtain ⟨eq,len,each⟩ := ih t
        obtain ⟨val,ok⟩ := read_ok e
        simp [eq,len,val,Bytes.ofOctets_append]
        exact ⟨val ▸ ok, each⟩

private theorem decode_rows (h : ∀ r ∈ rows, r.raw.single = some r.field) :
    (rows.map Row.raw).mapM Bytes.single = some (rows.map Row.field) := by
  induction rows with
  | nil => rfl
  | cons r rs ih =>
    simp [h r (by simp),ih (fun a mem => h a (by simp [mem]))]

/-- All decoded rows coincide with the unique message obtained by reading
    the complete input, even if the scanner proposes arbitrary cuts. -/
theorem sound (h : check input cuts = some rows) :
    (Bytes.ofOctets input).fields = some (rows.map Row.field) ∧
    rows.length = cuts.length ∧
    ∀ r ∈ rows, ∀ tag b, r.field = .block tag b → Bytes.ofOctets r.payload = b := by
  unfold check at h
  split at h
  · rename_i same
    obtain ⟨eq,len,each⟩ := reassemble h
    have parsed := (Bytes.join_singles (decode_rows (rows := rows) fun r mem => (each r mem).1)).1
    rw [eq, eq_of_beq same] at parsed
    refine ⟨parsed,len,?_⟩
    intro r mem tag b hb
    simpa [Row.validBody,hb,Bytes.pack_eq] using (each r mem).2
  · contradiction

/-- Filtering by semantic field identity preserves order and multiplicity. -/
theorem selected (h : check input cuts = some rows) (p : Field → Bool) :
    (select rows p).mapM Bytes.single = some ((rows.map Row.field).filter p) := by
  unfold check at h
  split at h
  · have each := (reassemble h).2.2
    unfold select
    rw [List.filter_map]
    exact decode_rows fun r mem => (each r (List.mem_filter.mp mem).1).1
  · contradiction

end Partition
end SfCore.Protobuf
