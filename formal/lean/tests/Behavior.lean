import SfCore.Behavior
import SfCore.Audit

namespace BehaviorTests
open SfCore Behavior

-- Branching on the same event and retry cycles are both legal.
def job : Spec :=
  ⟨"Job", ["ready","done"], "ready", ["done"],
    [⟨"ready","attempt","ready"⟩,⟨"ready","attempt","done"⟩]⟩

example : job.Valid := by decide +kernel
example : ¬({job with initial := "missing"} : Spec).Valid := by decide +kernel
example : ¬({job with terminal := []} : Spec).Valid := by decide +kernel
example : ¬({job with terminal := ["ready","done"]} : Spec).Valid := by decide +kernel
example : ¬({job with states := "lost" :: job.states, terminal := ["lost","done"]} : Spec).Valid :=
  by decide +kernel
example : ¬({job with edges := job.edges ++ [⟨"ready","run","bad"⟩]} : Spec).Valid :=
  by decide +kernel
example : ¬({job with edges := job.edges ++ job.edges} : Spec).Valid := by decide +kernel
example : ¬({job with edges := [⟨"ready","","done"⟩]} : Spec).Valid := by decide +kernel

example : ¬({job with edges := [⟨"ready","attempt　","done"⟩]} : Spec).Valid := by decide +kernel
example : ¬(Spec.mk "S" [" open"] " open" [" open"] []).Valid := by decide +kernel
example : (Spec.mk "S" ["运行 中"] "运行 中" [] [⟨"运行 中","tick","运行 中"⟩]).Valid := by decide +kernel

-- An infinite-state example. No state table or bound on the trace is needed.
def counter : LTS Nat Nat := ⟨0, fun s e t => e = s ∧ t = s+1⟩

example (d : DeploymentUnit) : Bisimilar counter (Software.observed counter d) :=
  Software.bisimilar counter d

example (d : DeploymentUnit) (i : Nat) :
    ∃ c, Step (Software.compile counter d) (Software.idle i) .tau c ∧
      Step (Software.compile counter d) c (.output 0 i) (Software.idle (i+1)) :=
  ((Software.infinite_run counter d id id).mp ⟨rfl,fun _ => ⟨rfl,rfl⟩⟩).2 i

-- A successful attempt closes the job. The implementation keeps an
-- unbounded retry count and distinguishes the outcomes of an attempt.
inductive Attempt where
  | retry | finish

def implementation : LTS (Option Nat) Attempt where
  init := some 0
  step := fun s e t => ∃ n, s = some n ∧ t = match e with
    | .retry => some (n+1)
    | .finish => none

def jobProjection : Refinement implementation job where
  state := fun s => if s.isSome then "ready" else "done"
  label := fun _ => "attempt"
  initial := rfl
  preserves := by
    rintro _ e _ ⟨n,rfl,rfl⟩
    cases e <;> simp [job]

def contracts : List Spec := [{job with service := "Other"}, job]
def selected := Behavior.named contracts "Job" (by decide +kernel)

example : selected.service = "Job" := named_service contracts "Job" _
example : selected ∈ contracts := named_mem contracts "Job" _
example : (contracts.find? (fun b => b.service == "Missing")).isSome = false := by decide +kernel

-- Finish is witnessed after a real retry. Attempt has no DecidableEq instance.
def retries : List (Witness implementation) := [
  ⟨some 0, .retry, some 1, [], .done _, ⟨0,rfl,rfl⟩⟩,
  ⟨some 1, .finish, none, [.retry], .next ⟨0,rfl,rfl⟩ (.done _), ⟨1,rfl,rfl⟩⟩]

example : ¬ (∀ edge ∈ job.edges, edge ∈ (retries.take 1).map (Witness.project jobProjection)) :=
  by decide +kernel

def worker : Implementation selected where
  State := Option Nat
  Action := Attempt
  program := implementation
  projection := jobProjection
  covers := Witness.covers jobProjection retries (by decide +kernel)

example (check : Checked raw roots services contracts) : worker.Conforms :=
  Implementation.sound worker (named_valid check "Job" (by decide +kernel))

example : ∃ es t, Software.Run implementation (some 0) es t ∧ jobProjection.state t = "done" :=
  ((worker.sound (by decide +kernel)).states "done").mp (by decide +kernel)

example (es : List Attempt) (t : Option Nat) (run : Software.Run implementation (some 0) es t) :
    Software.Run job.machine "ready" (es.map jobProjection.label) (jobProjection.state t) :=
  (worker.sound (by decide +kernel)).traces es t run

example (es : List Attempt) (t : Option Nat)
    (run : Software.Run implementation (some 0) es t) :
    jobProjection.state t ∈ job.states :=
  jobProjection.stateInvariant (by decide +kernel) run

example : ¬ ∃ e t, implementation.step none e t :=
  jobProjection.terminal (s := none) (by decide +kernel) (by decide +kernel)

-- The implementation can keep retrying forever. Its unbounded counter
-- still projects onto an infinite execution through a finite control graph.
example (d : DeploymentUnit) :
    ∃ (cfg : Nat → Software.Store String String) (tr : Nat → ObsEvent String),
      cfg 0 = initConfig (Software.compile job.machine d) ∧
      (∀ n, Step (Software.compile job.machine d) (cfg n) (tr n) (cfg (n+1))) ∧
      ∀ i, cfg (i*2) = Software.idle "ready" ∧ tr (i*2+1) = .output 0 "attempt" :=
  jobProjection.infinite d some (fun _ => .retry) rfl (fun i => ⟨i,rfl,rfl⟩)

end BehaviorTests
#audit_sfcore
