import SfCore.Proto

/-!
The wire specification below describes a varint by *digits*, independently
of the reader's division and masking. The low seven-bit digits carry a
continuation flag. The final digit has no flag. We retain an arbitrary suffix
throughout, including a suffix which is not itself a well-formed message.
-/
namespace SfCore.Protobuf

def Bytes.cons (octet : Nat) (tail : Bytes) : Bytes :=
  ⟨tail.size + 1, octet + 256 * tail.value⟩

def Digits (ds : List Nat) : Prop := ∀ d ∈ ds, d < 128

/-- Positional base-128 value, low digits first. -/
def magnitude (ds : List Nat) (high : Nat) : Nat :=
  ds.foldr (fun d n => d + 128 * n) high

/-- Prefix the supplied octets with the continuation bytes only. -/
def continuations (ds : List Nat) (suffix : Bytes) : Bytes :=
  ds.foldr (fun d b => Bytes.cons (128+d) b) suffix

variable {b tail : Bytes} {n fuel d : Nat} {ds : List Nat}

private theorem stop_read (hd : d < 128) :
    varint (fuel+1) (Bytes.cons d tail) = some (d, tail) := by
  have small : d < 256 := by omega
  simp [varint, guard, Bytes.cons, Nat.add_mul_mod_self_left, Nat.mod_eq_of_lt small,
    Nat.add_mul_div_left, Nat.div_eq_of_lt small, hd]

private theorem more_read (hd : d < 128) :
    varint (fuel+1) (Bytes.cons (128+d) tail) =
      (varint fuel tail).map (fun p => (d + 128 * p.1, p.2)) := by
  have small : 128 + d < 256 := by omega
  have more : ¬ 128 + d < 128 := by omega
  simp [varint, guard, Bytes.cons, Nat.add_mul_mod_self_left, Nat.mod_eq_of_lt small,
    Nat.add_mul_div_left, Nat.div_eq_of_lt small, more]
  cases varint fuel tail <;> simp

private theorem read_digits (digits : Digits ds) (enough : ds.length ≤ fuel) :
    varint fuel (continuations ds tail) =
      (varint (fuel - ds.length) tail).map (fun p => (magnitude ds p.1, p.2)) := by
  induction ds generalizing fuel with
  | nil => simp [continuations, magnitude]
  | cons d ds ih =>
    cases fuel with
    | zero => simp at enough
    | succ fuel =>
      have hd := digits d List.mem_cons_self
      have more : Digits ds := fun i mem => digits i (List.mem_cons_of_mem _ mem)
      change varint _ (Bytes.cons (128+d) (continuations ds tail)) = _
      rw [more_read hd, ih more (by simpa using enough)]
      simp [magnitude, Function.comp_def]

/-- The exact byte prefix, its numerical interpretation, and the untouched
    tail. This accepts non-minimal encodings as well as minimal ones. -/
theorem varint_iff :
    varint fuel b = some (n,tail) ↔
      ∃ ds last, Digits ds ∧ last < 128 ∧ ds.length < fuel ∧
        b = continuations ds (Bytes.cons last tail) ∧ n = magnitude ds last := by
  constructor
  · intro h
    induction fuel generalizing b n with
    | zero => cases h
    | succ k ih =>
      rcases b with ⟨size,bits⟩
      cases size with
      | zero => cases h
      | succ len =>
        let low := bits % 256
        let rest : Bytes := ⟨len,bits / 256⟩
        have splitByte : (⟨len+1,bits⟩ : Bytes) = Bytes.cons low rest := by
          simp [Bytes.cons, low, rest, Nat.mod_add_div]
        rw [splitByte] at h ⊢
        by_cases small : low < 128
        · rw [stop_read small] at h
          obtain ⟨rfl, rfl⟩ := Prod.mk.inj (Option.some.inj h)
          exact ⟨[],low,by simp [Digits],small,Nat.zero_lt_succ k,rfl,rfl⟩
        · have limit : low < 256 := Nat.mod_lt _ (by decide)
          have digit : low - 128 < 128 := by omega
          have repr : low = 128 + (low - 128) := by omega
          rw [repr, more_read digit] at h
          cases e : varint k rest with
          | none => simp [e] at h
          | some pair =>
            rcases pair with ⟨high,after⟩
            simp only [e, Option.map_some, Option.some.injEq, Prod.mk.injEq] at h
            obtain ⟨rfl, rfl⟩ := h
            obtain ⟨ds,last,hds,hl,hlen,hrest,val⟩ := ih e
            refine ⟨(low-128) :: ds, last, ?_, hl, by simpa using hlen, ?_, ?_⟩
            · simp only [Digits, List.forall_mem_cons]
              exact ⟨digit, hds⟩
            · change Bytes.cons low rest = Bytes.cons (128+(low-128)) _
              rw [hrest]
              exact congrArg (fun i => Bytes.cons i _) repr
            · rw [val]; rfl
  · rintro ⟨ds,last,digits,small,room,rfl,rfl⟩
    rw [read_digits digits (Nat.le_of_lt room)]
    rw [show fuel - ds.length = (fuel - ds.length - 1) + 1 by omega, stop_read small]
    rfl

