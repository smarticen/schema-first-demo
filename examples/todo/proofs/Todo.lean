import Application

/-!
Successful writes for one Todo ID, and events processed during one audit
actor lifetime. The audit actor can miss a committed insert if notifyCreated
times out. Reads and failed requests are unobserved.
-/
open SfCore Behavior

namespace Todo

def contract := Behavior.named Application.behaviors "todo.v1.TodoService" (by decide +kernel)

/-- The immutable fields copied into the audit event. -/
structure Creation where
  id : String
  createdAt : Nat

-- The model starts after validation and title normalization.
structure Item where
  creation : Creation
  title : String
  content : String
  completed : Bool

/-- Only masked fields are present. In particular, writing false differs
    from leaving completed out of the mask. -/
structure Patch where
  title : Option String
  content : Option String
  completed : Option Bool
  selected : title.isSome ∨ content.isSome ∨ completed.isSome

def merge (x : Item) (p : Patch) : Item :=
  { x with title := p.title.getD x.title, content := p.content.getD x.content,
           completed := p.completed.getD x.completed }

inductive State where
  | absent
  | active (row : Item)
  | deleted (row : Item)

inductive Action where
  | create (row : Item)
  | update (patch : Patch)
  | delete

-- Update and soft delete both require status = ACTIVE in todo.sql.
inductive Move : State → Action → State → Prop where
  | create (x) : Move .absent (.create x) (.active x)
  | update (x p) : Move (.active x) (.update p) (.active (merge x p))
  | delete (x) : Move (.active x) .delete (.deleted x)

def program : LTS State Action := ⟨.absent, Move⟩

theorem masked_update {x y : Item} {p : Patch}
    (write : program.step (.active x) (.update p) (.active y)) :
    y.creation = x.creation ∧ (p.title = none → y.title = x.title) ∧
    (p.content = none → y.content = x.content) ∧
    (p.completed = none → y.completed = x.completed) := by
  cases write
  simp (config := {contextual := true}) [merge]

def activeName (completed : Bool) := if completed then "completed" else "open"

def updateName : Option Bool → String
  | none => "UpdateTodo.edit"
  | some true => "UpdateTodo.complete"
  | some false => "UpdateTodo.reopen"

def phase : State → String
  | .absent => "absent"
  | .active x => activeName x.completed
  | .deleted _ => "deleted"

def event : Action → String
  | .create x => if x.completed then "CreateTodo.completed" else "CreateTodo.open"
  | .update p => updateName p.completed
  | .delete => "DeleteTodo"

def projection : Refinement program contract where
  state := phase
  label := event
  initial := rfl
  preserves := by
    intro s a t step
    cases step with
    | create x | delete x =>
      simp only [phase, event]
      cases x.completed <;> decide +kernel
    | update x p =>
      change Edge.mk (activeName x.completed) (updateName p.completed)
        (activeName (p.completed.getD x.completed)) ∈ contract.edges
      cases x.completed <;> cases p.completed with
      | none => decide +kernel
      | some b => cases b <;> decide +kernel

def sample : Creation := ⟨"0193c975-3c00-7000-8000-000000000001", 1⟩

-- Create a row, then try deletion or a content edit. The mask can leave
-- completed untouched, clear it or set it, regardless of its prior value.
def writes (done : Bool) : List (Witness program) :=
  let x : Item := ⟨sample, "Buy milk", "", done⟩
  let path : Software.Run program program.init [.create x] (.active x) :=
    .next (Move.create x) (.done _)
  [⟨_, _, _, [], .done _, Move.create x⟩, ⟨_, _, _, _, path, Move.delete x⟩] ++
    [none, some false, some true].map fun flag =>
      let p : Patch := ⟨none, some "Two cartons", flag, .inr (.inl rfl)⟩
      ⟨_, _, _, _, path, Move.update x p⟩

end Todo

def Refinements.«todo.v1.TodoService» : Implementation Todo.contract where
  State := Todo.State
  Action := Todo.Action
  program := Todo.program
  projection := Todo.projection
  covers := Witness.covers Todo.projection (Todo.writes false ++ Todo.writes true) (by decide +kernel)

namespace Audit

