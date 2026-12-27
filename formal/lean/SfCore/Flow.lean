import SfCore.Certificate

/-!
# Coupled pipeline occupancy

Each vector entry is a pair of waiting and running counts. A transfer releases
a worker and enqueues one job at the next stage atomically. A failed job may
leave at any stage. Blocked producers outside the entry queue are not admitted.
The two numeric labels of Move count admissions and terminal outcomes.
-/
namespace SfCore.FlatPipeline

abbrev Load := Nat → Nat × Nat

def empty : Load := fun _ => (0, 0)

def put (x : Load) (i : Nat) (v : Nat × Nat) : Load :=
  fun j => if j = i then v else x j

def enqueue (x : Load) (i : Nat) : Load := put x i ((x i).1+1, (x i).2)
def dispatch (x : Load) (i : Nat) : Load := put x i ((x i).1-1, (x i).2+1)
def retire (x : Load) (i : Nat) : Load := put x i ((x i).1, (x i).2-1)

/-- Internal progress without admission or failure. The index counts completions. -/
inductive Advance (p : FlatPipeline) : Load → Load → Nat → Prop where
  | start {x : Load} {i : Nat} {s : FlatStage}
      (stage : p.stages[i]? = some s) (job : 0 < (x i).1) (worker : (x i).2 < s.parallelism) :
      Advance p x (dispatch x i) 0
  | handoff {x : Load} {i : Nat} {s t : FlatStage}
      (stage : p.stages[i]? = some s) (next : p.stages[i+1]? = some t)
      (typed : s.output = t.input) (job : 0 < (x i).2) (space : (x (i+1)).1 < t.capacity) :
      Advance p x (enqueue (retire x i) (i+1)) 0
  | finish {x : Load} {i : Nat} {s : FlatStage}
      (stage : p.stages[i]? = some s) (last : i+1 = p.stages.length) (job : 0 < (x i).2) :
      Advance p x (retire x i) 1

inductive Move (p : FlatPipeline) : Load → Load → Nat → Nat → Prop where
  | enter {x : Load} {s : FlatStage}
      (stage : p.stages[0]? = some s) (space : (x 0).1 < s.capacity) :
      Move p x (enqueue x 0) 1 0
  | advance {x y : Load} {b : Nat} (transition : Advance p x y b) : Move p x y 0 b
  | fail {x : Load} {i : Nat} {s : FlatStage}
      (stage : p.stages[i]? = some s) (job : 0 < (x i).2) :
      Move p x (retire x i) 0 1

inductive Run (p : FlatPipeline) : Load → Nat → Nat → Prop where
  | init : Run p empty 0 0
  | step {x y : Load} {a b da db : Nat}
      (past : Run p x a b) (move : Move p x y da db) :
      Run p y (a+da) (b+db)

variable {p : FlatPipeline} {x y : Load} {xs : List FlatStage} {i a b : Nat} {s : FlatStage}

private theorem Admissible.update (h : Admissible xs x) (hs : xs[i]? = some s)
    {q w : Nat} (ok : s.Reachable q w) : Admissible xs (put x i (q,w)) := by
  intro j t ht
  by_cases he : j = i
  · subst j
    rw [hs] at ht
    cases ht
    simpa [put] using ok
  · simpa [put, he] using h j t ht

private theorem Admissible.add (h : Admissible xs x) (hs : xs[i]? = some s)
    (space : (x i).1 < s.capacity) : Admissible xs (enqueue x i) :=
  h.update hs (.accept (h i s hs) space)

private theorem Admissible.remove (h : Admissible xs x) (hs : xs[i]? = some s)
    (job : 0 < (x i).2) : Admissible xs (retire x i) := by
  apply h.update hs
  apply FlatStage.Reachable.finish
  rw [Nat.sub_add_cancel job]
  exact h i s hs

theorem Move.preserves (step : Move p x y a b) (h : Admissible p.stages x) :
    Admissible p.stages y := by
  cases step with
  | enter hs space => exact h.add hs space
  | fail hs job => exact h.remove hs job
  | advance transition =>
    cases transition with
    | start hs job worker =>
      apply h.update hs
      apply FlatStage.Reachable.start _ worker
      rw [Nat.sub_add_cancel job]
      exact h _ _ hs
    | handoff hs ht _ job space =>
      apply (h.remove hs job).add ht
      simpa [retire, put] using space
    | finish hs _ job => exact h.remove hs job