/-- No continuation byte may terminate a prefix, even with excess fuel. -/
theorem truncated (h : Digits ds) : varint fuel (continuations ds Bytes.empty) = none := by
  induction ds generalizing fuel with
  | nil => cases fuel <;> rfl
  | cons d ds ih =>
    cases fuel with
    | zero => rfl
    | succ k =>
      change varint _ (Bytes.cons (128+d) (continuations ds Bytes.empty)) = none
      rw [more_read (h d List.mem_cons_self), ih (fun x mem => h x (List.mem_cons_of_mem _ mem))]
      rfl

/-- A uint64 occupies at most ten octets. Anything after a tenth high bit
    is irrelevant, including an otherwise legal zero terminator. -/
theorem ten_continuations (h : Digits ds) (len : ds.length = 10) :
    (continuations ds tail).number = none := by
  unfold Bytes.number
  rw [read_digits h (by omega), len]
  rfl

/-- Bounds derived from the positional formula, not by running the reader. -/
theorem magnitude_bounds (h : Digits ds) (last : Nat) :
    128 ^ ds.length * last ≤ magnitude ds last ∧
    magnitude ds last < 128 ^ ds.length * (last+1) := by
  induction ds with
  | nil => simp [magnitude]
  | cons d ds ih =>
    have small := h d List.mem_cons_self
    obtain ⟨lower, upper⟩ := ih (fun x mem => h x (List.mem_cons_of_mem _ mem))
    rw [List.length_cons, Nat.pow_succ, Nat.mul_comm _ 128, Nat.mul_assoc, Nat.mul_assoc]
    change _ ≤ d + 128 * magnitude ds last ∧ d + 128 * magnitude ds last < _
    omega

def Encoded (b : Bytes) (n : Nat) (tail : Bytes) : Prop :=
  n < 18446744073709551616 ∧
  ∃ ds last, Digits ds ∧ last < 128 ∧ ds.length < 10 ∧
    b = continuations ds (Bytes.cons last tail) ∧ n = magnitude ds last

theorem Bytes.number_iff : b.number = some (n,tail) ↔ Encoded b n tail := by
  unfold Encoded number
  rw [← varint_iff]
  cases varint 10 b with
  | none => simp
  | some pair =>
    rcases pair with ⟨x,t⟩
    by_cases small : x < 18446744073709551616
    · simp [guard,small]
      intro h
      rw [← h]
      exact fun _ => small
    · constructor
      · simp [guard,small]
        intro bad
        cases bad
      · rintro ⟨bound,eq⟩
        cases eq
        contradiction

/-- A terminating tenth octet may contain only one data bit. -/
theorem tenth_octet (digits : Digits ds) (len : ds.length = 9) (last : Nat) (stop : last < 128) :
    (continuations ds (Bytes.cons last tail)).number =
      if last < 2 then some (magnitude ds last,tail) else none := by
  have bounds := magnitude_bounds digits last
  rw [len, show 128 ^ 9 = 9223372036854775808 by decide] at bounds
  have ok : magnitude ds last < 18446744073709551616 ↔ last < 2 := by omega
  have read : varint 10 (continuations ds (Bytes.cons last tail)) =
      some (magnitude ds last,tail) :=
    varint_iff.mpr ⟨ds,last,digits,stop,by omega,rfl,rfl⟩
  unfold Bytes.number
  rw [read]
  by_cases h : last < 2 <;> simp [guard,ok,h]

private def emit : Nat → Nat → Bytes → Bytes
  | 0, _, tail => tail
  | k+1, x, tail => if x < 128 then Bytes.cons x tail
    else Bytes.cons (128 + x % 128) (emit k (x / 128) tail)

