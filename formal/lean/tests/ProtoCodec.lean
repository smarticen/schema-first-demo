import SfCore.ProtoCodec

/-! Run with `lake env lean tests/ProtoCodec.lean`.
    Wire vectors use the output of Go's protowire.AppendTag and Append*
    primitives. Lean stores the first octet at the low end of the numeral. -/
namespace ProtoCodecTest
open SfCore.Protobuf ValidPacket

private def mixed : ValidPacket := ⟨[
  .int 1 300, .fixed 4 8 0x0011223344556677, .block 2 ⟨3,0x41⟩,
  .fixed 3 4 0x12345678, .int 1 0, .block 2 Bytes.empty], by decide +kernel⟩

private def mixedBytes : Bytes := ⟨26,0x00120008123456781d000041031200112233445566772102ac08⟩

private def limits : ValidPacket := ⟨[
  .int 536870911 0xffffffffffffffff, .fixed 536870911 4 0xffffffff,
  .fixed 536870911 8 0xffffffffffffffff], by decide +kernel⟩

private def limitBytes : Bytes :=
  ⟨37,0xffffffffffffffff0ffffffff9ffffffff0ffffffffd01ffffffffffffffffff0ffffffff8⟩

example : encode mixed = mixedBytes := by decide +kernel
example : decode mixedBytes = some mixed := by decide +kernel
example : encode limits = limitBytes := by decide +kernel
example : decode limitBytes = some limits := by decide +kernel
example : decode Bytes.empty = some ⟨[], by decide⟩ := by decide +kernel

-- A non-minimal varint is readable. Re-encoding need only preserve its value.
example : (decode ⟨3,0x008008⟩).map encode = some ⟨2,0x0008⟩ := by decide +kernel

example : readPrefix 6 (mixedBytes.append ⟨1,0x80⟩) = some (mixed.val, ⟨1,0x80⟩) := by decide +kernel
example : decode (mixedBytes.append ⟨1,0x80⟩) = none := by decide +kernel
example : (decode (mixedBytes.append limitBytes)).map Subtype.val =
    some (mixed.val ++ limits.val) := by decide +kernel

example : ¬Fields.Valid [.int 0 1] := by decide +kernel
example : ¬Fields.Valid [.int 536870912 1] := by decide +kernel
example : ¬Fields.Valid [.int 1 18446744073709551616] := by decide +kernel
example : ¬Fields.Valid [.fixed 1 4 4294967296] := by decide +kernel
example : ¬Fields.Valid [.fixed 1 5 0] := by decide +kernel
example : ¬Fields.Valid [.block 1 ⟨1,256⟩] := by decide +kernel

-- Zero key, groups, unknown kind, truncated fixed, short block and stray bits.
example : decode ⟨2,0x0000⟩ = none := by decide +kernel
example : decode ⟨2,0x0c0b⟩ = none := by decide +kernel
example : decode ⟨1,0x0e⟩ = none := by decide +kernel
example : decode ⟨2,0x8008⟩ = none := by decide +kernel
example : decode ⟨2,0x8012⟩ = none := by decide +kernel
example : decode ⟨11,0x02ffffffffffffffffff08⟩ = none := by decide +kernel
example : decode ⟨4,0x1234560d⟩ = none := by decide +kernel
example : decode ⟨3,0x410212⟩ = none := by decide +kernel
example : decode ⟨2,0x010008⟩ = none := by decide +kernel

example (m : ValidPacket) : (backend .typescript).codec.decode ((backend .go).codec.encode m)
    = some m := roundtrip m
example : codec.input (some ⟨1,0x80⟩) = none := by decide +kernel
example : codec.input none = some none := by decide +kernel

end ProtoCodecTest
