import SfCore.Interfaces

/-!
# Admission to request validation

Each challenge uses a fresh limiter, no prior cached reply and an invalid
message. A successful credential check must reach validation exactly once.
The general decision law concerns the model. The equality with observed
runtime behavior concerns precisely the listed probes, including uploads.
-/
namespace SfCore.Access

open Translation

structure Principal where
  authenticated : Bool
  permissions : List String
  roles : List String
  deriving DecidableEq

structure Outcome where
  validations : Nat
  code : Nat
  reason : String
  deriving DecidableEq

structure Trial where
  service : Nat
  method : String
  principal : Principal
  outcome : Outcome
  deriving DecidableEq

def guest : Principal := ⟨false, [], []⟩
def invalid : Outcome := ⟨1, 3, "VALIDATOR"⟩
def unauthenticated : Outcome := ⟨0, 16, "UNAUTHENTICATED"⟩
def permissionDenied : Outcome := ⟨0, 7, "PERMISSION_DENIED"⟩
def roleDenied : Outcome := ⟨0, 7, "ROLE_DENIED"⟩

/-- Permissions are conjunctive. The declared roles are alternatives. -/
def Allowed (p : Policy) (u : Principal) : Prop :=
  p.publicAccess = true ∨
    (u.authenticated = true ∧ (∀ a ∈ p.permissions, a ∈ u.permissions) ∧
      (p.roles = [] ∨ ∃ r ∈ p.roles, r ∈ u.roles))

def decideInput (p : Policy) (u : Principal) : Outcome :=
  if p.publicAccess then invalid
  else if u.authenticated then
    if p.permissions.all (u.permissions.contains ·) then
      if p.roles.isEmpty || p.roles.any (u.roles.contains ·) then invalid
      else roleDenied
    else permissionDenied
  else unauthenticated

