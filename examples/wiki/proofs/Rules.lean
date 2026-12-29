import Implementation

/-!
Independent business rules for Wiki. Each context supplies the data outside
the pure decision (a stored row, a parser or transaction result, ranked hits).
A rejected operation or an uncommitted audit record has no observed write.
The agreement proofs in Decisions.lean quantify over all inputs separately.
-/
open SfCore

namespace Rules

-- Successful version-checked writes use the version of the observed row.
structure Edit where
  before : Versioned.Row
  label : String

def Edit.write (c : Edit) : Versioned.State × Versioned.Action × Versioned.State :=
  (.active c.before, .update c.before.version c.label,
   .active { c.before with version := c.before.version + 1, label := c.label })

def requiresCron : Decision.Model Refinements.«space.v1.SpaceService» String Bool where
  expected schedule := decide (schedule ∉ ["", "manual"])
  Context := Edit × String × Bool
  input c := c.2.1
  effect c parse := if parse && !c.2.2 then none else some c.1.write
  step := by
    intro c s a t h
    split at h
    · contradiction
    · unfold Edit.write at h
      cases h
      exact Versioned.Write.update _ _
  nonempty := ⟨(⟨⟨"space",1,"old"⟩,"new"⟩,"manual",false),_,_,_,rfl⟩

-- InstancePolicy defaults and whitespace trimming precede this decision.
def validInstancePolicy : Decision.Model Refinements.«metaschema.v1.MetaSchemaService»
    (String × String) Bool where
  expected x := decide (x.1 ∈ ["free", "suggested", "strict"] ∧ (x.1 = "free" ∨ x.2 ≠ ""))
  Context := Edit × String × String
  input c := c.2
  effect c accepted := if accepted then some c.1.write else none
  step := by
    intro c s a t h
    split at h
    · unfold Edit.write at h
      cases h
      exact Versioned.Write.update _ _
    · contradiction
  nonempty := ⟨(⟨⟨"schema",1,"old"⟩,"new"⟩,"strict","oak"),_,_,_,rfl⟩

-- At the publication boundary, the unchanged record cursor has already
-- been skipped. Existing entity pages are updated with optimistic locking.
structure Page where
  edit : Edit
  kind : String
  freshId : String

def createPageVersion : Decision.Model Refinements.«wiki.v1.WikiService»
    (String × String) Bool where
  expected x := decide (¬ (x.1 ≠ "" ∧ x.2 ≠ "record"))
  Context := Page
  input p := (p.edit.before.id, p.kind)
  effect p fresh :=
    let row : Versioned.Row := ⟨p.freshId, 1, p.edit.label⟩
    if fresh then some (.absent, .create row, .active row) else some p.edit.write
  step := by
    intro p s a t h
    split at h
    · cases h
      exact Versioned.Write.create _
    · unfold Edit.write at h
      cases h
      exact Versioned.Write.update _ _
  nonempty := ⟨⟨⟨⟨"page",1,"old"⟩,"new"⟩,"record","next"⟩,_,_,_,rfl⟩

structure Sync where
  id : String
  full : Bool
  prior : Option Source.Snapshot
  next : Source.Snapshot
  digest : next.cursor ≠ ""

def skipSync : Decision.Model Refinements.«source.v1.SourceService» (Bool × String × String) Bool where
  expected x := decide (¬ (x.1 = true ∨ x.2.1 ≠ x.2.2))
  Context := Sync
  input c := (c.full, c.prior.map Source.Snapshot.cursor |>.getD "", c.next.cursor)
  effect c skip := match c.prior with
    | none => if skip then none else
        some (.pending c.id, .saved c.full c.next, .synced c.id c.next)
    | some old => if skip then
        some (.synced c.id old, .unchanged old.cursor, .synced c.id old)
      else some (.synced c.id old, .saved c.full c.next, .synced c.id c.next)
  step := by
    rintro ⟨id,full,prior,next,digest⟩ s a t h
    cases prior with
    | none =>
      simp [Ne.symm digest] at h
      rcases h with ⟨rfl,rfl,rfl⟩
      exact Source.Sync.first _ _ _
    | some old =>
      by_cases save : full = true ∨ old.cursor ≠ next.cursor
      · simp [save] at h
        rcases h with ⟨rfl,rfl,rfl⟩
        exact Source.Sync.save _ _ _ _ save
      · simp [save] at h
        rcases h with ⟨rfl,rfl,rfl⟩
        exact Source.Sync.skip _ _
  nonempty := ⟨⟨"source",false,none,⟨"v1","body"⟩,by decide⟩,_,_,_,rfl⟩