/-- A point update modifies exactly one term in an index-dependent sum. -/
theorem tally_put (cost : Nat → Nat × Nat → Nat) (v : Nat × Nat) (hx : xs[i]? = some s)
    (load : Load) :
    tally cost xs (put load i v) + cost (xs.length - (i+1)) (load i) =
      tally cost xs load + cost (xs.length - (i+1)) v := by
  induction xs generalizing load i with
  | nil => simp at hx
  | cons head tail ih =>
    cases i with
    | zero =>
      simp [tally, put]
      omega
    | succ i =>
      have h := ih (i := i) hx (fun j => load (j+1))
      simp [tally, put] at h ⊢
      rw [Nat.add_assoc, Nat.add_assoc _ (tally cost tail (fun j => load (j+1)))]
      exact congrArg (fun k => cost tail.length (load 0) + k) h

private theorem occupancy_put (v : Nat × Nat) (hx : xs[i]? = some s) (load : Load) :
    occupancy xs (put load i v) + ((load i).1 + (load i).2) =
      occupancy xs load + (v.1 + v.2) :=
  tally_put (fun _ v => v.1 + v.2) v hx load

/-- No jobs are created by dispatch or transfer. Retirement happens once
    per terminal event. These counts say nothing about message identity. -/
theorem Move.balance (step : Move p x y a b) :
    occupancy p.stages y + b = occupancy p.stages x + a := by
  cases step with
  | enter hs _ =>
    have h := occupancy_put ((x 0).1+1, (x 0).2) hs x
    unfold enqueue
    omega
  | @fail i _ hs job =>
    have h := occupancy_put ((x i).1, (x i).2-1) hs x
    unfold retire
    omega
  | advance transition =>
    cases transition with
    | @start i _ hs job _ =>
      have h := occupancy_put ((x i).1-1, (x i).2+1) hs x
      unfold dispatch
      omega
    | @handoff i _ _ hs ht _ job _ =>
      have h := occupancy_put ((x i).1, (x i).2-1) hs x
      let z := retire x i
      have k := occupancy_put ((z (i+1)).1+1, (z (i+1)).2) ht z
      change occupancy p.stages (enqueue z (i+1)) + 0 = _
      unfold enqueue
      unfold z retire at k ⊢
      omega
    | @finish i _ hs _ job =>
      have h := occupancy_put ((x i).1, (x i).2-1) hs x
      unfold retire
      omega

private theorem empty_count (xs : List FlatStage) : occupancy xs empty = 0 := by
  induction xs with
  | nil => rfl
  | cons _ _ ih => exact Nat.zero_add _ |>.trans ih

/-- The only hypothesis is a run from empty. Per-stage bounds are proved,
    not supplied by the caller. -/
theorem Run.invariant (run : Run p x a b) :
    Admissible p.stages x ∧ occupancy p.stages x + b = a := by
  induction run with
  | init => exact ⟨fun _ _ _ => .empty, by rw [empty_count]⟩
  | step _ move ih =>
    have balance := move.balance
    exact ⟨move.preserves ih.1, by have := ih.2; omega⟩

theorem Run.bound (run : Run p x a b) :
    occupancy p.stages x ≤ budget p.stages ∧ b ≤ a ∧ a ≤ b + budget p.stages := by
  obtain ⟨h, balance⟩ := run.invariant
  have limit := occupancy_le_budget h
  omega

/-- Every checked pipeline can accept its first job from the empty state. -/
theorem Safe.first_entry (h : p.Safe) : Run p (enqueue empty 0) 1 0 := by
  have len := h.nontrivial
  have h0 := List.getElem?_eq_getElem (l := p.stages) (i := 0) (by omega)
  exact .step .init (.enter h0 (h.positive _ (List.mem_iff_getElem?.mpr ⟨0,h0⟩)).2)

/-- The first stage can dispatch the job and hand it off to the second. -/
theorem Safe.first_handoff (h : p.Safe) :
    ∃ load, Run p load 1 0 ∧ load 0 = (0,0) ∧ load 1 = (1,0) := by
  have len := h.nontrivial
  have h0 := List.getElem?_eq_getElem (l := p.stages) (i := 0) (by omega)
  have h1 := List.getElem?_eq_getElem (l := p.stages) (i := 1) (by omega)
  have pos0 := h.positive _ (List.mem_iff_getElem?.mpr ⟨0,h0⟩)
  have pos1 := h.positive _ (List.mem_iff_getElem?.mpr ⟨1,h1⟩)
  have started : Run p (dispatch (enqueue empty 0) 0) 1 0 :=
    .step h.first_entry (.advance (.start h0 (Nat.zero_lt_succ 0) pos0.1))
  exact ⟨_, .step started (.advance (.handoff h0 h1 (h.adjacent 0 _ _ h0 h1) (Nat.zero_lt_succ 0)
    pos1.2)), rfl, rfl⟩

end SfCore.FlatPipeline
