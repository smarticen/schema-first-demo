import SfCore.ProtoSchema
import SfCore.Partition

/-!
# The complete FileDescriptorSet as a kernel input

The source is the concatenation of fixed-size pieces of the original
file, cut independently of Protobuf field boundaries. Reading a descriptor
here never consults a file index, field offset or tag supplied by a probe.
Every declaration is present before computing any import closure.
-/
namespace SfCore.Protobuf

def Bytes.join (pieces : List Bytes) : Bytes := pieces.foldr Bytes.append Bytes.empty

theorem Bytes.join_eq (pieces : List (List UInt8)) :
    join (pieces.map ofOctets) = ofOctets pieces.flatten := by
  induction pieces with
  | nil => rfl
  | cons x xs ih =>
    unfold join at *
    simp [ih, ofOctets_append]

/-- A source record can influence a status code only through a leading
    comment attached to an enum value. Keep the entire location record. -/
private def sourceComments (r : Fields) : Option (List Fields) := do
  let infos ← r.children 9
  let groups ← infos.mapM (·.children 1)
  let locations ← groups.flatten.mapM fun loc => do
    if (loc.many 3).isEmpty then return []
    let (path,_) ← location loc
    match path with
    | [5,_,2,_] => return [loc]
    | _ => return []
  return locations.flatten

def readFile (roots : List String) (field : Field) : Option File := do
  let .block 1 data := field | none
  let r ← data.fields
  let name ← r.str 1
  guard (!name.isEmpty)
  let owned := roots.contains name
  let cs ← if owned then sourceComments r else some []
  return ⟨name, ← r.str 2, ← r.str 12, ← r.num 14, owned, r, cs⟩

/-- No projection or reachability search takes place in this read. -/
def originalFiles (b : Bytes) (roots : List String) : Option (List File) := do
  let fs ← (← b.fields).mapM (readFile roots)
  let names := fs.map File.name
  if decide (names.Nodup ∧ roots.Nodup) && !roots.isEmpty && roots.all (names.contains ·) then
    return fs
  else none

/-- Root selection is separate from binary decoding. All input rows have
    to be present exactly once and the wire message must be fully framed. -/
def Reads (b : Bytes) (roots : List String) : Prop :=
  ∃ rows fs, WirePacket b rows ∧ rows.mapM (readFile roots) = some fs ∧
    fs.length = rows.length ∧ (fs.map File.name).Nodup ∧ roots.Nodup ∧
    roots ≠ [] ∧ ∀ name ∈ roots, name ∈ fs.map File.name

private theorem mapM_length {α β : Type} {xs : List α} {ys : List β} {f : α → Option β}
    (h : xs.mapM f = some ys) : ys.length = xs.length := by
  induction xs generalizing ys with
  | nil => simp_all
  | cons x xs ih =>
    simp only [List.mapM_cons, Option.bind_eq_bind, Option.bind_eq_some_iff,
      Option.pure_def, Option.some.injEq] at h
    obtain ⟨_,_,_,rest,rfl⟩ := h
    simp [ih rest]

theorem reads {b : Bytes} {roots : List String} {fs : List File}
    (h : originalFiles b roots = some fs) : Reads b roots := by
  unfold originalFiles at h
  cases e : b.fields with
  | none => simp [e] at h
  | some rows =>
    cases f : rows.mapM (readFile roots) with
    | none => simp [e,f] at h
    | some xs =>
      simp only [e, f, Option.bind_eq_bind, Option.bind] at h
      split at h
      · rename_i ok
        simp only [Bool.and_eq_true,decide_eq_true_eq] at ok
        refine ⟨rows,xs,Bytes.fields_iff.mp e,f,mapM_length f,ok.1.1.1,ok.1.1.2,?_,?_⟩
        · simpa using ok.1.2
        · simpa [List.all_eq_true] using ok.2
      · contradiction

end SfCore.Protobuf
