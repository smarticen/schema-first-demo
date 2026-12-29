import Application

/-!
The observed units are individual rows, requests, transactions and refresh
runs. They deliberately hide input validation, authorization, scheduling and
failed writes to the store. Each backward proof chooses concrete parameters
for the next observed step from *any* matching concrete state.
-/
open SfCore Behavior BehaviorTrace

namespace Versioned

-- Space, MetaSchema and WikiPage use optimistic locking in their generated
-- SQL. Track a single ID after creation defaults, with a natural-number
-- version for successful writes. The label is the space name or row title.
structure Row where
  id : String
  version : Nat
  label : String

inductive State where
  | absent
  | active (row : Row)
  | deleted (row : Row)

inductive Action where
  | create (row : Row)
  | update (expected : Nat) (label : String)
  | delete

inductive Write : State → Action → State → Prop where
  | create (x) : Write .absent (.create x) (.active x)
  | update (x label) : Write (.active x) (.update x.version label)
      (.active { x with version := x.version + 1, label := label })
  | delete (x) : Write (.active x) .delete (.deleted x)

def program : LTS State Action := ⟨.absent, Write⟩

theorem version_check {x y : Row} {expected : Nat} {label : String}
    (h : program.step (.active x) (.update expected label) (.active y)) :
    expected = x.version ∧ y.id = x.id ∧ y.version = x.version + 1 := by
  cases h
  exact ⟨rfl,rfl,rfl⟩

def phase : State → String
  | .absent => "absent"
  | .active _ => "active"
  | .deleted _ => "deleted"

def event (resource : String) : Action → String
  | .create _ => "Create" ++ resource
  | .update .. => "Update" ++ resource
  | .delete => "Delete" ++ resource

-- The three resources differ only in their RPC suffixes. Check their
-- projections against the extracted tables independently of edge order.
abbrev Matches (b : Spec) (resource : String) : Prop :=
  b.initial = "absent" ∧ b.edges.Perm [
    ⟨"absent", "Create" ++ resource, "active"⟩,
    ⟨"active", "Update" ++ resource, "active"⟩,
    ⟨"active", "Delete" ++ resource, "deleted"⟩]

variable {b : Spec} {resource : String} (h : Matches b resource)

def projection : Refinement program b where
  state := phase
  label := event resource
  initial := h.1.symm
  preserves := by
    intro s a t move
    apply h.2.mem_iff.mpr
    cases move <;> simp [phase, event]

theorem backward : Backward (projection h) := by
  intro s e t step
  have edge := h.2.mem_iff.mp step
  cases s with
  | absent =>
    simp [projection, phase] at edge
    rcases edge with ⟨rfl,rfl⟩
    exact ⟨_,_,Write.create ⟨"item",1,"Draft"⟩,rfl,rfl⟩
  | active x =>
    simp [projection, phase] at edge
    rcases edge with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Write.update x "Revision",rfl,rfl⟩
    · exact ⟨_,_,Write.delete x,rfl,rfl⟩
  | deleted => simp [projection, phase] at edge

def implementation (b : Spec) (resource : String) (check : Matches b resource) (valid : b.Valid) :=
  ofLifts (projection check) valid (backward check)

end Versioned

def Refinements.«space.v1.SpaceService» := Versioned.implementation
  (Behavior.named Application.behaviors "space.v1.SpaceService" (by decide +kernel))
  "Space" (by decide +kernel) (by decide +kernel)

theorem Replays.«space.v1.SpaceService» : Lifts Refinements.«space.v1.SpaceService» :=
  Versioned.backward (resource := "Space") (by decide +kernel)

def Refinements.«metaschema.v1.MetaSchemaService» := Versioned.implementation
  (Behavior.named Application.behaviors "metaschema.v1.MetaSchemaService" (by decide +kernel))
  "MetaSchema" (by decide +kernel) (by decide +kernel)