private theorem read_emit (bound : n < 128 ^ (fuel+1)) :
    varint (fuel+1) (emit (fuel+1) n tail) = some (n,tail) := by
  induction fuel generalizing n with
  | zero =>
    have small : n < 128 := by simpa using bound
    rw [emit, ite_eq_left small, stop_read small]
  | succ k ih =>
    rw [emit]
    split
    · exact stop_read (by assumption)
    · have hi : n / 128 < 128 ^ (k+1) :=
        (Nat.div_lt_iff_lt_mul (by decide)).mpr (by rwa [Nat.pow_succ] at bound)
      rw [more_read (Nat.mod_lt n (by decide)), ih hi]
      simp [Nat.mod_add_div]

/-- A total writer for every unsigned 64-bit value, with an arbitrary suffix. -/
def encode64 (n : Fin 18446744073709551616) (tail : Bytes) : Bytes := emit 10 n.val tail

theorem number_roundtrip (x : Fin 18446744073709551616) :
    (encode64 x tail).number = some (x.val,tail) := by
  apply Bytes.number_iff.mpr
  refine ⟨x.isLt, varint_iff.mp (read_emit (fuel := 9) ?_)⟩
  exact Nat.lt_trans x.isLt (by decide)

/-- The storage width matters even when the most significant octets are zero. -/
def Bytes.Fits (b : Bytes) : Prop := b.value < 256 ^ b.size

def Bytes.append (a b : Bytes) : Bytes :=
  ⟨a.size + b.size, a.value + 256 ^ a.size * b.value⟩

theorem Bytes.fits_append {a : Bytes} (ha : a.Fits) (hb : b.Fits) : (a.append b).Fits := by
  unfold Fits at *
  simp only [append, Nat.pow_add]
  have bound := Nat.mul_le_mul_left (256 ^ a.size) hb
  rw [Nat.mul_succ] at bound
  omega

theorem Bytes.append_assoc (a b c : Bytes) :
    (a.append b).append c = a.append (b.append c) := by
  simp [append, Nat.add_assoc, Nat.mul_add, Nat.mul_assoc, Nat.pow_add]

theorem cons_append (x : Nat) :
    (Bytes.cons x b).append tail = Bytes.cons x (b.append tail) := by
  simp [Bytes.cons, Bytes.append, Nat.pow_succ, Nat.mul_add,
    Nat.add_assoc, Nat.add_comm, Nat.add_left_comm, Nat.mul_comm, Nat.mul_left_comm]

private theorem cons_fits (digit : d < 256) (h : b.Fits) : (Bytes.cons d b).Fits := by
  have fits : (⟨1,d⟩ : Bytes).Fits := digit
  simpa [Bytes.cons, Bytes.append, Nat.add_comm] using Bytes.fits_append fits h

private theorem byte_scale (k : Nat) : 1 <<< (8*k) = 256 ^ k := by
  rw [Nat.shiftLeft_eq, Nat.one_mul, Nat.pow_mul]

/-- Exact converse of slicing. The decoder cannot truncate a block,
    substitute a different length, or skip a byte at the split. -/
theorem Bytes.cut_iff {part : Bytes} :
    b.cut n = some (part,tail) ↔ part.size = n ∧ part.Fits ∧ b = part.append tail := by
  constructor
  · intro h
    obtain ⟨size, len, val⟩ := cut_exact h
    refine ⟨size, ?_, ?_⟩
    · unfold cut at h
      split at h
      · cases h
        rw [byte_scale] at *
        exact Nat.mod_lt _ (Nat.pow_pos (by decide))
      · contradiction
    · rw [byte_scale, ← size] at val
      rw [← size] at len
      rcases b with ⟨sz,bits⟩
      simp only [Bytes.append, Bytes.mk.injEq]
      exact ⟨len,val.symm⟩
  · rintro ⟨rfl, small, rfl⟩
    unfold Fits at small
    have pos : 0 < 256 ^ part.size := Nat.pow_pos (by decide)
    simp [cut, append, byte_scale, Nat.add_mul_mod_self_left, Nat.mod_eq_of_lt small,
      Nat.add_mul_div_left _ _ pos, Nat.div_eq_of_lt small]

