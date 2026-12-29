import Implementation

/-! These specifications are compiled before the extracted code. -/
open SfCore

namespace Rules

-- The notification attempt must follow a successful insert. A missing
-- event bus can suppress delivery, but cannot undo the committed write.
def shouldNotify : Decision.Model Refinements.«todo.v1.TodoService» (Bool × Bool) Bool where
  expected := fun x => decide (x.1 = true ∧ x.2 = true)
  Context := Bool × Bool × Todo.Item
  input := fun (committed,bus,_) => (committed,bus)
  effect := fun (committed,bus,x) notify =>
    if notify || (committed && !bus) then
      some (Todo.State.absent, Todo.Action.create x, Todo.State.active x)
    else none
  step := by
    rintro ⟨ok,bus,x⟩ s a t h
    cases ok <;> cases bus <;> cases h <;> exact Todo.Move.create _
  nonempty := ⟨(true,true,⟨Todo.sample,"task","",false⟩),_,_,_,rfl⟩

def nextOrdinal : Decision.Model Refinements.«audit.v1.AuditService» UInt64 UInt64 where
  expected := fun n => n + 1
  Context := Audit.State × Todo.Creation
  input := fun (s,_) => s.ordinal
  effect := fun (s,e) n => some (s, e, (⟨n, e :: s.log⟩ : Audit.State))
  step := by
    rintro ⟨s,e⟩ _ _ _ h
    cases h
    rfl
  nonempty := ⟨(Audit.program.init,Todo.sample),_,_,_,rfl⟩

end Rules
