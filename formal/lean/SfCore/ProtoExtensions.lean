import SfCore.ProtoSource

/-!
# Interpreting the option namespace

A global extension registry and a second reader using the same numeric
constants can both mistake an unrelated extension for a policy. Require
the declared name, extendee, cardinality and payload type together.
-/
namespace SfCore.Protobuf

structure Slot where
  name : String
  owner : String
  tag : Nat
  label : Nat
  kind : Nat
  typeName : String
  deriving DecidableEq

def slots : List Slot := [
  ⟨"sf.v1.service", ".google.protobuf.ServiceOptions", 50001, 1, 11, ".sf.v1.ServiceOptions"⟩,
  ⟨"sf.v1.method", ".google.protobuf.MethodOptions", 50002, 1, 11, ".sf.v1.MethodOptions"⟩,
  ⟨"sf.v1.field", ".google.protobuf.FieldOptions", 50003, 1, 11, ".sf.v1.FieldOptions"⟩,
  ⟨"sf.v1.error", ".google.protobuf.EnumValueOptions", 50004, 1, 11, ".sf.v1.ErrorOptions"⟩,
  ⟨"sf.arch.v2.cell", ".google.protobuf.ServiceOptions", 51001, 1, 11, ".sf.arch.v2.CellOptions"⟩,
  ⟨"sf.arch.v2.port", ".google.protobuf.MethodOptions", 51002, 1, 11, ".sf.arch.v2.PortOptions"⟩,
  ⟨"sf.arch.v2.file_arch", ".google.protobuf.FileOptions", 51003, 1, 11, ".sf.arch.v2.FileArchOptions"⟩,
  ⟨"sf.arch.v2.type_contract", ".google.protobuf.MessageOptions", 51004, 1, 11, ".sf.arch.v2.TypeContractOptions"⟩,
  ⟨"sf.arch.v2.field_contract", ".google.protobuf.FieldOptions", 51005, 1, 11, ".sf.arch.v2.FieldContractOptions"⟩,
  ⟨"sf.arch.v2.error_contract", ".google.protobuf.EnumValueOptions", 51006, 1, 11, ".sf.arch.v2.ErrorContractOptions"⟩,
  ⟨"errors.default_code", ".google.protobuf.EnumOptions", 1108, 1, 5, ""⟩,
  ⟨"errors.code", ".google.protobuf.EnumValueOptions", 1109, 1, 5, ""⟩,
  ⟨"google.api.http", ".google.protobuf.MethodOptions", 72295728, 1, 11, ".google.api.HttpRule"⟩,
  ⟨"google.api.field_behavior", ".google.protobuf.FieldOptions", 1052, 3, 14, ".google.api.FieldBehavior"⟩,
  ⟨"buf.validate.message", ".google.protobuf.MessageOptions", 1159, 1, 11, ".buf.validate.MessageRules"⟩,
  ⟨"buf.validate.oneof", ".google.protobuf.OneofOptions", 1159, 1, 11, ".buf.validate.OneofRules"⟩,
  ⟨"buf.validate.field", ".google.protobuf.FieldOptions", 1159, 1, 11, ".buf.validate.FieldRules"⟩,
  ⟨"buf.validate.predefined", ".google.protobuf.FieldOptions", 1160, 1, 11, ".buf.validate.PredefinedRules"⟩]

def Slot.ofField (parent : String) (r : Fields) : Option Slot := do
  return ⟨qualify parent (← r.str 1), ← r.str 2, ← r.num 3, ← r.num 4 1, ← r.num 5 1, ← r.str 6⟩

def Slot.compatible (d : Slot) : Bool :=
  slots.all fun k =>
    if k.tag == d.tag && k.owner == d.owner || k.name == d.name then decide (k = d) else true

theorem Slot.identical {k d : Slot} (canonical : k ∈ slots) (checked : d.compatible = true)
    (conflict : (k.tag = d.tag ∧ k.owner = d.owner) ∨ k.name = d.name) : k = d := by
  have ok := List.all_eq_true.mp checked k canonical
  have active : (k.tag == d.tag && k.owner == d.owner || k.name == d.name) = true := by
    simpa only [Bool.or_eq_true, Bool.and_eq_true, beq_iff_eq] using conflict
  simpa [active] using ok

def declaredSlots (raw : Bytes) (roots : List String) : Option (List Slot) := do
  let entries ← (← originalFiles raw roots).mapM fun f => do
    (← f.fields.children 7).mapM (Slot.ofField f.packageName)
  return entries.flatten

def declarationsChecked (raw : Bytes) (roots : List String) : Bool :=
  (declaredSlots raw roots).any (·.all Slot.compatible)

theorem declared_identity {raw : Bytes} {roots : List String} {k d : Slot} {ds : List Slot}
    (h : declarationsChecked raw roots = true) (decoded : declaredSlots raw roots = some ds)
    (canonical : k ∈ slots) (present : d ∈ ds)
    (conflict : (k.tag = d.tag ∧ k.owner = d.owner) ∨ k.name = d.name) : k = d := by
  unfold declarationsChecked at h
  rw [decoded] at h
  exact Slot.identical canonical (List.all_eq_true.mp (show ds.all Slot.compatible = true from h) d present) conflict

end SfCore.Protobuf
