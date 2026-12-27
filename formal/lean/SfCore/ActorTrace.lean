import SfCore.Mailboxes

/-!
# Single-writer commit, per-shard state and finite mailbox observations

Each completed call has one linearization point. A parked producer waiting for
space has no receipt at this point. Queue occupancy is modeled separately by
`Mailboxes.serial`. The transition function, input and state validators are
application parameters. State and replies here are immutable values.
-/
namespace SfCore.ActorTrace
open Translation

inductive Failure where
  | invalid | failed | cancelled | full | closed
  deriving DecidableEq

def Failure.code : Failure → Nat
  | .invalid => 1
  | .failed => 2
  | .cancelled => 3
  | .full => 4
  | .closed => 5

inductive Attempt (C : Type) where
  | deliver (cmd : C)
  | cancel (cmd : C)
  | full
  | closed

def allowed {C : Type} (box : Mailbox) : Attempt C → Bool
  | .full => !box.block
  | _ => true

/-- UTF-8 octets in wire order, using the 64-bit FNV-1a arithmetic exercised
    by both backends. Keys sharing a shard share its state. -/
def digest (bytes : List Nat) : Nat :=
  bytes.foldl (fun h b => (Nat.xor h b * 1099511628211) % 18446744073709551616)
    14695981039346656037

def slot (box : Mailbox) (bytes : List Nat) : Nat := digest bytes % box.shards

structure Rules (S C : Type) where
  initial : S
  key : C → List Nat
  accept : C → Bool
  update : S → C → Option S
  validate : S → Bool

variable {S C : Type} (r : Rules S C) (box : Mailbox)

abbrev State (S : Type) := Nat → S

def address : Attempt C → Nat
  | .deliver cmd | .cancel cmd => slot box (r.key cmd)
  | .full | .closed => 0

def resolve (prior : S) : Attempt C → Except Failure S
  | .full => .error .full
  | .closed => .error .closed
  | .cancel _ => .error .cancelled
  | .deliver cmd =>
    if r.accept cmd then
      match r.update prior cmd with
      | none => .error .failed
      | some draft => if r.validate draft then .ok draft else .error .invalid
    else .error .invalid

def applyReply (prior : State S) (atShard : Nat) : Except Failure S → State S
  | .error _ => prior
  | .ok next => fun i => if i = atShard then next else prior i

def step (prior : State S) (a : Attempt C) : Except Failure S × State S :=
  let i := address r box a
  let reply := resolve r (prior i) a
  (reply, applyReply prior i reply)

variable {prior : State S} {a : Attempt C}

theorem rollback {failure : Failure} (h : (step r box prior a).1 = .error failure) :
    (step r box prior a).2 = prior := by
  simp only [step] at h ⊢
  rw [h]
  rfl

theorem isolated {i : Nat} (other : i ≠ address r box a) :
    (step r box prior a).2 i = prior i := by
  simp only [step]
  cases resolve r _ a <;> simp [applyReply, other]

theorem committed {next : S} (h : (step r box prior a).1 = .ok next) :
    (step r box prior a).2 (address r box a) = next ∧ r.validate next = true := by
  simp only [step] at h ⊢
  rw [h]
  refine ⟨by simp [applyReply], ?_⟩
  cases a <;> simp [resolve] at h
  split at h <;> try contradiction
  split at h <;> try contradiction
  split at h <;> try contradiction
  cases h
  assumption

theorem preserves (initial : ∀ i, r.validate (prior i) = true) (i : Nat) :
    r.validate ((step r box prior a).2 i) = true := by
  by_cases here : i = address r box a
  · subst i
    cases h : (step r box prior a).1 with
    | error _ => rw [rollback r box h]; apply initial
    | ok next =>
      obtain ⟨eq, valid⟩ := committed r box h
      rw [eq]
      exact valid
  rw [isolated r box here]
  apply initial

def replay (s : State S) : List (Attempt C) → List (Except Failure S)
  | [] => []
  | a :: rest =>
    let (reply, next) := step r box s a
    reply :: replay next rest

/-- The receipt projection is fixed before observing the applications. -/
def observe {A : Type} (view : S → A) (empty : A) (calls : List (Attempt C)) : List (Nat × A) :=
  (replay r box (fun _ => r.initial) calls).map fun reply =>
    match reply with
    | .ok s => (0, view s)
    | .error reason => (reason.code, empty)

def check {A : Type} [DecidableEq A] (view : S → A) (empty : A) (calls : List (Attempt C))
    (rows : List (Nat × A)) : Bool :=
  !calls.isEmpty && calls.all (allowed box) && decide (observe r box view empty calls = rows)

theorem agree {A : Type} [DecidableEq A] {view : S → A} {empty : A} {calls : List (Attempt C)}
    {left right : List (Nat × A)}
    (a : check r box view empty calls left = true)
    (b : check r box view empty calls right = true) : left = right := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq] at a b
  exact a.2.symm.trans b.2

end SfCore.ActorTrace