theorem Encoded.size (h : Encoded b n tail) :
    tail.size < b.size ∧ b.size ≤ tail.size + 10 := by
  obtain ⟨_,ds,last,_,_,len,rfl,_⟩ := h
  have count (bs : List Nat) (suffix : Bytes) :
      (continuations bs suffix).size = bs.length + suffix.size := by
    induction bs with
    | nil => simp [continuations]
    | cons d ds ih =>
      change (Bytes.cons (128+d) (continuations ds suffix)).size = _
      simp [Bytes.cons, ih, Nat.add_right_comm]
  rw [count]
  simp only [Bytes.cons]
  omega

theorem Encoded.fits (h : Encoded b n tail) (ht : tail.Fits) : b.Fits := by
  obtain ⟨_,ds,last,digits,small,len,rfl,val⟩ := h
  clear len val
  induction ds with
  | nil => exact cons_fits (by omega : last < 256) ht
  | cons d ds ih =>
    have hd := digits d List.mem_cons_self
    apply cons_fits (by omega : 128+d < 256)
    exact ih (fun i mem => digits i (List.mem_cons_of_mem _ mem))

theorem Encoded.append (h : Encoded b n tail) (suffix : Bytes) :
    Encoded (b.append suffix) n (tail.append suffix) := by
  obtain ⟨lim,ds,last,digits,small,len,rfl,val⟩ := h
  refine ⟨lim,ds,last,digits,small,len,?_,val⟩
  clear val len digits
  induction ds with
  | nil => exact cons_append _
  | cons d ds ih =>
    simp only [continuations, List.foldr_cons] at ih ⊢
    rw [cons_append, ih]

/-- Independent body grammar for supported wire types. Length-delimited
    contents are not assumed to be messages. Groups are deliberately absent. -/
inductive Payload (tag : Nat) (body tail : Bytes) : Nat → Field → Prop where
  | uint {x : Nat} (v : Encoded body x tail) : Payload tag body tail 0 (.int tag x)
  | data {part : Bytes} (fit : part.Fits) (v : Encoded body part.size (part.append tail)) :
      Payload tag body tail 2 (.block tag part)
  | fixed64 {part : Bytes} (len : part.size = 8) (fit : part.Fits) (eq : body = part.append tail) :
      Payload tag body tail 1 (.fixed tag 8 part.value)
  | fixed32 {part : Bytes} (len : part.size = 4) (fit : part.Fits) (eq : body = part.append tail) :
      Payload tag body tail 5 (.fixed tag 4 part.value)

def Framed (b : Bytes) (field : Field) (tail : Bytes) : Prop :=
  ∃ key body, Encoded b key body ∧ (0 < key / 8 ∧ key / 8 < 536870912) ∧
    Payload (key / 8) body tail (key % 8) field

private theorem guarded {p : Prop} [Decidable p] {u : Unit} :
    (guard p : Option Unit) = some u ↔ p := by
  cases u
  by_cases h : p <;> simp [guard, h]

variable {f : Field}

theorem Bytes.field_iff : b.field = some (f,tail) ↔ Framed b f tail := by
  simp only [field, Option.bind_eq_bind, Option.bind_eq_some_iff, Option.pure_def,
    guarded, Bool.and_eq_true, decide_eq_true_eq, Prod.exists, exists_const, number_iff, Framed]
  refine exists_congr fun key => exists_congr fun body =>
    and_congr_right fun _ => and_congr_right fun _ => ?_
  generalize key % 8 = kind
  constructor
  · intro read
    split at read <;> try simp_all only [Option.bind_eq_some_iff, Option.some.injEq,
      Prod.mk.injEq, Prod.exists, number_iff, cut_iff, beq_iff_eq, ↓reduceIte]
    · rcases read with ⟨n,t,ok,rfl,rfl⟩
      exact .uint ok
    · rcases read with ⟨n,rest,ok,p,t,⟨len,fit,eq⟩,rfl,rfl⟩
      subst n rest
      exact .data fit ok
    · rcases read with ⟨p,t,⟨len,fit,eq⟩,rfl,rfl⟩
      exact .fixed64 len fit eq
    · rcases read with ⟨p,t,⟨len,fit,eq⟩,rfl,rfl⟩
      exact .fixed32 len fit eq
    · contradiction
  · intro desc
    cases desc with
    | uint v => simp [number_iff.mpr v]
    | data fit v =>
      have cut := (cut_iff (tail := tail)).mpr ⟨rfl,fit,rfl⟩
      simp [number_iff.mpr v, cut]
    | fixed64 len fit eq => simp [cut_iff.mpr ⟨len,fit,eq⟩]
    | fixed32 len fit eq => simp [cut_iff.mpr ⟨len,fit,eq⟩]

