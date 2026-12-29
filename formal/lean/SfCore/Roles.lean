import SfCore.Interfaces

/-!
# Effective role grants

The certificate carries both the original declaration and the proposed
closure. Only direct edges and grants are read from Protobuf. Local equations
are checked in both directions, with strictly fewer reachable names at every
parent. Thus a cycle cannot justify its own grants. Membership, not the order
in which different runtimes visit a diamond, determines admission.
-/
namespace SfCore.Roles

structure Decl where
  name : String
  permissions : List String
  parents : List String
  deriving DecidableEq

structure Grant where
  source : Decl
  roles : List String
  permissions : List String
  deriving DecidableEq

def names (gs : List Grant) := gs.map (·.source.name)

def fromRoles (gs : List Grant) (rs : List String) :=
  gs.filter (fun g => rs.contains g.source.name)

def inherited (gs : List Grant) (rs : List String) :=
  (fromRoles gs rs).flatMap Grant.roles

def granted (gs : List Grant) (rs : List String) :=
  (fromRoles gs rs).flatMap Grant.permissions

def direct (gs : List Grant) (rs : List String) :=
  (fromRoles gs rs).flatMap (·.source.permissions)

abbrev Same (xs ys : List String) : Prop :=
  (∀ x ∈ xs, x ∈ ys) ∧ (∀ y ∈ ys, y ∈ xs)

structure ValidRow (gs : List Grant) (g : Grant) : Prop where
  named : g.source.name ≠ ""
  permissionsUnique : g.source.permissions.Nodup
  parentsUnique : g.source.parents.Nodup
  rolesUnique : g.roles.Nodup
  effectiveUnique : g.permissions.Nodup
  declared : ∀ p ∈ g.source.parents, p ∈ names gs
  smaller : ∀ p ∈ fromRoles gs g.source.parents, p.roles.length < g.roles.length
  links : Same g.roles (g.source.name :: inherited gs g.source.parents)
  perms : Same g.permissions (direct gs g.roles)

/-- Empty declarations mean the application uses external identities. -/
structure Valid (gs : List Grant) (ms : List Translation.Method) : Prop where
  unique : (names gs).Nodup
  row : ∀ g ∈ gs, ValidRow gs g
  known : gs ≠ [] → ∀ m ∈ ms, m.owned = true → ∀ r ∈ m.endpoint.policy.roles, r ∈ names gs

def sameSet (xs ys : List String) := xs.all (ys.contains ·) && ys.all (xs.contains ·)

def check (gs : List Grant) (ms : List Translation.Method) : Bool :=
  decide (names gs).Nodup &&
  (gs.all fun g =>
    decide (g.source.name ≠ "" ∧ g.source.permissions.Nodup ∧ g.source.parents.Nodup ∧
      g.roles.Nodup ∧ g.permissions.Nodup) &&
    g.source.parents.all ((names gs).contains ·) &&
    (fromRoles gs g.source.parents).all (fun p => decide (p.roles.length < g.roles.length)) &&
    sameSet g.roles (g.source.name :: inherited gs g.source.parents) &&
    sameSet g.permissions (direct gs g.roles)) &&
  (gs.isEmpty || ms.all fun m => !m.owned || m.endpoint.policy.roles.all ((names gs).contains ·))

theorem sound (gs : List Grant) (ms : List Translation.Method)
    (h : check gs ms = true) : Valid gs ms := by
  simp only [check, sameSet, Bool.and_eq_true, Bool.or_eq_true, List.isEmpty_iff, List.all_eq_true,
    List.contains_iff_mem, decide_eq_true_eq] at h
  refine ⟨h.1.1, ?_, ?_⟩
  · intro g mem
    obtain ⟨⟨⟨⟨⟨name,perms,parents,rs,ps⟩,known⟩,less⟩,links⟩,directs⟩ := h.1.2 g mem
    exact ⟨name,perms,parents,rs,ps,known,less,links,directs⟩
  · intro modeled m mem owned
    exact ((h.2.resolve_left modeled) m mem).resolve_left (by simp [owned])

/-- Reachability depends solely on source names and inheritance edges. -/
inductive Reaches (gs : List Grant) : Grant → String → Prop where
  | self (g : Grant) : Reaches gs g g.source.name
  | via {g p : Grant} {name : String} (member : p ∈ gs)
      (edge : p.source.name ∈ g.source.parents) (rest : Reaches gs p name) : Reaches gs g name

variable {gs : List Grant} {ms : List Translation.Method} {g : Grant} {name : String}

private theorem step (h : ValidRow gs g) :
    name ∈ g.roles ↔ name = g.source.name ∨
      ∃ p ∈ gs, p.source.name ∈ g.source.parents ∧ name ∈ p.roles := by
  have links := h.links
  have agree := Iff.intro (links.1 name) (links.2 name)
  simpa [inherited, fromRoles, List.mem_flatMap, and_assoc] using agree

theorem reachable (h : Valid gs ms) (mem : g ∈ gs) :
    name ∈ g.roles ↔ Reaches gs g name := by
  constructor
  · suffices ∀ n, ∀ row ∈ gs, row.roles.length ≤ n → name ∈ row.roles → Reaches gs row name from
      this _ g mem (Nat.le_refl _)
    intro n
    induction n with
    | zero =>
      intro row _ bound hit
      simp_all
    | succ n ih =>
      intro row hr bound hit
      have valid := h.row row hr
      rcases (step valid).mp hit with eq | ⟨p, hp, edge, rest⟩
      · rw [eq]; exact .self _
      · have less := valid.smaller p (by simp [fromRoles, hp, edge])
        exact .via hp edge (ih p hp (by omega) rest)
  · intro path
    induction path with
    | self => exact (step (h.row _ mem)).mpr (.inl rfl)
    | via hp edge _ ih =>
      exact (step (h.row _ mem)).mpr (.inr ⟨_, hp, edge, ih hp⟩)

/-- Every effective permission has a declaring ancestor and every permission
    of a reachable ancestor is included, including the assigned role itself. -/
theorem permission (h : Valid gs ms) (mem : g ∈ gs) (a : String) :
    a ∈ g.permissions ↔ ∃ p ∈ gs, Reaches gs g p.source.name ∧ a ∈ p.source.permissions := by
  have perms := (h.row g mem).perms
  have agree := Iff.intro (perms.1 a) (perms.2 a)
  simpa [direct, fromRoles, List.mem_flatMap, and_assoc, reachable h mem] using agree

end SfCore.Roles
