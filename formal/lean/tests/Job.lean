import Application

/-! Prove an implementation against the actual table certified from
    behavior/v1/behavior.proto, without restating the transition table. -/
namespace Job
open SfCore Behavior

def contract : Spec :=
  Behavior.named Application.behaviors "behavior.v1.JobService" (by decide +kernel)

theorem valid : contract.Valid :=
  named_valid Application.behaviorsChecked "behavior.v1.JobService" (by decide +kernel)

inductive State where
  | queued (failures : Nat)
  | running (failures : Nat)
  | done
  | cancelled

inductive Action where
  | start | cancel | retry | succeed

inductive Move : State → Action → State → Prop where
  | start (n) : Move (.queued n) .start (.running n)
  | cancel (n) : Move (.queued n) .cancel .cancelled
  | retry (n) : Move (.running n) .retry (.queued (n+1))
  | succeed (n) : Move (.running n) .succeed .done

def program : LTS State Action := ⟨.queued 0, Move⟩

def implementation : Refinement program contract where
  state
    | .queued _ => "queued"
    | .running _ => "running"
    | .done => "done"
    | .cancelled => "cancelled"
  label
    | .start => "start"
    | .cancel => "cancel"
    | .retry | .succeed => "attempt"
  initial := rfl
  preserves := by
    intro s e t h
    cases h <;> simp [contract, Behavior.named, Application.behaviors]

theorem conforms {s : State} {es : List Action} (run : Software.Run program program.init es s) :
    implementation.state s ∈ contract.states ∧
    Software.Run contract.machine contract.initial (es.map implementation.label) (implementation.state s) :=
  ⟨implementation.stateInvariant valid run, implementation.project run⟩

theorem cancelled_stops : ¬ ∃ e t, program.step .cancelled e t :=
  implementation.terminal (s := .cancelled) valid (by decide +kernel)

def witnesses : List (Witness program) := [
  ⟨.queued 0, .start, .running 0, [], .done _, Move.start 0⟩,
  ⟨.queued 0, .cancel, .cancelled, [], .done _, Move.cancel 0⟩,
  ⟨.running 0, .retry, .queued 1, [.start], .next (Move.start 0) (.done _), Move.retry 0⟩,
  ⟨.running 0, .succeed, .done, [.start], .next (Move.start 0) (.done _), Move.succeed 0⟩]

end Job

def Refinements.«behavior.v1.JobService» : SfCore.Behavior.Implementation Job.contract where
  State := Job.State
  Action := Job.Action
  program := Job.program
  projection := Job.implementation
  covers := SfCore.Behavior.Witness.covers Job.implementation Job.witnesses (by decide +kernel)

-- Either outcome of an attempt is available at every retry count.
open Job Refinements in
theorem Replays.«behavior.v1.JobService» :
    SfCore.BehaviorTrace.Lifts «behavior.v1.JobService» := by
  change SfCore.BehaviorTrace.Backward implementation
  intro s label target mem
  cases s <;> simp [implementation, contract, SfCore.Behavior.named, Application.behaviors] at mem
  case queued n =>
    rcases mem with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Move.start n,rfl,rfl⟩
    · exact ⟨_,_,Move.cancel n,rfl,rfl⟩
  case running n =>
    rcases mem with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Move.succeed n,rfl,rfl⟩
    · exact ⟨_,_,Move.retry n,rfl,rfl⟩
