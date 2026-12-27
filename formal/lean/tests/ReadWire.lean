import SfCore.ReadWire

/-! Run with `lake env lean tests/ReadWire.lean`. Small wire records taken
    from the dynamicpb → Protobuf-ES exercise in TestGeneratedTypeScript. -/
namespace ReadWireTest
open SfCore

private def field (kind : Nat) (n := 1) : Wire.Field :=
  ⟨n, "item", "item", kind, 1, "", none, false, none, none⟩

private def entry : Wire.Message :=
  ⟨"M.Entry", "x.proto", true, [],
    [{field 9 with name := "key"}, {field 4 2 with name := "value"}]⟩

-- The challenge contains one unknown tag (536870911 = 321). Merge must
-- retain both copies even when the message has no declared fields.
private def marker : List UInt8 := [248, 255, 255, 255, 15, 193, 2]
private def test (fields : List Wire.Field) (input output : List UInt8)
    (groups : List String := []) (values : List (String × Int) := []) : Bool :=
  let m : Wire.Message := ⟨"M", "x.proto", false, groups, fields⟩
  let enums : List Wire.Enum := if values.isEmpty then [] else [⟨"State", "x.proto", values⟩]
  let s : Wire.Schema := ⟨[("x.proto","proto3",0)], [m,entry], enums⟩
  (ReadWire.checkMessage s m ⟨(input ++ marker).toArray⟩ ⟨(output ++ marker ++ marker).toArray⟩).isOk

#guard (ReadWire.check "{}" [] ⟨[],[],[]⟩).isOk
#guard test [] [] []
#guard !(test [] marker [])
#guard !(test [] [] marker)

-- A copied shadow, first-value-wins, or a conversion through JS Number
-- cannot represent the challenge's final uint64 (2^53 + 1) faithfully.
private def wide : List UInt8 := [8,129,128,128,128,128,128,128,16]
private def scalar := test [field 4] ([8,0] ++ wide)
#guard scalar wide
#guard !(scalar ([8,0] ++ wide))
#guard !(scalar [8,0])
#guard !(scalar (wide.set 1 128))
#guard !(test [field 4] [] [])

-- Presence and the selected oneof case matter, including explicit zero.
private def chosen := {field 5 with groupIndex := some 0}
private def optionalField := {chosen with proto3Optional := true}
private def choices := [chosen, {field 5 2 with groupIndex := some 0}]
#guard test [optionalField] [8,0,8,0] [8,0] ["_item"]
#guard !(test [optionalField] [8,0,8,0] [] ["_item"])
#guard !(test [optionalField] [] [] ["_item"])
#guard test choices [8,0,8,7] [8,7] ["value"]
#guard !(test choices [8,0,8,7] [16,7] ["value"])
#guard !(test choices [8,0,8,7,16,0,16,7] [8,7,16,7] ["value"])

-- Two string→uint64 entries. Permit either order but require distinct
-- keys and preserve each value, including the default entry ("", 0).
private def mapField := [{field 11 with typeName := ".M.Entry", cardinality := 3}]
private def a : List UInt8 := [10,4,10,0,16,0]
private def b : List UInt8 := [10,15,10,2,115,102,16,255,255,255,255,255,255,255,255,255,1]
#guard test mapField (a ++ b) (b ++ a)
#guard !(test mapField (a ++ b) (a ++ a))
#guard !(test mapField (a ++ b) (b ++ a.set 5 1))
#guard !(test mapField (a ++ b) b)
#guard !(test mapField b b)

-- [-1.25f, 0f] in packed and expanded encodings. Preserve the exact
-- float bits and list order across the merge, regardless of packing.
private def floats := [{field 2 with cardinality := 3}]
private def pair : List UInt8 := [0,0,160,191,0,0,0,0]
private def unpacked : List UInt8 := [13,0,0,160,191,13,0,0,0,0]
private def checkList := test floats ([10,8] ++ pair)
#guard checkList ([10,16] ++ pair ++ pair)
#guard checkList (unpacked ++ unpacked)
#guard !(checkList (unpacked ++ unpacked.set 3 161))
#guard !(checkList ([10,16] ++ pair.rotateLeft 4 ++ pair))
#guard !(checkList ([10,7] ++ pair.tail ++ unpacked))
#guard !(checkList unpacked)

-- Even a pair of mutually consistent reports must exercise the schema.
private def inbox (fields : List Wire.Field) : Wire.Schema :=
  ⟨[("x.proto","proto3",0)], [⟨"M","x.proto",false,[],fields⟩], []⟩
private def raw := r#"{"M":"+P///w/BAg=="}"#
private def doubled := [("M", "+P///w/BAvj///8PwQI=")]
#guard (ReadWire.check raw doubled (inbox [])).isOk
#guard !(ReadWire.check raw doubled (inbox [field 4])).isOk
#guard !(ReadWire.check "{}" [] (inbox [])).isOk
#guard !(ReadWire.check raw [] (inbox [])).isOk
#guard !(ReadWire.check raw [("M","+P///w/BAg==")] (inbox [])).isOk
#guard !(test [field 4] [8,0,8,0] [8,0])
#guard !(test [field 4] [8,0,8,1] [8,1])
#guard !(test [field 9] [10,0,10,0] [10,0])

-- Dropping the non-default value on both sides used to pass. A single
-- element repeated twice also fails to demonstrate list order.
private def numbers := [{field 5 with cardinality := 3}]
#guard test numbers [8,7,8,0] [8,7,8,0,8,7,8,0]
#guard !(test numbers [8,7] [8,7,8,7])
#guard !(test numbers [8,0,8,0] [8,0,8,0,8,0,8,0])
#guard !(test numbers [8,7,8,7] [8,7,8,7,8,7,8,7])
private def flat := a ++ [10,6,10,2,115,102,16,0]
#guard !(test mapField flat flat)

-- A trailing alias must not suppress an implicit enum sample. An open enum
-- with only the default value still exercises numeric-value preservation.
private def state := [{field 14 with typeName := ".State"}]
private def aliases : List (String × Int) := [("A",0), ("B",1), ("C",0)]
#guard test state [8,1,8,1] [8,1] [] aliases
#guard !(test state [] [] [] aliases)
#guard !(test state [8,0,8,0] [8,0] [] aliases)
#guard test state [8,1,8,1] [8,1] [] [("A",0)]

end ReadWireTest
