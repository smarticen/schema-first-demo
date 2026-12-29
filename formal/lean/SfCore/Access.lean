import SfCore.Roles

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

/-- Direct grants are preserved. Only roles actually assigned by the
    application contribute entries from the certified table. -/
def expand (gs : List Roles.Grant) (u : Principal) : Principal :=
  ⟨u.authenticated, u.permissions ++ Roles.granted gs u.roles,
    u.roles ++ Roles.inherited gs u.roles⟩

theorem effectivePermission {gs : List Roles.Grant} {ms : List Method}
    (h : Roles.Valid gs ms) (u : Principal) (a : String) :
    a ∈ (expand gs u).permissions ↔ a ∈ u.permissions ∨
      ∃ g ∈ gs, g.source.name ∈ u.roles ∧
        ∃ p ∈ gs, Roles.Reaches gs g p.source.name ∧ a ∈ p.source.permissions := by
  simp only [expand, List.mem_append, Roles.granted, List.mem_flatMap, Roles.fromRoles,
    List.mem_filter, List.contains_iff_mem, and_assoc]
  exact or_congr_right (exists_congr fun g =>
    and_congr_right fun hg => and_congr_right fun _ => Roles.permission h hg a)

theorem effectiveRole {gs : List Roles.Grant} {ms : List Method}
    (h : Roles.Valid gs ms) (u : Principal) (r : String) :
    r ∈ (expand gs u).roles ↔ r ∈ u.roles ∨
      ∃ g ∈ gs, g.source.name ∈ u.roles ∧ Roles.Reaches gs g r := by
  simp only [expand, List.mem_append, Roles.inherited, List.mem_flatMap, Roles.fromRoles,
    List.mem_filter, List.contains_iff_mem, and_assoc]
  exact or_congr_right (exists_congr fun g =>
    and_congr_right fun hg => and_congr_right fun _ => Roles.reachable h hg)

/-- A negative trial retains every alternative that cannot restore the
    missing permission. If all roles imply it, no role can be retained. -/
def remaining (gs : List Roles.Grant) (p : Policy) (a : String) : List String :=
  p.roles.filter fun r => !(Roles.granted gs [r]).contains a

theorem stillMissing (gs : List Roles.Grant) (p : Policy) (a : String) :
    a ∉ Roles.granted gs (remaining gs p a) := by
  simp only [Roles.granted, Roles.fromRoles, List.mem_flatMap, List.mem_filter, List.contains_iff_mem]
  rintro ⟨g, ⟨mem, selected⟩, hit⟩
  have excluded := (List.mem_filter.mp selected).2
  have grants : a ∈ Roles.granted gs [g.source.name] :=
    List.mem_flatMap.mpr ⟨g, by simp [Roles.fromRoles, mem], hit⟩
  simp [grants] at excluded

def without (gs : List Roles.Grant) (p : Policy) (a : String) : Principal :=
  ⟨true, p.permissions.filter (· != a), remaining gs p a⟩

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

def foreignGrant (gs : List Roles.Grant) (p : Policy) : String :=
  let taken := p.permissions ++ p.roles ++ Roles.names gs
  fresh taken "sf_probe_other" taken.length

theorem undeclared (gs : List Roles.Grant) (p : Policy) :
    (foreignGrant gs p ∉ p.permissions ∧ foreignGrant gs p ∉ p.roles) ∧
      foreignGrant gs p ∉ Roles.names gs := by
  simpa [foreignGrant, not_or, and_assoc] using
    (fresh_spec (p.permissions ++ p.roles ++ Roles.names gs) "sf_probe_other" _ (Nat.le_refl _)).2

def substituted (gs : List Roles.Grant) (p : Policy) (a : String) : Principal :=
  ⟨true, p.permissions.map (fun x => if x = a then foreignGrant gs p else x), remaining gs p a⟩

theorem missing (gs : List Roles.Grant) (p : Policy) (a : String) (closed : p.publicAccess = false)
    (required : a ∈ p.permissions) : decideInput p (expand gs (without gs p a)) = permissionDenied := by
  have deny : ¬∀ x ∈ p.permissions, x ∈ (expand gs (without gs p a)).permissions := by
    intro all
    simpa [expand, without, stillMissing] using all a required
  simp [decideInput, closed, List.all_eq_true, deny,
    show (expand gs (without gs p a)).authenticated = true from rfl]

theorem wrongPermission (gs : List Roles.Grant) (p : Policy) (a : String)
    (closed : p.publicAccess = false) (required : a ∈ p.permissions) :
    (substituted gs p a).permissions.length = p.permissions.length ∧
      decideInput p (expand gs (substituted gs p a)) = permissionDenied := by
  have ne : foreignGrant gs p ≠ a := fun eq => (undeclared gs p).1.1 (eq.symm ▸ required)
  have deny : ¬∀ x ∈ p.permissions, x ∈ (expand gs (substituted gs p a)).permissions := by
    intro all
    rcases List.mem_append.mp (all a required) with direct | inherited
    · obtain ⟨x, _, eq⟩ := List.mem_map.mp direct
      split at eq <;> contradiction
    · exact stillMissing gs p a inherited
  exact ⟨by simp [substituted], by
    simp [decideInput, closed, List.all_eq_true, deny,
      show (expand gs (substituted gs p a)).authenticated = true from rfl]⟩

def withRole (p : Policy) (r : String) : Principal := ⟨true, p.permissions, [r]⟩

