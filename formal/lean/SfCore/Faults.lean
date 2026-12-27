import SfCore.Wire

/-!
# Transportable error contracts

Kratos constructors and the TypeScript SDK are observed independently.
Keep declaration names separate from the first name for an aliased number.
The numeric RPC mapping below is a specification. The generator calls the
Kratos converter, which the vocabulary test checks on the entire HTTP range.
-/
namespace SfCore.Faults

structure Metadata where
  status : Nat
  message : String
  key : String
  retryable : Bool
  faultClass : Nat
  deriving DecidableEq

structure Decl where
  enumeration : String
  name : String
  number : Int
  official : Nat
  fallback : Nat
  inferred : Nat
  legacy : Option Metadata
  current : Option Metadata
  deriving DecidableEq

structure Fault where
  enumeration : String
  name : String
  reason : String
  number : Int
  status : Nat
  rpc : Nat
  message : String
  key : String
  retryable : Bool
  faultClass : Nat
  deriving DecidableEq

def rpcCode : Nat → Nat
  | 400 => 3
  | 401 => 16
  | 403 => 7
  | 404 => 5
  | 409 => 10
  | 412 => 9
  | 429 => 8
  | 499 => 1
  | 500 => 13
  | 501 => 12
  | 503 => 14
  | 504 => 4
  | _ => 2

theorem rpcCode.isError (n : Nat) : 1 ≤ rpcCode n ∧ rpcCode n ≤ 16 := by
  unfold rpcCode
  split <;> decide

def Decl.values (d : Decl) (s : Wire.Schema) :=
  ((s.enums.find? (·.name == d.enumeration)).map Wire.Enum.values).getD []

def Decl.status (d : Decl) : Nat :=
  if d.official != 0 then d.official
  else if d.fallback != 0 then d.fallback
  else if (d.current.map Metadata.status).getD 0 != 0 then (d.current.map Metadata.status).getD 0
  else if (d.legacy.map Metadata.status).getD 0 != 0 then (d.legacy.map Metadata.status).getD 0
  else d.inferred

def Decl.lower (d : Decl) (s : Wire.Schema) : Fault :=
  let old := d.legacy.getD ⟨0,"","",false,0⟩
  let now := d.current.getD ⟨0,"","",false,0⟩
  let reason := (((d.values s).find? (·.2 == d.number)).map Prod.fst).getD ""
  ⟨d.enumeration, d.name, reason, d.number, d.status, rpcCode d.status,
    if now.message.isEmpty then old.message else now.message,
    if now.key.isEmpty then old.key else now.key, now.retryable || old.retryable, now.faultClass⟩

abbrev Decl.Valid (s : Wire.Schema) (d : Decl) : Prop :=
  (d.name, d.number) ∈ d.values s ∧ d.number ≠ 0 ∧ d.name.endsWith "_UNSPECIFIED" = false ∧
  (d.official ≠ 0 ∨ d.fallback ≠ 0 ∨ d.legacy.isSome ∨ d.current.isSome) ∧
  400 ≤ d.status ∧ d.status ≤ 599 ∧ (d.lower s).reason ≠ "" ∧ (d.lower s).faultClass ≤ 4

def check (s : Wire.Schema) (ds : List Decl) : Bool :=
  decide (ds.map fun d => (d.enumeration,d.name)).Nodup &&
    ds.all fun d => decide (d.Valid s)

structure Declared (s : Wire.Schema) (ds : List Decl) : Prop where
  unique : (ds.map fun d => (d.enumeration,d.name)).Nodup
  valid : ∀ d ∈ ds, d.Valid s

theorem sound (s : Wire.Schema) (ds : List Decl) (h : check s ds = true) : Declared s ds := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  exact ⟨h.1,h.2⟩

structure Matches (s : Wire.Schema) (ds : List Decl) (actual : List Fault) : Prop where
  declared : Declared s ds
  exactRows : ds.map (·.lower s) = actual

variable {s : Wire.Schema} {ds : List Decl} {server client : List Fault}

theorem Matches.agree (h : Matches s ds server) (k : Matches s ds client) : server = client :=
  h.exactRows.symm.trans k.exactRows

theorem Matches.transport (h : Matches s ds server) {f : Fault} (mem : f ∈ server) :
    400 ≤ f.status ∧ f.status ≤ 599 ∧ f.rpc = rpcCode f.status ∧ 1 ≤ f.rpc ∧ f.rpc ≤ 16 := by
  rw [← h.exactRows] at mem
  obtain ⟨d, present, rfl⟩ := List.mem_map.mp mem
  obtain ⟨_,_,_,_,lo,hi,_⟩ := h.declared.valid d present
  exact ⟨lo,hi,rfl,rpcCode.isError d.status⟩

/-- Values returned by the Connect adapter for the default constructor.
An empty header denotes absence. The probes reject multiple or empty values. -/
structure Response where
  enumeration : String
  name : String
  code : Nat
  message : String
  reason : String
  key : String
  retryable : String
  faultClass : String
  deriving DecidableEq

def header (s : String) : String :=
  if s.startsWith " " || s.endsWith " " ||
      !s.toList.all (fun c => 32 ≤ c.toNat && c.toNat ≤ 126) then "" else s

/-- Connect reserves AlreadyExists for the idempotency middleware's
specific HTTP 409. Other conflicts retain the Kratos gRPC classification. -/
def Fault.connectCode (f : Fault) : Nat :=
  if f.status = 409 ∧ f.reason = "IDEMPOTENCY_CONFLICT" then 6 else f.rpc

def Fault.response (f : Fault) : Response :=
  ⟨f.enumeration, f.name, f.connectCode,
    if f.connectCode = 13 ∨ f.connectCode = 2 then "internal server error" else f.message,
    header f.reason, header f.key, if f.retryable then "true" else "",
    if f.faultClass = 0 then "" else toString f.faultClass⟩

/-- An accidental reason collision can never reveal an Internal or Unknown
message, even for an application that explicitly declares this enum name. -/
theorem Fault.redacted {f : Fault} (valid : f.rpc = rpcCode f.status)
    (hidden : f.rpc = 13 ∨ f.rpc = 2) :
    f.response.code = f.rpc ∧ f.response.message = "internal server error" := by
  have different : f.status ≠ 409 := by
    intro eq
    rw [valid, eq] at hidden
    revert hidden
    decide
  simp [response, connectCode, different, hidden]

theorem Matches.redacted (h : Matches s ds server) {rows : List Response}
    (observed : server.map Fault.response = rows) {f : Fault} (mem : f ∈ server)
    (hidden : f.rpc = 13 ∨ f.rpc = 2) :
    f.response ∈ rows ∧ f.response.code = f.rpc ∧ f.response.message = "internal server error" :=
  ⟨observed ▸ List.mem_map_of_mem mem, Fault.redacted (h.transport mem).2.2.1 hidden⟩

end SfCore.Faults
