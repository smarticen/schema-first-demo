import SfCore.Flow

/-!
# Draining a linear pipeline

A move is atomic in this model. A running job can finish, or hand its result
to a stage with room. No claim about user handlers, scheduling fairness or a
concrete runtime follows without an implementation refinement argument.
-/
namespace SfCore.FlatPipeline

variable {p : FlatPipeline} {x y : Load} {a b : Nat}

def Idle (p : FlatPipeline) (x : Load) : Prop :=
  ∀ i, i < p.stages.length → x i = (0,0)

theorem Idle.zero (idle : Idle p x) (f : Nat → Nat × Nat → Nat)
    (hf : ∀ n, f n (0,0) = 0) : tally f p.stages x = 0 := by
  unfold Idle at idle
  generalize p.stages = stages at *
  induction stages generalizing x with
  | nil => rfl
  | cons _ tail ih =>
    have h0 := idle 0 (by simp)
    have h := ih (x := fun j => x (j+1)) (fun i hi => idle (i+1) (by simpa))
    simp only [tally, h0, hf, Nat.zero_add, h]

theorem Idle.count_zero (idle : Idle p x) : occupancy p.stages x = 0 :=
  idle.zero _ (fun _ => rfl)

/-- If a job is running at the last busy stage, its successor has a free
    queue slot or the stage is the final one. If only queued jobs are present,
    at least one worker is free. No admission or failure is needed. -/
theorem Safe.progress (h : p.Safe) (busy : ¬Idle p x) :
    ∃ y b, Advance p x y b := by
  let active := (List.range p.stages.length).filter fun j => decide (x j ≠ (0,0))
  have mem (i : Nat) : i ∈ active ↔ i < p.stages.length ∧ x i ≠ (0,0) := by
    simp [active]
  cases max : active.max? with
  | none =>
    have hnil := List.max?_eq_none_iff.mp max
    exfalso
    apply busy
    intro i hi
    apply Decidable.byContradiction; intro ne
    have := (mem i).mpr ⟨hi,ne⟩
    simp [hnil] at this
  | some i =>
    obtain ⟨present, greatest⟩ := List.max?_eq_some_iff.mp max
    obtain ⟨hi, job⟩ := (mem i).mp present
    have hs := List.getElem?_eq_getElem hi
    by_cases running : 0 < (x i).2
    · by_cases last : i+1 = p.stages.length
      · exact ⟨_, _, .finish hs last running⟩
      have ht := List.getElem?_eq_getElem (l := p.stages) (i := i+1) (by omega)
      have free : x (i+1) = (0,0) := by
        apply Decidable.byContradiction; intro ne
        have := greatest (i+1) ((mem _).mpr ⟨by omega,ne⟩)
        omega
      have room := (h.positive _ (List.mem_iff_getElem?.mpr ⟨_,ht⟩)).2
      exact ⟨_, _, .handoff hs ht (h.adjacent _ _ _ hs ht) running (by rw [free]; exact room)⟩
    · have workers := (h.positive _ (List.mem_iff_getElem?.mpr ⟨_,hs⟩)).1
      have queued : 0 < (x i).1 := by
        apply Decidable.byContradiction; intro hq
        exact job (Prod.ext (by change (x i).1 = 0; omega) (by change (x i).2 = 0; omega))
      exact ⟨_, _, .start hs queued (by omega)⟩

/-- A waiting job needs two steps at this stage and at every successor.
    A running job has already dispatched once. These are logical steps. -/
def cost (n : Nat) (v : Nat × Nat) : Nat := v.1 * (2*n+2) + v.2 * (2*n+1)

def effort := tally cost

theorem Idle.effort_zero (idle : Idle p x) : effort p.stages x = 0 :=
  idle.zero cost (by simp [cost])

private theorem less_one_mul {m : Nat} (h : 0 < m) (n : Nat) :
    (m-1)*n + n = m*n := by
  rw [← Nat.succ_mul]
  congr 1
  omega

/-- Independent of the order in which available stages are selected. -/
theorem Advance.decrease (step : Advance p x y b) :
    effort p.stages y + 1 = effort p.stages x := by
  unfold effort
  cases step with
  | @start i _ hs job _ =>
    have h := tally_put cost ((x i).1-1, (x i).2+1) hs x
    have lost := less_one_mul job (2*(p.stages.length - (i+1))+2)
    simp only [cost, Nat.succ_mul (x i).2] at h
    unfold dispatch
    omega
  | @handoff i _ _ hs ht _ job _ =>
    have h := tally_put cost ((x i).1, (x i).2-1) hs x
    let z := retire x i
    have k := tally_put cost ((z (i+1)).1+1, (z (i+1)).2) ht z
    have lost := less_one_mul job (2*(p.stages.length - (i+1))+1)
    obtain ⟨hi, _⟩ := List.getElem?_eq_some_iff.mp ht
    simp only [cost, Nat.succ_mul (z (i+1)).1] at h k
    unfold enqueue
    unfold z at k
    unfold retire at k ⊢
    omega
  | @finish i _ hs last job =>
    have h := tally_put cost ((x i).1, (x i).2-1) hs x
    have lost := less_one_mul job (2*(p.stages.length - (i+1))+1)
    simp only [cost] at h
    unfold retire
    omega

