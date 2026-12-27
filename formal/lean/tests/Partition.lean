import SfCore.ProtoSource

/-! The split is untrusted. Every failure below is a kernel check. -/
namespace PartitionTests
open SfCore.Protobuf Partition

private def a : Cut := ⟨[8,172,2], []⟩
private def b : Cut := ⟨[18,3,97,0,0], [97,0,0]⟩
private def c : Cut := ⟨[8,0], []⟩
private def input := a.octets ++ b.octets ++ c.octets

example : (check input [a,b,c]).map (List.map Row.field) =
    some [.int 1 300,.block 2 ⟨3,97⟩,.int 1 0] := by decide +kernel
example : ((check input [a,b,c]).bind fun rows =>
    (select rows (·.tag == 1)).mapM Bytes.single) = some [.int 1 300,.int 1 0] := by decide +kernel
example : (check [] []).isSome = true := by decide +kernel
example : (check input []).isSome = false := by decide +kernel
example : (check input [a,c]).isSome = false := by decide +kernel
example : (check input [a,b,b,c]).isSome = false := by decide +kernel
example : (check input [c,b,a]).isSome = false := by decide +kernel
example : (check input [a,{ b with payload := [97] },c]).isSome = false := by decide +kernel
example : (check input [a,{ b with payload := [0,97,0] },c]).isSome = false := by decide +kernel
example : (check input [a,⟨b.octets ++ c.octets,b.payload⟩]).isSome = false := by decide +kernel
example : (check input [⟨[8,172],[]⟩,⟨[2],[]⟩,b,c]).isSome = false := by decide +kernel
example : (check [18,3,97] [⟨[18,3,97],[97]⟩]).isSome = false := by decide +kernel
example : (check [8,128] [⟨[8,128],[]⟩]).isSome = false := by decide +kernel
example : (check [11,12] [⟨[11,12],[]⟩]).isSome = false := by decide +kernel
example : (check [0,0] [⟨[0,0],[]⟩]).isSome = false := by decide +kernel
example : (check [10,0,0] [⟨[10,0,0],[]⟩]).isSome = false := by decide +kernel
example : Bytes.ofOctets [0,0] ≠ Bytes.ofOctets [0] := by decide +kernel

-- An overlong but valid length and zero suffix survive the packed boundary.
private def multi := [10,128,1] ++ List.replicate 128 (0 : UInt8)
example : (check multi [⟨multi,List.replicate 128 0⟩]).isSome = true := by decide +kernel
example : Bytes.pack 24 multi = Bytes.ofOctets multi := by decide +kernel
example : (check [10,129,0,0] [⟨[10,129,0,0],[0]⟩]).isSome = true := by decide +kernel

-- A whole FDS contains repeated file messages. A read cannot change the
-- selected root, drop a duplicate file, or silently ignore extra fields.
private def file : List UInt8 := [10,3,10,1,97]
private def names (xs : List UInt8) (roots : List String) :=
  (originalFiles (Bytes.ofOctets xs) roots).map (List.map File.name)

example : names file ["a"] = some ["a"] := by decide +kernel
example : names file ["b"] = none := by decide +kernel
example : names (file ++ file) ["a"] = none := by decide +kernel
example : names (file ++ [18,0]) ["a"] = none := by decide +kernel
example : names (file ++ [10]) ["a"] = none := by decide +kernel
example : names file ["a","a"] = none := by decide +kernel

end PartitionTests