theorem admission (p : Policy) (u : Principal) :
    (decideInput p u).validations = 1 ↔ Allowed p u := by
  simp only [decideInput, Allowed, List.all_eq_true, List.contains_iff_mem,
    Bool.or_eq_true, List.isEmpty_iff, List.any_eq_true]
  (repeat' split) <;> simp_all [invalid, roleDenied, permissionDenied, unauthenticated]
  obtain ⟨a, ha, denied⟩ := ‹∃ a ∈ p.permissions, a ∉ u.permissions›
  exact fun all => False.elim (denied (all a ha))

theorem blocked (p : Policy) (u : Principal) (h : ¬Allowed p u) :
    (decideInput p u).validations = 0 := by
  have hn := mt (admission p u).mp h
  unfold decideInput at *
  (repeat' split) <;> simp_all [invalid, roleDenied, permissionDenied, unauthenticated]

def without (p : Policy) (a : String) : Principal :=
  ⟨true, p.permissions.filter (· != a), p.roles⟩

/-- Probe a grant not declared in either namespace. Every collision
    consumes one reserved name and lengthens the candidate. -/
def fresh (taken : List String) (candidate : String) : Nat → String
  | 0 => candidate
  | n + 1 => if candidate ∈ taken then fresh (taken.erase candidate) (candidate ++ "_") n
             else candidate

theorem fresh_spec (taken : List String) (candidate : String) (fuel : Nat)
    (h : taken.length ≤ fuel) :
    candidate.length ≤ (fresh taken candidate fuel).length ∧ fresh taken candidate fuel ∉ taken := by
  induction fuel generalizing taken candidate with
  | zero =>
    have empty : taken = [] := by simpa using h
    simp [fresh, empty]
  | succ n ih =>
    rw [fresh]
    split
    next hit =>
      have bound : (taken.erase candidate).length ≤ n := by
        rw [List.length_erase_of_mem hit]
        omega
      obtain ⟨long, unused⟩ := ih (taken.erase candidate) (candidate ++ "_") bound
      rw [String.length_append] at long
      have one : "_".length = 1 := rfl
      have ne : fresh (taken.erase candidate) (candidate ++ "_") n ≠ candidate := by
        intro eq
        rw [eq] at long
        omega
      exact ⟨by omega, fun mem => unused ((List.mem_erase_of_ne ne).mpr mem)⟩
    next free => exact ⟨Nat.le_refl _, free⟩

def foreignGrant (p : Policy) : String :=
  let taken := p.permissions ++ p.roles
  fresh taken "sf_probe_other" taken.length

theorem undeclared (p : Policy) : foreignGrant p ∉ p.permissions ∧ foreignGrant p ∉ p.roles := by
  simpa [foreignGrant, not_or] using
    (fresh_spec (p.permissions ++ p.roles) "sf_probe_other" _ (Nat.le_refl _)).2

def substituted (p : Policy) (a : String) : Principal :=
  ⟨true, p.permissions.map (fun x => if x = a then foreignGrant p else x), p.roles⟩

theorem missing (p : Policy) (a : String) (closed : p.publicAccess = false)
    (required : a ∈ p.permissions) : decideInput p (without p a) = permissionDenied := by
  have deny : ¬∀ x ∈ p.permissions, x ∈ (without p a).permissions := by
    intro all
    simpa [without] using all a required
  simp [decideInput, closed, List.all_eq_true, deny, show (without p a).authenticated = true from rfl]

theorem wrongPermission (p : Policy) (a : String) (closed : p.publicAccess = false)
    (required : a ∈ p.permissions) :
    (substituted p a).permissions.length = p.permissions.length ∧
      decideInput p (substituted p a) = permissionDenied := by
  have ne : foreignGrant p ≠ a := fun eq => (undeclared p).1 (eq.symm ▸ required)
  have deny : ¬∀ x ∈ p.permissions, x ∈ (substituted p a).permissions := by
    intro all
    obtain ⟨x, _, eq⟩ := List.mem_map.mp (all a required)
    split at eq <;> contradiction
  exact ⟨by simp [substituted], by
    simp [decideInput, closed, List.all_eq_true, deny, show (substituted p a).authenticated = true from rfl]⟩

def withRole (p : Policy) (r : String) : Principal := ⟨true, p.permissions, [r]⟩

theorem alternative (p : Policy) (r : String) (declared : r ∈ p.roles) :
    decideInput p (withRole p r) = invalid := by
  simp [decideInput, withRole, List.all_eq_true, List.any_eq_true, declared]

theorem wrongRole (p : Policy) (closed : p.publicAccess = false) (roles : p.roles ≠ []) :
    decideInput p (withRole p (foreignGrant p)) = roleDenied := by
  simp [decideInput, withRole, closed, List.all_eq_true, List.any_eq_true, roles, (undeclared p).2]

def challenges (p : Policy) : List Principal :=
  if p.publicAccess then [guest]
  else guest :: (p.permissions.flatMap (fun a => [without p a, substituted p a]) ++
    (⟨true, p.permissions, []⟩ :: ((if p.roles = [] then [] else [withRole p (foreignGrant p)]) ++
      p.roles.map (withRole p))))

def trial (e : Translation.Endpoint) (u : Principal) : Trial :=
  ⟨e.service, e.method, u, decideInput e.policy u⟩

def expected (server : List Translation.Endpoint) : List Trial :=
  server.flatMap fun e => (challenges e.policy).map (trial e)

variable {server : List Translation.Endpoint} {log : List Trial} {e : Translation.Endpoint}

/-- Full list equality enforces coverage, multiplicity and the result of
    every challenge. Comparing only successful decisions would be vacuous. -/
theorem observed (h : expected server = log) (t : Trial) :
    t ∈ log ↔ ∃ op ∈ server, ∃ u ∈ challenges op.policy, trial op u = t := by
  rw [← h]
  simp [expected]

/-- Rejecting every request cannot satisfy the matrix. Every served
    endpoint has a tested principal that reaches the validator. -/
theorem exercised (h : expected server = log) (served : e ∈ server) :
    ∃ u, (⟨e.service, e.method, u, invalid⟩ : Trial) ∈ log := by
  cases pub : e.policy.publicAccess with
  | true =>
    exact ⟨guest, (observed h _).mpr ⟨e, served, guest,
      by simp [challenges, pub], by simp [trial, decideInput, pub]⟩⟩
  | false =>
    cases roles : e.policy.roles with
    | nil =>
      let u : Principal := ⟨true, e.policy.permissions, []⟩
      exact ⟨u, (observed h _).mpr ⟨e, served, u,
        by simp [challenges, pub, u], by simp [trial, decideInput, u, pub, roles, List.all_eq_true]⟩⟩
    | cons r rest =>
      have mem : r ∈ e.policy.roles := by simp [roles]
      refine ⟨withRole e.policy r, (observed h _).mpr ⟨e, served, withRole e.policy r, ?_, ?_⟩⟩
      · simp [challenges, pub, roles]
      · simp [trial, alternative _ _ mem]

theorem anonymous (h : expected server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) :
    ⟨e.service, e.method, guest, unauthenticated⟩ ∈ log := by
  apply (observed h _).mpr
  exact ⟨e, served, guest, by simp [challenges, closed], by simp [trial, decideInput, closed, guest]⟩

theorem testedMissing (h : expected server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {a : String} (required : a ∈ e.policy.permissions) :
    ⟨e.service, e.method, without e.policy a, permissionDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, without e.policy a, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inl (List.mem_flatMap.mpr ⟨a, required, .head _⟩))
  · simp [trial, missing _ _ closed required]

theorem testedSubstitution (h : expected server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {a : String} (required : a ∈ e.policy.permissions) :
    ⟨e.service, e.method, substituted e.policy a, permissionDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, substituted e.policy a, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inl (List.mem_flatMap.mpr ⟨a, required, .tail _ (.head _)⟩))
  · simp [trial, (wrongPermission _ _ closed required).2]

theorem testedForeignRole (h : expected server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) (roles : e.policy.roles ≠ []) :
    ⟨e.service, e.method, withRole e.policy (foreignGrant e.policy), roleDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, withRole e.policy (foreignGrant e.policy), ?_, ?_⟩
  · simp [challenges, closed, roles]
  · simp [trial, wrongRole _ closed roles]

theorem testedRole (h : expected server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {r : String} (role : r ∈ e.policy.roles) :
    ⟨e.service, e.method, withRole e.policy r, invalid⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, withRole e.policy r, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inr (.inr (.inr (List.mem_map.mpr ⟨r, role, rfl⟩))))
  · simp [trial, alternative _ _ role]

end SfCore.Access
