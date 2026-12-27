import SfCore.ProtoProofs
import SfCore.CodegenSoundness

/-!
# A concrete codec for ordered Protobuf fields

The message domain uses numerical bounds only. It retains tag order, repeated
occurrences, unknown fields and the exact width of length-delimited payloads.
Tags are checked at the wire level. Schema reservations, group wire types
and the interpretation of a payload as a typed message are outside this model.
-/
namespace SfCore.Protobuf

def Field.Valid (f : Field) : Prop :=
  0 < f.tag ∧ f.tag < 536870912 ∧
  match f with
  | .int _ n => n < 18446744073709551616
  | .block _ p => p.size < 18446744073709551616 ∧ p.Fits
  | .fixed _ w n => (w = 8 ∨ w = 4) ∧ n < 256 ^ w

instance (f : Field) : Decidable f.Valid := by
  cases f <;> simp [Field.Valid, Field.tag, Bytes.Fits] <;> infer_instance

abbrev Fields.Valid (fs : Fields) : Prop := ∀ f ∈ fs, f.Valid

abbrev ValidPacket := { fs : Fields // fs.Valid }

variable {b tail : Bytes} {f : Field} {fs : Fields}

theorem Framed.valid (frame : Framed b f tail) : f.Valid := by
  obtain ⟨key,body,_,tag,payload⟩ := frame
  generalize key % 8 = code at payload
  cases payload with
  | uint enc => exact ⟨tag.1,tag.2,enc.1⟩
  | data fits enc => exact ⟨tag.1,tag.2,enc.1,fits⟩
  | fixed64 len fits _ =>
    exact ⟨tag.1,tag.2,Or.inl rfl,by simpa only [Bytes.Fits, len] using fits⟩
  | fixed32 len fits _ =>
    exact ⟨tag.1,tag.2,Or.inr rfl,by simpa only [Bytes.Fits, len] using fits⟩

theorem WirePacket.valid (p : WirePacket b fs) : fs.Valid := by
  induction p with
  | empty => simp [Fields.Valid]
  | step h _ ih => exact List.forall_mem_cons.mpr ⟨h.valid, ih⟩

namespace ValidPacket

private def key (tag : Nat) (bound : tag < 536870912) (kind : Fin 8) (body : Bytes) : Bytes :=
  encode64 ⟨8 * tag + kind.val, by omega⟩ body

private theorem frame {tag : Nat} (pos : 0 < tag) (bound : tag < 536870912)
    (kind : Fin 8) {body : Bytes} (p : Payload tag body tail kind.val f) :
    Framed (key tag bound kind body) f tail := by
  have quot : (8 * tag + kind.val) / 8 = tag := by omega
  have rem : (8 * tag + kind.val) % 8 = kind.val := by omega
  refine ⟨8 * tag + kind.val, body, Bytes.number_iff.mp (number_roundtrip _), ?_, ?_⟩
  · rw [quot]
    exact ⟨pos, bound⟩
  · rwa [quot, rem]

/-- Emit the key and payload directly in front of the remaining bytes.
    Fixed-width values and opaque blocks keep their high zero bytes. -/
def write : (f : Field) → f.Valid → Bytes → Bytes
  | .int tag n, h, rest => key tag h.2.1 0 (encode64 ⟨n, h.2.2⟩ rest)
  | .block tag p, h, rest => key tag h.2.1 2 (encode64 ⟨p.size, h.2.2.1⟩ (p.append rest))
  | .fixed tag w n, h, rest =>
    key tag h.2.1 (if w = 8 then 1 else 5) ((⟨w,n⟩ : Bytes).append rest)

theorem write_framed (h : f.Valid) (suffix : Bytes) : Framed (write f h suffix) f suffix := by
  cases f with
  | int tag n =>
    exact frame h.1 h.2.1 0 (.uint (Bytes.number_iff.mp (number_roundtrip _)))
  | block tag p =>
    exact frame h.1 h.2.1 2 (.data h.2.2.2 (Bytes.number_iff.mp (number_roundtrip _)))
  | fixed tag w n =>
    rcases h.2.2.1 with rfl | rfl
    · exact frame h.1 h.2.1 1 (.fixed64 (part := ⟨8,n⟩) rfl h.2.2.2 rfl)
    · exact frame h.1 h.2.1 5 (.fixed32 (part := ⟨4,n⟩) rfl h.2.2.2 rfl)

private def writeAll : (xs : Fields) → xs.Valid → Bytes
  | [], _ => Bytes.empty
  | f :: xs, h => write f (h _ List.mem_cons_self)
      (writeAll xs (fun x mem => h x (List.mem_cons_of_mem _ mem)))

def encode (p : ValidPacket) : Bytes := writeAll p.val p.property

private theorem writeAll_packet (xs : Fields) (h : xs.Valid) : WirePacket (writeAll xs h) xs := by
  induction xs with
  | nil => exact .empty
  | cons x xs ih => exact .step (write_framed _ _) (ih _)

theorem encoded (p : ValidPacket) : WirePacket (encode p) p.val :=
  writeAll_packet _ p.property

/-- Use the existing executable parser. Its soundness supplies the proof
    that the returned fields obey the bounds, with no extra runtime search. -/
def decode (wire : Bytes) : Option ValidPacket :=
  match h : wire.fields with
  | none => none
  | some fields => some ⟨fields, (Bytes.fields_iff.mp h).valid⟩

theorem decode_iff {p : ValidPacket} : decode b = some p ↔ WirePacket b p.val := by
  rw [← Bytes.fields_iff]
  unfold decode
  split <;> simp_all [Subtype.ext_iff]

theorem reject_iff : decode b = none ↔ ¬∃ fields, WirePacket b fields := by
  constructor
  · intro bad
    rintro ⟨fields, packet⟩
    have ok := (decode_iff (p := ⟨fields,packet.valid⟩)).mpr packet
    rw [bad] at ok
    contradiction
  · intro bad
    cases read : decode b with
    | none => rfl
    | some p => exact False.elim (bad ⟨p.val,decode_iff.mp read⟩)

theorem roundtrip (p : ValidPacket) : decode (encode p) = some p :=
  decode_iff.mpr (encoded p)

theorem encode_injective {p q : ValidPacket} (h : encode p = encode q) : p = q := by
  have eq := congrArg decode h
  rwa [roundtrip, roundtrip, Option.some.injEq] at eq

/-- The bounds describe exactly the field lists that can appear on the wire. -/
theorem valid_iff : fs.Valid ↔ ∃ wire : Bytes, wire.fields = some fs :=
  ⟨fun h => ⟨_, Bytes.fields_iff.mpr (encoded ⟨fs,h⟩)⟩,
    fun ⟨_,ok⟩ => (Bytes.fields_iff.mp ok).valid⟩

/-- Consume a specified number of frames without interpreting the suffix. -/
def readPrefix : Nat → Bytes → Option (Fields × Bytes)
  | 0, wire => some ([],wire)
  | n+1, wire => do
    let (first, rest) ← wire.field
    let (others, suffix) ← readPrefix n rest
    return (first :: others, suffix)

theorem prefix_preserved (packet : WirePacket b fs) (suffix : Bytes) :
    readPrefix fs.length (b.append suffix) = some (fs, suffix) := by
  induction packet with
  | empty => simp [Bytes.append, Bytes.empty, readPrefix]
  | step current _ ih => simp [readPrefix, Bytes.field_iff.mpr (current.append suffix), ih]

theorem roundtrip_suffix (p : ValidPacket) (suffix : Bytes) :
    readPrefix p.val.length ((encode p).append suffix) = some (p.val,suffix) :=
  prefix_preserved (encoded p) suffix

private theorem uncons {more : Fields} (frame : Framed b f tail) :
    WirePacket b more ↔ ∃ rest, more = f :: rest ∧ WirePacket tail rest := by
  constructor
  · intro p
    cases p with
    | empty =>
      have impossible := frame.size
      simp [Bytes.empty] at impossible
    | step current later =>
      have eq := Option.some.inj ((Bytes.field_iff.mpr frame).symm.trans (Bytes.field_iff.mpr current))
      cases eq
      exact ⟨_, rfl, later⟩
  · rintro ⟨xs, rfl, h⟩
    exact .step frame h

/-- Parsing the entire concatenation requires a well-formed suffix.
    Each complete trailing field becomes another occurrence. -/
theorem append_iff {more : Fields} (packet : WirePacket b fs) :
    WirePacket (b.append tail) more ↔
      ∃ rest, WirePacket tail rest ∧ more = fs ++ rest := by
  induction packet generalizing more with
  | empty => simp [Bytes.append, Bytes.empty]
  | step current _ ih =>
    rw [uncons (current.append tail)]
    constructor
    · rintro ⟨xs, rfl, later⟩
      obtain ⟨rest,h,rfl⟩ := ih.mp later
      exact ⟨rest,h,rfl⟩
    · rintro ⟨rest,h,rfl⟩
      exact ⟨_, rfl, ih.mpr ⟨rest,h,rfl⟩⟩

theorem reject_suffix_iff (p : ValidPacket) (suffix : Bytes) :
    decode ((encode p).append suffix) = none ↔ decode suffix = none := by
  simp only [reject_iff, append_iff (encoded p)]
  constructor
  · rintro bad ⟨xs,h⟩
    exact bad ⟨_,xs,h,rfl⟩
  · rintro bad ⟨_,xs,h,_⟩
    exact bad ⟨xs,h⟩

theorem decode_append (p : ValidPacket) (suffix : Bytes) :
    (decode ((encode p).append suffix)).map Subtype.val =
    (decode suffix).map (fun q => p.val ++ q.val) := by
  cases e : decode suffix with
  | none =>
    rw [(reject_suffix_iff p suffix).mpr e]
    rfl
  | some q =>
    have ok : WirePacket ((encode p).append suffix) (p.val ++ q.val) :=
      (append_iff (encoded p)).mpr ⟨q.val, decode_iff.mp e, rfl⟩
    rw [(decode_iff (p := ⟨_,ok.valid⟩)).mpr ok]
    rfl

theorem reject_storage (bad : ¬b.Fits) : decode b = none :=
  reject_iff.mpr fun ⟨_,packet⟩ => bad packet.bounds.1

theorem reject_incomplete_key (present : b ≠ Bytes.empty) (missing : b.number = none) :
    decode b = none := by
  apply reject_iff.mpr
  rintro ⟨_,packet⟩
  cases packet with
  | empty => exact present rfl
  | step frame _ =>
    obtain ⟨_,_,header,_⟩ := frame
    rw [Bytes.number_iff.mpr header] at missing
    contradiction

private theorem first_payload {n : Nat} {body : Bytes} (header : b.number = some (n,body))
    (ok : WirePacket b fs) :
    (0 < n / 8 ∧ n / 8 < 536870912) ∧ ∃ rest x, Payload (n/8) body rest (n%8) x := by
  cases ok with
  | empty => cases header
  | step frame _ =>
    obtain ⟨key,chunk,h,range,p⟩ := frame
    have eq := Option.some.inj (header.symm.trans (Bytes.number_iff.mpr h))
    cases eq
    exact ⟨range,_,_,p⟩

/-- A zero or oversized tag, group marker or unknown wire kind rejects
    the entire input, regardless of how much data follows the key. -/
theorem reject_key {n : Nat} {body : Bytes} (header : b.number = some (n,body))
    (bad : ¬(0 < n / 8 ∧ n / 8 < 536870912 ∧ n % 8 ∈ [0,1,2,5])) :
    decode b = none := by
  apply reject_iff.mpr
  rintro ⟨_,packet⟩
  obtain ⟨range,rest,x,p⟩ := first_payload header packet
  apply bad
  refine ⟨range.1,range.2,?_⟩
  generalize n % 8 = k at p ⊢
  cases p <;> decide

/-- Both integer values and block lengths require a complete uint64 varint. -/
theorem reject_bad_varint {key : Nat} {body : Bytes} (header : b.number = some (key,body))
    (kind : key % 8 = 0 ∨ key % 8 = 2) (bad : body.number = none) : decode b = none := by
  apply reject_iff.mpr
  rintro ⟨_,packet⟩
  obtain ⟨_,rest,x,p⟩ := first_payload header packet
  generalize key % 8 = k at p kind
  cases p with
  | fixed32 _ _ _ | fixed64 _ _ _ => omega
  | uint enc | data _ enc =>
    rw [Bytes.number_iff.mpr enc] at bad
    contradiction

theorem reject_short_block {key length : Nat} {body data : Bytes}
    (header : b.number = some (key,body)) (kind : key % 8 = 2)
    (size : body.number = some (length,data)) (truncated : data.size < length) :
    decode b = none := by
  apply reject_iff.mpr
  rintro ⟨_,packet⟩
  obtain ⟨_,rest,x,p⟩ := first_payload header packet
  rw [kind] at p
  cases p with
  | data _ v =>
    have eq := Option.some.inj (size.symm.trans (Bytes.number_iff.mpr v))
    obtain ⟨rfl, rfl⟩ := Prod.mk.inj eq
    simp only [Bytes.append] at truncated
    omega

theorem reject_short_fixed {key : Nat} {body : Bytes} (header : b.number = some (key,body))
    (short : key % 8 = 1 ∧ body.size < 8 ∨ key % 8 = 5 ∧ body.size < 4) :
    decode b = none := by
  apply reject_iff.mpr
  rintro ⟨_,packet⟩
  obtain ⟨_,rest,x,p⟩ := first_payload header packet
  generalize key % 8 = k at p short
  cases p with
  | uint _ | data _ _ => omega
  | fixed32 len _ h | fixed64 len _ h =>
    rw [h] at short
    simp only [Bytes.append] at short
    omega

/-- The proof above supplies the roundtrip field constructively. -/
def codec : ProtoCodec ValidPacket Bytes := ⟨encode, decode, roundtrip⟩

/-- Instantiates the logical wrapper for each language label. All labels
    use this one wire model. Conformance of deployed runtimes is separate. -/
def backend (lang : TargetLang) : LangBackend ValidPacket Bytes lang := ⟨codec⟩

theorem exchange_iff {S : Type} (server client : TargetLang) (spec : CellSpec S ValidPacket)
    (s : S) (input : Option ValidPacket) (s' : S) (out : List (PortId × ValidPacket)) :
    (backend server).exchange (backend client).codec spec s input s' out ↔
      spec.step s input s' out :=
  LangBackend.exchange_iff _ _ codec.compatible_self spec s input s' out

theorem no_invalid_step {S : Type} (lang : TargetLang) (spec : CellSpec S ValidPacket)
    (s s' : S) (out : List (PortId × Bytes)) (malformed : ¬∃ fields, WirePacket b fields) :
    ¬(backend lang).wrapStep spec s (some b) s' out :=
  LangBackend.reject_invalid _ spec s s' b out (reject_iff.mpr malformed)

/-- For architectures carrying valid ordered fields, compatibility is
    discharged by the concrete writer and reader for every deployment. -/
theorem semantic_preservation {N : Type} [DecidableEq N] {S : N → Type}
    (a : Arch N S ValidPacket) (langOf : N → TargetLang) :
    Bisimilar (archLTS a) (archLTS (compilePolyglot a langOf codec backend)) :=
  polyglot_semantic_preservation a langOf codec backend (fun _ => codec.compatible_self)

end ValidPacket
end SfCore.Protobuf