theorem Replays.«metaschema.v1.MetaSchemaService» : Lifts Refinements.«metaschema.v1.MetaSchemaService» :=
  Versioned.backward (resource := "MetaSchema") (by decide +kernel)

def Refinements.«wiki.v1.WikiService» := Versioned.implementation
  (Behavior.named Application.behaviors "wiki.v1.WikiService" (by decide +kernel))
  "WikiPage" (by decide +kernel) (by decide +kernel)

theorem Replays.«wiki.v1.WikiService» : Lifts Refinements.«wiki.v1.WikiService» :=
  Versioned.backward (resource := "WikiPage") (by decide +kernel)

namespace Source

def contract := Behavior.named Application.behaviors "source.v1.SourceService" (by decide +kernel)

-- Keep the last successfully saved snapshot. A later source edit need
-- not have been synced yet. The digest is observed as an opaque cursor.
structure Snapshot where
  cursor : String
  content : String

inductive State where
  | absent
  | pending (id : String)
  | synced (id : String) (snapshot : Snapshot)

inductive Action where
  | create (id : String)
  | saved (full : Bool) (snapshot : Snapshot)
  | unchanged (cursor : String)

inductive Sync : State → Action → State → Prop where
  | create (id) : Sync .absent (.create id) (.pending id)
  | first (id x full) : Sync (.pending id) (.saved full x) (.synced id x)
  | save (id old x full) (write : full = true ∨ old.cursor ≠ x.cursor) :
      Sync (.synced id old) (.saved full x) (.synced id x)
  | skip (id x) : Sync (.synced id x) (.unchanged x.cursor) (.synced id x)

def program : LTS State Action := ⟨.absent, Sync⟩

theorem same_cursor_write {id : String} {old x : Snapshot} {full : Bool} {t : State}
    (h : program.step (.synced id old) (.saved full x) t) (same : old.cursor = x.cursor) :
    full = true := by
  cases h with
  | save _ _ _ _ guard => exact guard.resolve_right (fun differ => differ same)

def projection : Refinement program contract where
  state
    | .absent => "absent"
    | .pending _ => "pending"
    | .synced .. => "synced"
  label
    | .create _ => "CreateSource"
    | .saved .. => "SyncSource.saved"
    | .unchanged _ => "SyncSource.unchanged"
  initial := rfl
  preserves := by
    intro s e t h
    cases h <;> simp [contract, Behavior.named, Application.behaviors]

theorem backward : Backward projection := by
  intro s e t step
  cases s with
  | absent =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩
    exact ⟨_,_,Sync.create "source",rfl,rfl⟩
  | pending id =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩
    exact ⟨_,_,Sync.first id ⟨"v1","text"⟩ false,rfl,rfl⟩
  | synced id x =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Sync.save id x x true (.inl rfl),rfl,rfl⟩
    · exact ⟨_,_,Sync.skip id x,rfl,rfl⟩

end Source

def Refinements.«source.v1.SourceService» :=
  ofLifts Source.projection (by decide +kernel) Source.backward

theorem Replays.«source.v1.SourceService» : Lifts Refinements.«source.v1.SourceService» :=
  Source.backward

namespace Audit

def contract := Behavior.named Application.behaviors "audit.v1.AuditService" (by decide +kernel)

-- One space's committed "publish" records, newest run ID first.
def program : LTS (List String) String := ⟨[], fun before id after => after = id :: before⟩

theorem ordered {before ids after : List String} (run : Software.Run program before ids after) :
    after = ids.reverse ++ before := by
  induction run with
  | done => simp
  | next append _ ih => cases append; simpa using ih

def projection : Refinement program contract where
  state := fun ids => if ids.isEmpty then "empty" else "nonempty"
  label := fun _ => "RecordAudit.publish"
  initial := rfl
  preserves := by
    intro s e t h
    cases h
    cases s <;> simp [contract, Behavior.named, Application.behaviors]