/-- A key plus its body consumes at least two bytes, even for an empty block. -/
theorem Framed.size (h : Framed b f tail) : tail.size + 2 ≤ b.size := by
  obtain ⟨key,body,header,_,sub⟩ := h
  have first := header.size.1
  generalize key % 8 = kind at sub ⊢
  cases sub with
  | uint v => have second := v.size.1; omega
  | data _ v =>
    have second := v.size.1
    simp only [Bytes.append] at second
    omega
  | fixed64 len _ eq | fixed32 len _ eq =>
    rw [eq] at first
    simp only [Bytes.append] at first
    omega

theorem Framed.fits (h : Framed b f tail) (ht : tail.Fits) : b.Fits := by
  obtain ⟨key,body,header,_,sub⟩ := h
  apply header.fits
  generalize key % 8 = kind at sub ⊢
  cases sub with
  | uint v => exact v.fits ht
  | data fit v => exact v.fits (Bytes.fits_append fit ht)
  | fixed64 _ fit eq | fixed32 _ fit eq => rw [eq]; exact Bytes.fits_append fit ht

theorem Framed.append (h : Framed b f tail) (suffix : Bytes) :
    Framed (b.append suffix) f (tail.append suffix) := by
  obtain ⟨key,body,header,tag,sub⟩ := h
  refine ⟨key,_,header.append suffix,tag,?_⟩
  generalize key % 8 = kind at sub ⊢
  cases sub with
  | uint v => exact .uint (v.append suffix)
  | data fit v => exact .data fit (by simpa only [Bytes.append_assoc] using v.append suffix)
  | fixed64 len fit eq => exact .fixed64 len fit (by rw [eq, Bytes.append_assoc])
  | fixed32 len fit eq => exact .fixed32 len fit (by rw [eq, Bytes.append_assoc])

/-- A complete wire message is a chain of disjoint field frames. Only an
    empty block is a legal endpoint, including when its declared size is zero. -/
inductive WirePacket : Bytes → Fields → Prop where
  | empty : WirePacket Bytes.empty []
  | step {input rest : Bytes} {field : Field} {more : Fields}
      (current : Framed input field rest) (later : WirePacket rest more) : WirePacket input (field :: more)

variable {fs gs : Fields}

theorem WirePacket.bounds (h : WirePacket b fs) : b.Fits ∧ 2 * fs.length ≤ b.size := by
  induction h with
  | empty => exact ⟨by unfold Bytes.Fits; decide,by decide⟩
  | step current _ ih =>
    refine ⟨current.fits ih.1, ?_⟩
    rw [List.length_cons]
    have used := current.size
    omega

private theorem message_cons :
    message (fuel+1) b = some (f :: fs) ↔
      ∃ rest, Framed b f rest ∧ message fuel rest = some fs := by
  rw [message]
  split
  · rename_i done
    obtain ⟨size,_⟩ : b.size = 0 ∧ b.value = 0 := by simpa [Bytes.done] using done
    constructor
    · intro impossible; cases impossible
    · rintro ⟨rest,first,_⟩
      have used := first.size
      omega
  · simp [Option.bind_eq_some_iff, Prod.exists, Bytes.field_iff]
    constructor
    · rintro ⟨_,rest,frame,more,rfl⟩; exact ⟨rest,frame,more⟩
    · rintro ⟨rest,frame,more⟩; exact ⟨_,rest,frame,more,rfl⟩

theorem message_iff :
    message fuel b = some fs ↔ WirePacket b fs ∧ fs.length ≤ fuel := by
  induction fs generalizing b fuel with
  | nil =>
    rw [message_empty]
    constructor
    · rintro rfl; exact ⟨.empty,Nat.zero_le _⟩
    · rintro ⟨p,_⟩; cases p; rfl
  | cons f fs ih =>
    cases fuel with
    | zero =>
      simp only [message]
      split <;> simp
    | succ k =>
      rw [message_cons, List.length_cons, Nat.succ_le_succ_iff]
      constructor
      · rintro ⟨rest,frame,more⟩
        obtain ⟨p,len⟩ := ih.mp more
        exact ⟨.step frame p,len⟩
      · rintro ⟨p,len⟩
        cases p with
        | step frame more => exact ⟨_,frame,ih.mpr ⟨more,len⟩⟩

/-- Full consumption, with no assumption that the caller supplied enough
    fuel or even that the natural number fits its declared byte count. -/