def contract := Behavior.named Application.behaviors "audit.v1.AuditService" (by decide +kernel)

-- Track the processed snapshots, newest first. The uint64 ordinal can
-- wrap, so testing it for zero would misclassify a nonempty log.
structure State where
  ordinal : UInt64
  log : List Todo.Creation

def append (s : State) (e : Todo.Creation) : State := ⟨s.ordinal + 1, e :: s.log⟩

def program : LTS State Todo.Creation := ⟨⟨0, []⟩, fun s e t => t = append s e⟩

theorem recorded {s t : State} {events : List Todo.Creation}
    (run : Software.Run program s events t) :
    t.log = events.reverse ++ s.log ∧ t.ordinal = s.ordinal + UInt64.ofNat events.length := by
  induction run with
  | done => simp
  | next step _ ih =>
    cases step
    refine ⟨by simpa [append] using ih.1, ?_⟩
    rw [ih.2, List.length_cons, UInt64.ofNat_add, UInt64.ofNat_one]
    simp only [append, UInt64.add_assoc, UInt64.add_comm 1]

def phase (empty : Bool) := if empty then "empty" else "nonempty"
def event := "todo.v1.TodoCreatedEvent"

def projection : Refinement program contract where
  state := fun s => phase s.log.isEmpty
  label := fun _ => event
  initial := rfl
  preserves := by
    intro s e t step
    cases step
    change Edge.mk (phase s.log.isEmpty) event (phase false) ∈ contract.edges
    cases s.log.isEmpty <;> decide +kernel

def deliveries : List (Witness program) :=
  let a := Todo.sample
  let b : Todo.Creation := ⟨"0193c975-3c00-7000-8000-000000000002", 2⟩
  let first := append program.init a
  [⟨program.init, a, first, [], .done _, rfl⟩,
   ⟨first, b, append first b, [a], .next rfl (.done _), rfl⟩]

end Audit

def Refinements.«audit.v1.AuditService» : Implementation Audit.contract where
  State := Audit.State
  Action := Todo.Creation
  program := Audit.program
  projection := Audit.projection
  covers := Witness.covers Audit.projection Audit.deliveries (by decide +kernel)

-- Every masked update starts from the current row. The trace omits
-- field values, so one valid payload per operation suffices.
open Todo in
theorem Replays.«todo.v1.TodoService» :
    BehaviorTrace.Lifts Refinements.«todo.v1.TodoService» := by
  change BehaviorTrace.Backward projection
  intro s label target mem
  cases s with
  | absent =>
    simp [projection, phase, contract, Behavior.named, Application.behaviors] at mem
    rcases mem with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Move.create ⟨sample,"Buy milk","",false⟩,rfl,rfl⟩
    · exact ⟨_,_,Move.create ⟨sample,"Buy milk","",true⟩,rfl,rfl⟩
  | active x =>
    let edit : Patch := ⟨none, some "Two cartons", none, .inr (.inl rfl)⟩
    let set (v : Bool) : Patch := ⟨none, none, some v, .inr (.inr rfl)⟩
    cases done : x.completed <;>
      simp [projection, phase, activeName, done, contract, Behavior.named, Application.behaviors] at mem
    all_goals
      rcases mem with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
      · exact ⟨_,_,Move.update x edit,rfl,by simp [projection, phase, merge, edit, activeName, done]⟩
      · exact ⟨_,_,Move.update x (set true),rfl,rfl⟩
      · exact ⟨_,_,Move.update x (set false),rfl,rfl⟩
      · exact ⟨_,_,Move.delete x,rfl,rfl⟩
  | deleted =>
    simp [projection, phase, contract, Behavior.named, Application.behaviors] at mem

open Audit in
theorem Replays.«audit.v1.AuditService» :
    BehaviorTrace.Lifts Refinements.«audit.v1.AuditService» := by
  change BehaviorTrace.Backward projection
  intro s label target mem
  simp [projection, phase, contract, Behavior.named, Application.behaviors] at mem
  rcases mem with ⟨_,rfl,rfl⟩ | ⟨_,rfl,rfl⟩ <;>
    exact ⟨Todo.sample,append s Todo.sample,rfl,rfl,rfl⟩
