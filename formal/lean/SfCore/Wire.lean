import SfCore.Interfaces
import SfCore.Mailboxes

/-!
# Reflected application message contracts

The data come from the application FileDescriptorProtos and the independently
loaded backend / client descriptors. Kind and cardinality use the original
Protobuf enum numbers. A map is a repeated message with a map-entry record.
Referenced imported messages and enums are included by value. A name alone
cannot discharge a wire obligation. The descriptor reader checks custom options.
-/
namespace SfCore.Wire
open Translation

structure Field where
  number : Nat
  name : String
  jsonName : String
  kind : Nat
  cardinality : Nat
  typeName : String
  groupIndex : Option Nat
  proto3Optional : Bool
  packed : Option Bool
  defaultValue : Option String
  deriving DecidableEq

structure Message where
  name : String
  file : String
  mapEntry : Bool
  groups : List String
  fields : List Field
  deriving DecidableEq

structure Enum where
  name : String
  file : String
  values : List (String × Int)
  deriving DecidableEq

structure Schema where
  files : List (String × String × Nat)
  messages : List Message
  enums : List Enum
  deriving DecidableEq

abbrev Field.Valid (f : Field) (m : Message) : Prop :=
  0 < f.number ∧ f.number < 536870912 ∧ (f.number < 19000 ∨ 19999 < f.number) ∧
  1 ≤ f.kind ∧ f.kind ≤ 18 ∧ 1 ≤ f.cardinality ∧ f.cardinality ≤ 3 ∧
  (if f.groupIndex.isSome then f.groupIndex.getD 0 < m.groups.length ∧ f.cardinality = 1
   else f.proto3Optional = false)

/-- Resolve nested and imported references in the same concrete schema,
    including a map's synthetic entry. Scalars have no referenced name. -/
abbrev Field.Resolved (s : Schema) (f : Field) : Prop :=
  if f.kind = 10 ∨ f.kind = 11 then f.typeName ∈ s.messages.map (fun m => "." ++ m.name)
  else if f.kind = 14 then f.typeName ∈ s.enums.map (fun e => "." ++ e.name)
  else f.typeName = ""

abbrev Message.Shape (s : Schema) (m : Message) : Prop :=
  m.name ≠ "" ∧ m.file ∈ s.files.map Prod.fst ∧ (m.fields.map Field.number).Nodup ∧
  (m.fields.map Field.name).Nodup ∧
  (m.mapEntry = true → m.fields.map Field.number = [1,2] ∧ m.fields.map Field.name = ["key","value"])

def Message.check (s : Schema) (m : Message) : Bool :=
  decide (m.Shape s) && m.fields.all fun f => decide (f.Valid m ∧ f.Resolved s)

def Schema.check (s : Schema) : Bool :=
  ordered (s.files.map Prod.fst) && ordered (s.messages.map Message.name) &&
  ordered (s.enums.map Enum.name) &&
  s.enums.all (fun e => decide (e.file ∈ s.files.map Prod.fst ∧ e.values ≠ [])) &&
  s.messages.all (Message.check s)

structure Schema.Valid (s : Schema) : Prop where
  files : (s.files.map Prod.fst).Nodup
  messages : (s.messages.map Message.name).Nodup
  enums : (s.enums.map Enum.name).Nodup
  enumDecl : ∀ e ∈ s.enums, e.file ∈ s.files.map Prod.fst ∧ e.values ≠ []
  shape : ∀ m ∈ s.messages, m.Shape s
  fields : ∀ m ∈ s.messages, ∀ f ∈ m.fields, f.Valid m ∧ f.Resolved s

theorem Schema.sound (s : Schema) (h : s.check = true) : s.Valid := by
  simp only [check, Message.check, Bool.and_eq_true, List.all_eq_true, decide_eq_true_eq] at h
  obtain ⟨⟨⟨⟨files, messages⟩, enums⟩, enumDecl⟩, valid⟩ := h
  exact ⟨uniqueNames files, uniqueNames messages, uniqueNames enums, enumDecl,
    fun m mem => (valid m mem).1, fun m mem => (valid m mem).2⟩

/-- A synthetic map entry has no standalone public message constructor. -/
def available (s : Schema) : List String :=
  (s.messages.filter fun m => !m.mapEntry).map Message.name

def Message.partitionKey (m : Message) (key : String) : Bool :=
  m.fields.any (fun f => f.name == key && f.kind == 9 && f.cardinality != 3)

def keyExists (s : Schema) (a : Actor) : Bool :=
  !a.sharded || s.messages.any (fun m => m.name == a.command && m.partitionKey a.key)

def references (s : Schema) (g : Graph) (ms : List Method) (ds : List Actor) : Bool :=
  let names := available s
  g.types.all (fun n => decide (n ∈ names)) &&
    ms.all (fun m => decide (m.owned = true → m.hidden = false →
      m.endpoint.input ∈ names ∧ m.endpoint.output ∈ names)) &&
    ds.all (fun a => decide (a.command ∈ names ∧ a.state ∈ names) && keyExists s a)

structure References (s : Schema) (g : Graph) (ms : List Method) (ds : List Actor) : Prop where
  stages : ∀ n ∈ g.types, n ∈ available s
  rpcs : ∀ m ∈ ms, m.owned = true → m.hidden = false →
    m.endpoint.input ∈ available s ∧ m.endpoint.output ∈ available s
  actors : ∀ a ∈ ds, (a.command ∈ available s ∧ a.state ∈ available s) ∧ keyExists s a = true

theorem referenceSound (s : Schema) (g : Graph) (ms : List Method)
    (ds : List Actor) (h : references s g ms ds = true) : References s g ms ds := by
  simp only [references, Bool.and_eq_true, List.all_eq_true, decide_eq_true_eq] at h
  exact ⟨h.1.1, h.1.2, h.2⟩

structure Matches (source actual : Schema) : Prop where
  valid : source.Valid
  exactRows : source = actual

variable {source server client : Schema}

def fieldAt (s : Schema) (name : String) (tag : Nat) : Option Field := do
  let m ← s.messages.find? (·.name == name)
  m.fields.find? (·.number == tag)

/-- The same numbered field resolves to exactly the same type, presence,
    oneof, JSON name, packing option and default on each compiled surface.
    This also covers tags absent from both sides. -/
theorem Matches.interoperable (h : Matches source server) (k : Matches source client)
    (name : String) (tag : Nat) : fieldAt server name tag = fieldAt client name tag := by
  rw [← h.exactRows, ← k.exactRows]

theorem Matches.validActual (h : Matches source server) : server.Valid :=
  h.exactRows ▸ h.valid

theorem Matches.typedRPC {g : Graph} {ms : List Method} {ds : List Actor}
    {s : Surface} {actual : List Translation.Endpoint} {e : Translation.Endpoint} (h : Matches source server)
    (refs : References source g ms ds) (bindings : Translation.Matches g ms s actual)
    (mem : e ∈ actual) :
    e.input ∈ available server ∧ e.output ∈ available server := by
  obtain ⟨m, hm, owned, shown, rfl⟩ := bindings.publicOnly mem
  rw [← h.exactRows]
  exact refs.rpcs m hm owned shown

end SfCore.Wire