theorem backward : Backward projection := by
  intro s e t step
  cases s <;>
    simp [projection, contract, Behavior.named, Application.behaviors] at step <;>
    rcases step with ⟨rfl,rfl⟩ <;>
    exact ⟨"run",_,rfl,rfl,rfl⟩

end Audit

def Refinements.«audit.v1.AuditService» :=
  ofLifts Audit.projection (by decide +kernel) Audit.backward

theorem Replays.«audit.v1.AuditService» : Lifts Refinements.«audit.v1.AuditService» :=
  Audit.backward

-- Compile and refresh share a transaction outcome. A successful compilation
-- can publish zero changes. A failure discards all tentative changes.
inductive Outcome where
  | commit (changed : Nat)
  | rollback (reason : String)

namespace Compiler

def contract := Behavior.named Application.behaviors "compiler.v1.CompilerService" (by decide +kernel)

structure Attempt where
  runId : String
  prior : List String
  outcome : Outcome

inductive State where
  | pending
  | finished (outcome : Outcome) (log : List String)

def finish (a : Attempt) : State :=
  .finished a.outcome (match a.outcome with
    | .commit _ => a.runId :: a.prior
    | .rollback _ => a.prior)

def program : LTS State Attempt := ⟨.pending, fun s a t => s = .pending ∧ t = finish a⟩

def projection : Refinement program contract where
  state
    | .pending => "pending"
    | .finished (.commit _) _ => "published"
    | .finished (.rollback _) _ => "rolledBack"
  label := fun a => match a.outcome with
    | .commit _ => "CompileSpace.commit"
    | .rollback _ => "CompileSpace.rollback"
  initial := rfl
  preserves := by
    rintro s a t ⟨rfl,rfl⟩
    rcases a with ⟨_,_,_ | _⟩ <;> simp [finish, contract, Behavior.named, Application.behaviors]

theorem backward : Backward projection := by
  intro s e t step
  cases s with
  | pending =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨⟨"run",[],.commit 1⟩,_,⟨rfl,rfl⟩,rfl,rfl⟩
    · exact ⟨⟨"run",[],.rollback "invalid source"⟩,_,⟨rfl,rfl⟩,rfl,rfl⟩
  | finished result _ =>
    cases result <;> simp [projection, contract, Behavior.named, Application.behaviors] at step

end Compiler

def Refinements.«compiler.v1.CompilerService» :=
  ofLifts Compiler.projection (by decide +kernel) Compiler.backward

theorem Replays.«compiler.v1.CompilerService» : Lifts Refinements.«compiler.v1.CompilerService» :=
  Compiler.backward

namespace Refresh

def contract := Behavior.named Application.behaviors "refresh.v1.RefreshService" (by decide +kernel)

structure Report where
  id : String
  changed : Nat
  error : Option String

def report (id : String) : Outcome → Report
  | .commit n => ⟨id,n,none⟩
  | .rollback reason => ⟨id,0,some reason⟩

inductive State where
  | pending
  | running (id : String)
  | finished (result : Report)

inductive Action where
  | trigger (id : String)
  | finish (result : Outcome)

inductive Record : State → Action → State → Prop where
  | start (id) : Record .pending (.trigger id) (.running id)
  | stop (id result) : Record (.running id) (.finish result) (.finished (report id result))

def program : LTS State Action := ⟨.pending, Record⟩

-- Compare only records for the same run and transaction result. This
-- does not assume that saving the final refresh report always succeeds.
theorem published_iff_success {a : Compiler.Attempt} {result : Outcome}
    {log : List String} {r : Report}
    (transaction : Compiler.program.step .pending a (.finished result log))
    (saved : program.step (.running a.runId) (.finish result) (.finished r)) :
    r.id = a.runId ∧ (r.error = none ↔ Audit.program.step a.prior a.runId log) ∧
    (r.error ≠ none → r.changed = 0) := by
  rcases a with ⟨id,prior,outcome⟩
  cases outcome <;> simp [Compiler.program, Compiler.finish] at transaction
  all_goals
    rcases transaction with ⟨rfl,rfl⟩
    cases saved
    simp [report, Audit.program]