-- One non-reference source contributes zero or one changed page. Other
-- sources and a possible failure of the transaction are external inputs.
structure Compilation where
  key : Bool × String × String × Int × Int
  runId : String
  prior : List String
  others : Nat
  pageChanged : Bool
  failure : Option String

def reusePublication : Decision.Model Refinements.«compiler.v1.CompilerService»
    (Bool × String × String × Int × Int) Bool where
  expected x := decide (x.1 = false ∧ (x.2.1, x.2.2.2.1) = (x.2.2.1, x.2.2.2.2))
  Context := Compilation
  input c := c.key
  effect c reuse :=
    let n := if !reuse && c.pageChanged then c.others + 1 else c.others
    let result := match c.failure with
      | none => Outcome.commit n
      | some reason => Outcome.rollback reason
    let log := if c.failure.isSome then c.prior else c.runId :: c.prior
    some (.pending, ⟨c.runId, c.prior, result⟩, .finished result log)
  step := by
    rintro ⟨key,id,prior,n,changed,failure⟩ s a t h
    cases failure <;> cases h <;> exact ⟨rfl,rfl⟩
  nonempty := ⟨⟨(false,"v1","v1",1,1),"run",[],0,false,none⟩,_,_,_,rfl⟩

-- A successful compilation is necessary to attempt the audit write.
-- The transaction can still fail, in which case the insert is not visible.
structure Publication where
  prior : List String
  runId : String
  failedSources : List String
  committed : Bool

def mayRecordPublication : Decision.Model Refinements.«audit.v1.AuditService» Int Bool where
  expected count := decide (count = 0)
  Context := Publication
  input c := c.failedSources.length
  effect c allowed := if allowed && c.committed then some (c.prior, c.runId, c.runId :: c.prior) else none
  step := by
    intro c s a t h
    split at h
    · cases h
      rfl
    · contradiction
  nonempty := ⟨⟨[],"run",[],true⟩,_,_,_,rfl⟩

structure Run where
  id : String
  changed : Nat
  failure : Option String

def refreshStatus : Decision.Model Refinements.«refresh.v1.RefreshService» Bool String where
  expected failed := if !failed then "succeeded" else "failed"
  Context := Run
  input c := c.failure.isSome
  effect c status :=
    let result := match c.failure with
      | none => Outcome.commit c.changed
      | some reason => Outcome.rollback reason
    let row : Refresh.Report := if status = "failed" then ⟨c.id,0,c.failure⟩ else ⟨c.id,c.changed,none⟩
    some (.running c.id, .finish result, .finished row)
  step := by
    rintro ⟨id,n,failure⟩ s a t h
    cases failure <;> cases h <;> exact Refresh.Record.stop _ _
  nonempty := ⟨⟨"run",3,some "audit unavailable"⟩,_,_,_,rfl⟩

-- 0 as an output means rejection, whereas 0 as an input requests the default.
def searchLimit : Decision.Model Refinements.«retrieval.v1.RetrievalService» Int Int where
  expected k := if k = 0 then 10 else if 1 ≤ k ∧ k ≤ 100 then k else 0
  Context := Int × List String
  input c := c.1
  effect c n :=
    if h : 0 < n.toNat ∧ n.toNat ≤ 100 then
      some (none, ⟨c.2,n.toNat,h.1,h.2⟩, some (c.2.take n.toNat))
    else none
  step := by
    intro c s a t h
    split at h
    · cases h
      exact ⟨rfl,rfl⟩
    · split at h <;> split at h <;> cases h <;> exact ⟨rfl,rfl⟩
  nonempty := ⟨(0,["page"]),_,_,_,rfl⟩

end Rules