/-- Every internal step consumes one unit of finite effort. Even an arbitrary
    initial load cannot generate an infinite sequence of normal steps. -/
theorem no_infinite (p : FlatPipeline) (loads : Nat → Load) :
    ¬∀ i, ∃ k, Advance p (loads i) (loads (i+1)) k := by
  intro forever
  have remaining (i : Nat) : effort p.stages (loads i) + i = effort p.stages (loads 0) := by
    induction i with
    | zero => rfl
    | succ i ih =>
      obtain ⟨_, step⟩ := forever i
      have := step.decrease
      omega
  have := remaining (effort p.stages (loads 0) + 1)
  omega

/-- Finite schedules with no new admissions or failures. -/
inductive Advances (p : FlatPipeline) : Load → Load → Nat → Prop where
  | refl (x : Load) : Advances p x x 0
  | step {x y z : Load} {k n : Nat} (first : Advance p x y k)
      (rest : Advances p y z n) : Advances p x z (n+1)

theorem Advances.remaining {n : Nat} (steps : Advances p x y n) :
    effort p.stages y + n = effort p.stages x := by
  induction steps with
  | refl => rfl
  | step first _ ih =>
    have := first.decrease
    omega

theorem Advances.extend {n : Nat} (steps : Advances p x y n) (run : Run p x a b) :
    ∃ outcomes, Run p y a outcomes := by
  induction steps generalizing b with
  | refl => exact ⟨_, run⟩
  | step first _ ih => exact ih (.step run (.advance first))

/-- No normal step is enabled. This excludes both new arrivals and failures. -/
def Stopped (p : FlatPipeline) (x : Load) : Prop := ¬∃ y k, Advance p x y k

/-- Any maximal schedule drains at exactly the initial effort, independently
    of its choices of stages. An arbitrarily truncated prefix need not drain. -/
theorem Advances.maximal {n : Nat} (steps : Advances p x y n) (h : p.Safe)
    (done : n = effort p.stages x ∨ Stopped p y) :
    n = effort p.stages x ∧ Idle p y := by
  have remaining := steps.remaining
  have idle : Idle p y := by
    intro i hi
    apply Decidable.byContradiction
    intro busy
    have enabled := h.progress (x := y) (fun empty => busy (empty i hi))
    rcases done with elapsed | stopped
    · obtain ⟨_, _, step⟩ := enabled
      have := step.decrease
      omega
    · exact stopped enabled
  rw [idle.effort_zero, Nat.zero_add] at remaining
  exact ⟨remaining, idle⟩

/-- For a reachable load, every maximal normal continuation accounts for
    every admission. Earlier outcomes can include failures. -/
theorem Run.drain_all {n : Nat} (run : Run p x a b) (h : p.Safe) (steps : Advances p x y n)
    (done : n = effort p.stages x ∨ Stopped p y) :
    n = effort p.stages x ∧ Idle p y ∧ Run p y a a ∧ ∀ k, Run p y a k → k = a := by
  obtain ⟨length, idle⟩ := steps.maximal h done
  have count (k : Nat) (final : Run p y a k) : k = a := by
    simpa only [idle.count_zero, Nat.zero_add] using final.invariant.2
  obtain ⟨k, final⟩ := steps.extend run
  exact ⟨length, idle, count k final ▸ final, count⟩

/-- There exists a schedule draining the chain without any new entries or
    failures. By `Advances.remaining` no such schedule can exceed this length. -/
theorem Safe.drain (h : p.Safe) (x : Load) :
    ∃ y, Advances p x y (effort p.stages x) ∧ Idle p y := by
  generalize he : effort p.stages x = n
  induction n using Nat.strongRecOn generalizing x with
  | ind n ih =>
    by_cases idle : Idle p x
    · rw [← he, idle.effort_zero]
      exact ⟨x, .refl _, idle⟩
    obtain ⟨y, k, step⟩ := h.progress idle
    have drop := step.decrease
    obtain ⟨z, path, hz⟩ := ih (effort p.stages y) (by omega) y rfl
    rw [← he, ← drop]
    exact ⟨z, .step step path, hz⟩

/-- All outstanding jobs may complete. Earlier terminal outcomes may include
    failures. This property is about counts, not per-message delivery. -/
theorem Run.drain (run : Run p x a b) (h : p.Safe) :
    ∃ y, Advances p x y (effort p.stages x) ∧ Idle p y ∧ Run p y a a := by
  obtain ⟨y, path, idle⟩ := h.drain x
  exact ⟨y, path, idle, (run.drain_all h path (.inl rfl)).2.2.1⟩

end SfCore.FlatPipeline
