import SfCore.Correspondence

/-!
# Service exposure

A backend serves its own public services. An SDK can additionally address
remote services declared in application inputs. Fetch cannot upload streams.
The policy is a value in the contract. It does not model arbitrary auth hooks.
-/
namespace SfCore.Translation

/-- An absent retry has all three numbers zero. An explicit retry must
    have a positive attempt count in the Protobuf option validator. -/
structure Workflow where
  transaction : String
  attempts : Nat
  initialMs : Nat
  maxMs : Nat
  compensation : String
  deriving DecidableEq

structure Policy where
  publicAccess : Bool
  permissions : List String
  roles : List String
  scope : String
  timeoutMs : Nat
  idempotent : Bool
  perMinute : Nat
  rateScope : String
  audit : Bool
  ttlSeconds : Nat
  cacheKeys : List String
  invalidatesCache : Bool
  workflow : Workflow
  deriving DecidableEq

structure Endpoint where
  service : Nat
  method : String
  input : String
  output : String
  clientStream : Bool
  serverStream : Bool
  policy : Policy
  deriving DecidableEq

structure Method where
  owned : Bool
  hidden : Bool
  hosted : Bool
  httpVerb : String
  endpoint : Endpoint
  deriving DecidableEq

inductive Surface where
  | server | sdk | browser
  deriving DecidableEq

def Method.visible (m : Method) (s : Surface) : Bool :=
  m.owned && !m.hidden &&
    match s with
    | .server => m.hosted
    | .sdk => true
    | .browser => !m.endpoint.clientStream

def expose (s : Surface) (ms : List Method) : List Endpoint :=
  (ms.filter (·.visible s)).map Method.endpoint

def Method.key (m : Method) := (m.endpoint.service, m.endpoint.method)

abbrev Endpoint.Valid (e : Endpoint) : Prop :=
  e.method ≠ "" ∧ e.input ≠ "" ∧ e.output ≠ "" ∧
  (e.policy.publicAccess = true → e.policy.permissions = [] ∧ e.policy.roles = [] ∧ e.policy.scope = "") ∧
  (e.clientStream = true → e.policy.scope = "") ∧
  (e.clientStream = true ∨ e.serverStream = true → e.policy.ttlSeconds = 0 ∧ e.policy.idempotent = false) ∧
  (0 < e.policy.ttlSeconds → e.policy.idempotent = false) ∧
  (0 < e.policy.perMinute → e.policy.rateScope ∈ ["", "global", "user", "ip"]) ∧
  (e.policy.workflow.attempts = 0 → e.policy.workflow.initialMs = 0 ∧ e.policy.workflow.maxMs = 0) ∧
  (e.policy.workflow.maxMs = 0 ∨ e.policy.workflow.initialMs ≤ e.policy.workflow.maxMs)

/-- Resolve compensation names to a distinct method on the same service.
    This validates references, not the effects of an application rollback. -/
abbrev compensates (g : Graph) (e target : Endpoint) : Prop :=
  let name := (g.services[e.service]?).getD "" ++ "." ++ target.method
  target.service = e.service ∧ target.method ≠ e.method ∧
    e.policy.workflow.compensation ∈ [target.method, name, "." ++ name]

def compensationValid (g : Graph) (ms : List Method) (e : Endpoint) : Bool :=
  e.policy.workflow.compensation == "" ||
    ms.any (fun m => decide (compensates g e m.endpoint))

/-- The primary HTTP method determines cache safety, independent of a
    streaming transport's upgrade verb. Unannotated RPCs may write. -/
def Method.invalidates (m : Method) (ms : List Method) : Bool :=
  m.httpVerb != "GET" && m.httpVerb != "HEAD" && m.endpoint.policy.ttlSeconds == 0 &&
  ms.any (fun r => r.endpoint.service == m.endpoint.service && 0 < r.endpoint.policy.ttlSeconds)

def declared (g : Graph) (ms : List Method) : Bool :=
  decide (ms.map Method.key).Nodup &&
    ms.all (fun m => decide (m.endpoint.service < g.services.length ∧ m.endpoint.Valid ∧
      m.endpoint.policy.invalidatesCache = m.invalidates ms) &&
      compensationValid g ms m.endpoint)

structure Interface (g : Graph) (ms : List Method) : Prop where
  unique : (ms.map Method.key).Nodup
  known : ∀ m ∈ ms, m.endpoint.service < g.services.length
  valid : ∀ m ∈ ms, m.endpoint.Valid
  cache : ∀ m ∈ ms, m.endpoint.policy.invalidatesCache = m.invalidates ms
  compensations : ∀ m ∈ ms, m.endpoint.policy.workflow.compensation ≠ "" →
    ∃ target ∈ ms, compensates g m.endpoint target.endpoint