theorem Bytes.fields_iff : b.fields = some fs ↔ WirePacket b fs := by
  rw [fields, message_iff]
  exact ⟨And.left, fun h => ⟨h,by have bound := h.bounds.2; omega⟩⟩

theorem Bytes.single_iff : b.single = some f ↔ Framed b f Bytes.empty := by
  constructor
  · exact fun h => field_iff.mp (single_exact h)
  · intro h
    unfold single
    rw [field_iff.mpr h]
    rfl

theorem Bytes.fields_append (head : b.fields = some fs) (rest : tail.fields = some gs) :
    (b.append tail).fields = some (fs ++ gs) := by
  rw [fields_iff] at *
  induction head with
  | empty => simpa [append, empty] using rest
  | step frame _ ih => exact .step (frame.append tail) ih

/-- Reassembling singly checked field blocks preserves every occurrence
    in order, including repeated tags and unknown (supported) fields. -/
theorem Bytes.join_singles {blocks : List Bytes} (h : blocks.mapM Bytes.single = some fs) :
    (blocks.foldr Bytes.append Bytes.empty).fields = some fs ∧ fs.length = blocks.length := by
  induction blocks generalizing fs with
  | nil =>
    simp at h
    subst fs
    exact ⟨fields_iff.mpr .empty,rfl⟩
  | cons head blocks ih =>
    simp only [List.mapM_cons, Option.bind_eq_bind, Option.bind_eq_some_iff,
      Option.pure_def, Option.some.injEq] at h
    obtain ⟨f,one,more,rest,rfl⟩ := h
    obtain ⟨later,len⟩ := ih rest
    have first : head.fields = some [f] := fields_iff.mpr (.step (single_iff.mp one) .empty)
    exact ⟨fields_append first later, by simp [len]⟩

/-- A decoded file has exactly one wire field per supplied field block.
    Flattening the checked image consumes all and only these blocks. This
    concerns the image, not a claim about omitted bytes of a source file. -/
theorem FileBlock.decode_fields {block : FileBlock} {roots : List String} {file : File}
    (read : block.decode roots = some file) :
    (block.fields.foldr Bytes.append Bytes.empty).fields = some file.fields ∧
      file.fields.length = block.fields.length := by
  simp only [decode, Option.bind_eq_bind, Option.bind_eq_some_iff,
    Option.pure_def, Option.some.injEq] at read
  obtain ⟨fields,h,_,_,_,_,_,_,_,_,_,_,_,_,rfl⟩ := read
  exact Bytes.join_singles h

/- Small independent wire fixtures. Hex literals are little-endian values,
   so the rightmost octet is always the first one consumed. -/
section

example : (⟨3,0xff02ac⟩ : Bytes).number = some (300,⟨1,0xff⟩) := by decide +kernel
example : (⟨2,0x0080⟩ : Bytes).number = some (0,Bytes.empty) := by decide +kernel
example : (⟨10,0x01ffffffffffffffffff⟩ : Bytes).number =
    some (18446744073709551615,Bytes.empty) := by decide +kernel
example : varint 10 ⟨10,0x02808080808080808080⟩ =
    some (18446744073709551616,Bytes.empty) := by decide +kernel
example : (⟨10,0x02808080808080808080⟩ : Bytes).number = none := by decide +kernel
example : (⟨11,0x0080808080808080808080⟩ : Bytes).number = none := by decide +kernel
example : (⟨1,0x80⟩ : Bytes).number = none := by decide +kernel

example : (⟨5,0x000802ac08⟩ : Bytes).fields =
    some [.int 1 300, .int 1 0] := by decide +kernel
example : (⟨5,0x123456781d⟩ : Bytes).single = some (.fixed 3 4 0x12345678) := by decide +kernel
example : (⟨9,0x001122334455667721⟩ : Bytes).single =
    some (.fixed 4 8 0x0011223344556677) := by decide +kernel
example : (⟨4,0x00410212⟩ : Bytes).single = some (.block 2 ⟨2,0x41⟩) := by decide +kernel
example : (⟨3,0x410212⟩ : Bytes).fields = none := by decide +kernel
example : (⟨2,0x010008⟩ : Bytes).fields = none := by decide +kernel
example : (⟨3,0x800108⟩ : Bytes).fields = none := by decide +kernel
example : (⟨2,0x0000⟩ : Bytes).single = none := by decide +kernel

end

end SfCore.Protobuf