def projection : Refinement program contract where
  state
    | .pending => "pending"
    | .running _ => "running"
    | .finished r => if r.error.isSome then "failed" else "succeeded"
  label
    | .trigger _ => "TriggerRefresh"
    | .finish (.commit _) => "finish.success"
    | .finish (.rollback _) => "finish.failure"
  initial := rfl
  preserves := by
    intro s e t move
    cases move with
    | start _ => simp [contract, Behavior.named, Application.behaviors]
    | stop _ result =>
      cases result <;> simp [report, contract, Behavior.named, Application.behaviors]

theorem backward : Backward projection := by
  intro s e t step
  cases s with
  | pending =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩
    exact ⟨_,_,Record.start "run",rfl,rfl⟩
  | running id =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨_,_,Record.stop id (.commit 1),rfl,rfl⟩
    · exact ⟨_,_,Record.stop id (.rollback "invalid source"),rfl,rfl⟩
  | finished r =>
    cases hr : r.error.isSome <;>
      simp [projection, hr, contract, Behavior.named, Application.behaviors] at step

end Refresh

def Refinements.«refresh.v1.RefreshService» :=
  ofLifts Refresh.projection (by decide +kernel) Refresh.backward

theorem Replays.«refresh.v1.RefreshService» : Lifts Refinements.«refresh.v1.RefreshService» :=
  Refresh.backward

namespace Retrieval

def contract := Behavior.named Application.behaviors "retrieval.v1.RetrievalService" (by decide +kernel)

-- Start after filtering and ranking. The default limit has been resolved.
structure Query where
  ranked : List String
  limit : Nat
  positive : 0 < limit
  bounded : limit ≤ 100

def results (q : Query) := q.ranked.take q.limit

def program : LTS (Option (List String)) Query :=
  ⟨none, fun s q t => s = none ∧ t = some (results q)⟩

theorem topK {q : Query} {keys : List String}
    (returned : program.step none q (some keys)) :
    keys.length ≤ 100 ∧ (keys = [] ↔ q.ranked = []) := by
  obtain rfl := Option.some.inj returned.2
  constructor
  · exact Nat.le_trans (List.length_take_le ..) q.bounded
  · simp [results, Nat.ne_of_gt q.positive]

def projection : Refinement program contract where
  state
    | none => "pending"
    | some keys => if keys.isEmpty then "miss" else "hit"
  label := fun q => if (results q).isEmpty then "SearchKnowledge.empty" else "SearchKnowledge.found"
  initial := rfl
  preserves := by
    rintro s a t ⟨rfl,rfl⟩
    cases h : (results a).isEmpty <;>
      simp [h, contract, Behavior.named, Application.behaviors]

theorem backward : Backward projection := by
  intro s e t step
  cases s with
  | none =>
    simp [projection, contract, Behavior.named, Application.behaviors] at step
    rcases step with ⟨rfl,rfl⟩ | ⟨rfl,rfl⟩
    · exact ⟨⟨["page"],10,by decide,by decide⟩,_,⟨rfl,rfl⟩,rfl,rfl⟩
    · exact ⟨⟨[],10,by decide,by decide⟩,_,⟨rfl,rfl⟩,rfl,rfl⟩
  | some keys =>
    cases keys <;>
      simp [projection, contract, Behavior.named, Application.behaviors] at step

end Retrieval

def Refinements.«retrieval.v1.RetrievalService» :=
  ofLifts Retrieval.projection (by decide +kernel) Retrieval.backward

theorem Replays.«retrieval.v1.RetrievalService» : Lifts Refinements.«retrieval.v1.RetrievalService» :=
  Retrieval.backward