theorem interfaceSound (g : Graph) (ms : List Method) (h : declared g ms = true) :
    Interface g ms := by
  simp only [declared, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  refine ⟨h.1, fun m mem => (h.2 m mem).1.1, fun m mem => (h.2 m mem).1.2.1,
    fun m mem => (h.2 m mem).1.2.2, ?_⟩
  intro m mem nonempty
  have linked := (h.2 m mem).2
  simpa only [compensationValid, Bool.or_eq_true, beq_iff_eq, nonempty,
    false_or, List.any_eq_true, decide_eq_true_eq] using linked

structure Matches (g : Graph) (ms : List Method) (s : Surface) (actual : List Endpoint) : Prop where
  spec : Interface g ms
  exactRows : expose s ms = actual

variable {g : Graph} {ms : List Method} {s : Surface} {actual : List Endpoint}

theorem Interface.readOnly (h : Interface g ms) {m : Method} (mem : m ∈ ms)
    (read : m.httpVerb = "GET" ∨ m.httpVerb = "HEAD") :
    m.endpoint.policy.invalidatesCache = false := by
  rw [h.cache m mem]
  rcases read with get | head
  · simp [Method.invalidates, get]
  · simp [Method.invalidates, head]

theorem Interface.invalidates_iff (h : Interface g ms) {m : Method} (mem : m ∈ ms) :
    m.endpoint.policy.invalidatesCache = true ↔
      ((m.httpVerb ≠ "GET" ∧ m.httpVerb ≠ "HEAD") ∧ m.endpoint.policy.ttlSeconds = 0) ∧
      ∃ r ∈ ms, r.endpoint.service = m.endpoint.service ∧ 0 < r.endpoint.policy.ttlSeconds := by
  rw [h.cache m mem]
  simp [Method.invalidates, List.any_eq_true]

theorem Matches.iff_mem (h : Matches g ms s actual) (e : Endpoint) :
    e ∈ actual ↔ ∃ m ∈ ms, m.visible s = true ∧ m.endpoint = e := by
  rw [← h.exactRows]
  simp [expose, and_assoc]

theorem Matches.valid (h : Matches g ms s actual) {e : Endpoint} (he : e ∈ actual) :
    e.Valid := by
  obtain ⟨m, hm, _, rfl⟩ := (h.iff_mem _).mp he
  exact h.spec.valid m hm

theorem Matches.publicOnly (h : Matches g ms s actual) {e : Endpoint} (he : e ∈ actual) :
    ∃ m ∈ ms, m.owned = true ∧ m.hidden = false ∧ m.endpoint = e := by
  obtain ⟨m, hm, vis, rfl⟩ := (h.iff_mem _).mp he
  simp only [Method.visible, Bool.and_eq_true, Bool.not_eq_true'] at vis
  exact ⟨m,hm,vis.1.1,vis.1.2,rfl⟩

theorem Matches.backend (h : Matches g ms .server actual) {e : Endpoint} (he : e ∈ actual) :
    ∃ m ∈ ms, m.hosted = true ∧ m.endpoint = e := by
  obtain ⟨m, hm, vis, rfl⟩ := (h.iff_mem _).mp he
  simp only [Method.visible, Bool.and_eq_true] at vis
  exact ⟨m,hm,vis.2,rfl⟩

theorem Matches.browser (h : Matches g ms .browser actual) {e : Endpoint} (he : e ∈ actual) :
    e.clientStream = false := by
  obtain ⟨m, _, vis, rfl⟩ := (h.iff_mem _).mp he
  simp only [Method.visible, Bool.and_eq_true, Bool.not_eq_true'] at vis
  exact vis.2

/-- The browser and server agree even on the exact input, output and policy
    of each hosted operation with an upload supported by Fetch. -/
theorem Matches.browser_server {front back : List Endpoint}
    (hf : Matches g ms .browser front) (hb : Matches g ms .server back)
    {e : Endpoint} (he : e ∈ back) (fetch : e.clientStream = false) : e ∈ front := by
  obtain ⟨m,hm,visible,rfl⟩ := (hb.iff_mem _).mp he
  simp only [Method.visible, Bool.and_eq_true] at visible
  exact (hf.iff_mem _).mpr ⟨m,hm,by simp [Method.visible, visible.1.1, visible.1.2, fetch],rfl⟩

end SfCore.Translation
