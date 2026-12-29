import SfCore.BehaviorTrace
import SfCore.Audit

namespace BehaviorTraceTest
open SfCore BehaviorTrace

def start : Behavior.Edge := ⟨"queued","start","running"⟩
def retry : Behavior.Edge := ⟨"running","attempt","running"⟩
def finishJob : Behavior.Edge := ⟨"running","attempt","done"⟩
def job : Behavior.Spec :=
  ⟨"Job", ["queued","running","done"], "queued", ["done"], [start,retry,finishJob]⟩

def observed : Trace := ⟨"Job","1",[start,retry,retry,finishJob]⟩

example : Checked [job] [observed] := by decide +kernel
example : Checked [job] [⟨"Job","1",[start,retry]⟩,⟨"Job","2",[start,finishJob]⟩] := by decide +kernel
example : Checked [job,{job with service := "Other"}]
    [observed,{observed with service := "Other"}] := by decide +kernel
example : ¬ Checked [] [] := by decide +kernel
example : ¬ Checked [job] [] := by decide +kernel
example : ¬ Checked [job] [observed,observed] := by decide +kernel
example : ¬ Checked [job] [{observed with id := " "}] := by decide +kernel
example : ¬ Checked [job] [observed,⟨"Job","2",[]⟩] := by decide +kernel
example : ¬ Checked [job] [observed,{observed with service := "Other"}] := by decide +kernel
example : ¬ Checked [job,{job with service := "Other"}] [observed] := by decide +kernel
example : ¬ Checked [job] [⟨"Job","1",[start,finishJob]⟩] := by decide +kernel
-- All declared edges are present. Wrong initial state, broken joins,
-- undeclared events and steps after termination must still fail.
example : ¬ Checked [job] [observed,⟨"Job","2",[retry]⟩] := by decide +kernel
example : ¬ Checked [job] [⟨"Job","1",[start,retry,start,finishJob]⟩] := by decide +kernel
example : ¬ Checked [job] [⟨"Job","1",[start,retry,{retry with event := "skip"},finishJob]⟩] :=
  by decide +kernel
example : ¬ Checked [job] [⟨"Job","1",[start,finishJob,retry]⟩] := by decide +kernel

def pulse : Behavior.Edge := ⟨"up","tick","up"⟩
def clock : Behavior.Spec := ⟨"Clock",["up"],"up",[],[pulse]⟩
def twice : Trace := ⟨"Clock","counter",[pulse,pulse]⟩
def counter : LTS Nat Unit := ⟨0,fun s _ u => u = s + 1⟩
def projection : Behavior.Refinement counter clock where
  state := fun _ => "up"
  label := fun _ => "tick"
  initial := rfl
  preserves := by intros; decide +kernel

theorem backward : Backward projection := by
  intro s event target mem
  simp [projection,clock,pulse] at mem
  exact ⟨(),s+1,rfl,mem.1.symm,mem.2.symm⟩

def impl := ofLifts projection (by decide +kernel) backward

example (model : Behavior.Checked raw roots services [clock]) : Replayed impl [twice] :=
  replayed (sound model (by decide +kernel)) (.head _) backward

-- A one-shot implementation covers the same edge but cannot realize two
-- successive ticks. The old per-edge claim does not imply full replay.
def once : LTS Bool Unit := ⟨false,fun s _ u => s = false ∧ u = true⟩
def limited : Behavior.Implementation clock where
  State := Bool
  Action := Unit
  program := once
  projection := {
    state := fun _ => "up"
    label := fun _ => "tick"
    initial := rfl
    preserves := by intros; decide +kernel }
  covers := by
    intro edge mem
    obtain rfl := List.mem_singleton.mp mem
    exact ⟨false,(),true,[],.done _,⟨rfl,rfl⟩,rfl⟩

example : limited.Conforms := limited.sound (by decide +kernel)
example : ¬ Lifts limited := by
  intro lift
  obtain ⟨_,_,step,_⟩ := lift true "tick" "up" (by decide +kernel)
  exact Bool.noConfusion step.1

example : ¬ Replayed limited [twice] := by
  intro replay
  obtain ⟨_,_,_,path,_⟩ := replay twice (.head _) rfl
  cases path with
  | next first tail =>
    cases tail with
    | next second _ => exact Bool.noConfusion (first.2.symm.trans second.1)

#guard read? r#"[{"service":"Clock","id":"counter","steps":[
  {"source":"up","event":"tick","target":"up"},
  {"target":"up","event":"tick","source":"up"}]}]"# == some [twice]
#guard read? r#"[{"Service":"A","id":"1","steps":[]}]"# == none
#guard read? r#"[{"service":"A","id":"1","steps":[],"extra":0}]"# == none
#guard read? r#"[{"service":"A","id":"1","id":"2","steps":[]}]"# == none
#guard read? r#"[{"service":"A","id":"1","steps":null}]"# == none
#guard read? r#"[{"service":"A","id":1,"steps":[]}]"# == none
#guard read? r#"[{"service":"A","id":"1","steps":[{"source":"s","event":"e"}]}]"# == none
#guard read? r#"[{"service":"A","id":"1","steps":[{"source":"s","event":"e","target":"t","x":0}]}]"# == none
#guard read? "[] []" == none

end BehaviorTraceTest
#audit_sfcore