theorem alternative (gs : List Roles.Grant) (p : Policy) (r : String) (declared : r ∈ p.roles) :
    decideInput p (expand gs (withRole p r)) = invalid := by
  have yes : ∃ x ∈ p.roles, x ∈ (expand gs (withRole p r)).roles := ⟨r, declared, .head _⟩
  have all : ∀ a ∈ p.permissions, a ∈ (expand gs (withRole p r)).permissions :=
    fun _ ha => List.mem_append_left _ ha
  have ok : p.permissions.all ((expand gs (withRole p r)).permissions.contains ·) = true :=
    List.all_eq_true.mpr fun a ha => List.contains_iff_mem.mpr (all a ha)
  rw [decideInput, ok]
  simp [List.any_eq_true, yes,
    show (expand gs (withRole p r)).authenticated = true from rfl]

theorem wrongRole (gs : List Roles.Grant) (p : Policy) (closed : p.publicAccess = false)
    (roles : p.roles ≠ []) :
    decideInput p (expand gs (withRole p (foreignGrant gs p))) = roleDenied := by
  have empty : Roles.fromRoles gs [foreignGrant gs p] = [] := by
    apply List.filter_eq_nil_iff.mpr
    intro g mem
    simp only [List.contains_iff_mem, List.mem_singleton]
    exact fun eq => (undeclared gs p).2 (List.mem_map.mpr ⟨g,mem,eq⟩)
  simp [decideInput, expand, Roles.granted, Roles.inherited, empty, withRole, closed,
    List.all_eq_true, List.any_eq_true, roles, (undeclared gs p).1.2]

def roleOnly (g : Roles.Grant) : Principal := ⟨true, [], [g.source.name]⟩

def challenges (gs : List Roles.Grant) (p : Policy) : List Principal :=
  if p.publicAccess then [guest]
  else guest :: (p.permissions.flatMap (fun a => [without gs p a, substituted gs p a]) ++
    (⟨true, p.permissions, []⟩ :: ((if p.roles = [] then [] else [withRole p (foreignGrant gs p)]) ++
      p.roles.map (withRole p) ++ gs.map roleOnly)))

def trial (gs : List Roles.Grant) (e : Translation.Endpoint) (u : Principal) : Trial :=
  ⟨e.service, e.method, u, decideInput e.policy (expand gs u)⟩

def expected (gs : List Roles.Grant) (server : List Translation.Endpoint) : List Trial :=
  server.flatMap fun e => (challenges gs e.policy).map (trial gs e)

variable {gs : List Roles.Grant}
variable {server : List Translation.Endpoint} {log : List Trial} {e : Translation.Endpoint}

/-- Full list equality enforces coverage, multiplicity and the result of
    every challenge. Comparing only successful decisions would be vacuous. -/
theorem observed (h : expected gs server = log) (t : Trial) :
    t ∈ log ↔ ∃ op ∈ server, ∃ u ∈ challenges gs op.policy, trial gs op u = t := by
  rw [← h]
  simp [expected]

/-- Rejecting every request cannot satisfy the matrix. Every served
    endpoint has a tested principal that reaches the validator. -/
theorem exercised (h : expected gs server = log) (served : e ∈ server) :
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
        by simp [challenges, pub, u], by simp [trial, expand, decideInput, u, pub, roles, List.all_eq_true, Roles.granted, Roles.fromRoles]⟩⟩
    | cons r rest =>
      have mem : r ∈ e.policy.roles := by simp [roles]
      refine ⟨withRole e.policy r, (observed h _).mpr ⟨e, served, withRole e.policy r, ?_, ?_⟩⟩
      · simp [challenges, pub, roles]
      · simp [trial, alternative gs _ _ mem]

theorem anonymous (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) :
    ⟨e.service, e.method, guest, unauthenticated⟩ ∈ log := by
  apply (observed h _).mpr
  exact ⟨e, served, guest, by simp [challenges, closed], by simp [trial, expand, decideInput, closed, guest]⟩

theorem testedMissing (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {a : String} (required : a ∈ e.policy.permissions) :
    ⟨e.service, e.method, without gs e.policy a, permissionDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, without gs e.policy a, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inl (List.mem_flatMap.mpr ⟨a, required, .head _⟩))
  · simp [trial, missing gs _ _ closed required]

theorem testedSubstitution (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {a : String} (required : a ∈ e.policy.permissions) :
    ⟨e.service, e.method, substituted gs e.policy a, permissionDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, substituted gs e.policy a, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inl (List.mem_flatMap.mpr ⟨a, required, .tail _ (.head _)⟩))
  · simp [trial, (wrongPermission gs _ _ closed required).2]

theorem testedForeignRole (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) (roles : e.policy.roles ≠ []) :
    ⟨e.service, e.method, withRole e.policy (foreignGrant gs e.policy), roleDenied⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, withRole e.policy (foreignGrant gs e.policy), ?_, ?_⟩
  · simp [challenges, closed, roles]
  · simp [trial, wrongRole gs _ closed roles]

theorem testedRole (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {r : String} (role : r ∈ e.policy.roles) :
    ⟨e.service, e.method, withRole e.policy r, invalid⟩ ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, withRole e.policy r, ?_, ?_⟩
  · simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
    exact .inr (.inr (.inr (.inl (.inr (List.mem_map.mpr ⟨r, role, rfl⟩)))))
  · simp [trial, alternative gs _ _ role]

/-- The row contains the raw assignment. Its result is computed from all
    inherited roles and permissions, with no supplemental direct grants. -/
theorem testedGrant (h : expected gs server = log) (served : e ∈ server)
    (closed : e.policy.publicAccess = false) {g : Roles.Grant} (mem : g ∈ gs) :
    trial gs e (roleOnly g) ∈ log := by
  apply (observed h _).mpr
  refine ⟨e, served, roleOnly g, ?_, rfl⟩
  simp only [challenges, closed, Bool.false_eq_true, ↓reduceIte, List.mem_cons, List.mem_append]
  exact .inr (.inr (.inr (.inr (List.mem_map.mpr ⟨g, mem, rfl⟩))))

end SfCore.Access
