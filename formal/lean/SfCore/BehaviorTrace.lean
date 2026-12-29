import Lean.Data.Json
import SfCore.Behavior

/-!
# Execution samples for declared Cell behaviors

One trace records one instance of one service, in execution order. The
initial state and permitted transitions come from the checked descriptor.
We require full edge coverage across samples of the same service. Neither
the sampling process nor the scheduling of different instances is inferred.
-/
namespace SfCore.BehaviorTrace
open Behavior

structure Trace where
  service : String
  id : String
  steps : List Behavior.Edge
  deriving DecidableEq

def Trace.key (t : Trace) := (t.service, t.id)

def finish (start : String) (steps : List Behavior.Edge) : String :=
  steps.foldl (fun _ e => e.target) start

/-- Equality of state lists checks both the first source and all joins,
    even when two edges share an event but have different targets. -/
abbrev Aligned (start : String) (steps : List Behavior.Edge) : Prop :=
  steps.map Behavior.Edge.source ++ [finish start steps] = start :: steps.map Behavior.Edge.target

abbrev Checked (bs : List Spec) (ts : List Trace) : Prop :=
  bs ≠ [] ∧ (ts.map Trace.key).Nodup ∧
  (∀ t ∈ ts, Spec.validName t.id = true ∧ t.steps ≠ [] ∧ t.service ∈ bs.map Spec.service) ∧
  ∀ b ∈ bs,
    (∃ t ∈ ts, t.service = b.service) ∧
    (∀ t ∈ ts, t.service = b.service →
      Aligned b.initial t.steps ∧ ∀ e ∈ t.steps, e ∈ b.edges) ∧
    (∀ e ∈ b.edges, ∃ t ∈ ts, t.service = b.service ∧ e ∈ t.steps)

instance (bs : List Spec) (ts : List Trace) : Decidable (Checked bs ts) := by
  unfold Checked Aligned
  infer_instance

private theorem run {b : Spec} (s : String) (es : List Behavior.Edge)
    (chain : Aligned s es) (allowed : ∀ e ∈ es, e ∈ b.edges) :
    Software.Run b.machine s (es.map Behavior.Edge.event) (finish s es) := by
  induction es generalizing s with
  | nil => exact .done _
  | cons edge rest ih =>
    obtain ⟨src,event,dst⟩ := edge
    simp only [Aligned, List.map_cons, List.cons_append, List.cons.injEq] at chain
    obtain ⟨rfl,tail⟩ := chain
    exact .next (allowed _ (.head _)) (ih dst tail (fun e h => allowed e (.tail _ h)))

/-- Observed edges coincide with each service's declaration as sets.
    Runs additionally preserve the order and multiplicity of events. -/
structure Safe (bs : List Spec) (ts : List Trace) : Prop where
  nonempty : bs ≠ []
  unique : (ts.map Trace.key).Nodup
  associated : ∀ t ∈ ts, Spec.validName t.id = true ∧ t.steps ≠ [] ∧
    ∃ b ∈ bs, b.service = t.service
  sampled : ∀ b ∈ bs, ∃ t ∈ ts, t.service = b.service
  runs : ∀ b ∈ bs, ∀ t ∈ ts, t.service = b.service →
    Aligned b.initial t.steps ∧
    Software.Run b.machine b.initial (t.steps.map Behavior.Edge.event) (finish b.initial t.steps) ∧
    finish b.initial t.steps ∈ b.states
  edges : ∀ b ∈ bs, ∀ e, e ∈ b.edges ↔ ∃ t ∈ ts, t.service = b.service ∧ e ∈ t.steps

theorem sound {raw : Protobuf.Bytes} {roots services : List String}
    {bs : List Spec} {ts : List Trace} (model : Behavior.Checked raw roots services bs)
    (check : Checked bs ts) : Safe bs ts where
  nonempty := check.1
  unique := check.2.1
  associated := by
    intro t mem
    obtain ⟨id,steps,member⟩ := check.2.2.1 t mem
    exact ⟨id,steps,List.mem_map.mp member⟩
  sampled b mem := (check.2.2.2 b mem).1
  runs := by
    intro b mem t seen same
    obtain ⟨chain,allowed⟩ := (check.2.2.2 b mem).2.1 t seen same
    have path := run (b := b) _ _ chain allowed
    exact ⟨chain,path,(b.reachable (model.2.2 b mem).2 _).mpr ⟨_,path⟩⟩
  edges := by
    intro b mem e
    refine ⟨(check.2.2.2 b mem).2.2 e, ?_⟩
    rintro ⟨t,seen,same,taken⟩
    exact ((check.2.2.2 b mem).2.1 t seen same).2 e taken

/-- Every abstract choice is enabled by the concrete program at each
    concrete representative. Stronger than one witness per declared edge. -/
def Backward {S E : Type} {program : LTS S E} {b : Spec} (r : Refinement program b) : Prop :=
  ∀ (s : S) (event target : String), Behavior.Edge.mk (r.state s) event target ∈ b.edges →
    ∃ (a : E) (u : S), program.step s a u ∧ r.label a = event ∧ r.state u = target

def Lifts {b : Spec} (impl : Implementation b) : Prop := Backward impl.projection

private theorem reach {S E : Type} {program : LTS S E} {b : Spec} {r : Refinement program b}
    (lift : Backward r) {s t : String} {events : List String}
    (path : Software.Run b.machine s events t) :
    ∀ x, r.state x = s → ∃ es y, Software.Run program x es y ∧ r.state y = t := by
  induction path with
  | done => exact fun x eq => ⟨[],x,.done _,eq⟩
  | next move _ ih =>
    rintro x rfl
    obtain ⟨a,u,taken,_,eq⟩ := lift x _ _ move
    obtain ⟨es,y,rest,fin⟩ := ih u eq
    exact ⟨a :: es,y,.next taken rest,fin⟩

/-- Full lifting gives the witnesses required to register an implementation. -/
def ofLifts {S E : Type} {program : LTS S E} {b : Spec} (r : Refinement program b)
    (valid : b.Valid) (lift : Backward r) : Implementation b where
  State := S
  Action := E
  program := program
  projection := r
  covers := by
    intro edge mem
    have src := (valid.2.2.2.2.2.2.1 _ mem).1
    obtain ⟨_,path⟩ := (b.reachable valid _).mp src
    obtain ⟨es,s,run,eq⟩ := reach lift path program.init r.initial
    obtain ⟨a,t,taken,event,target⟩ := lift s edge.event edge.target (by rw [eq]; exact mem)
    exact ⟨s,a,t,es,run,taken,by rw [eq,event,target]⟩

/-- A concrete path producing the supplied full sequence of
    (source, event, target) observations, with one shared intermediate
    state at each join. The abstract event alone may be nondeterministic. -/
inductive Projects {S E : Type} {program : LTS S E} {b : Spec} (r : Refinement program b) :
    S → List E → S → List Behavior.Edge → Prop where
  | done (s) : Projects r s [] s []
  | next {s u t a es edges} :
      program.step s a u → Projects r u es t edges →
      Projects r s (a :: es) t (⟨r.state s,r.label a,r.state u⟩ :: edges)

private theorem restore {S E : Type} {program : LTS S E} {b : Spec} {r : Refinement program b}
    (lift : Backward r) (s : S) (steps : List Behavior.Edge)
    (chain : Aligned (r.state s) steps) (allowed : ∀ e ∈ steps, e ∈ b.edges) :
    ∃ es t, Software.Run program s es t ∧ Projects r s es t steps ∧
      es.map r.label = steps.map Behavior.Edge.event ∧ r.state t = finish (r.state s) steps := by
  induction steps generalizing s with
  | nil => exact ⟨[],s,.done _,.done _,rfl,rfl⟩
  | cons edge rest ih =>
    obtain ⟨src,event,dst⟩ := edge
    simp only [Aligned, List.map_cons, List.cons_append, List.cons.injEq] at chain
    obtain ⟨rfl,tail⟩ := chain
    obtain ⟨a,u,taken,eq,hit⟩ := lift s event dst (allowed _ (.head _))
    subst event dst
    obtain ⟨es,t,path,proj,labels,final⟩ := ih u tail (fun e h => allowed e (.tail _ h))
    exact ⟨a :: es,t,.next taken path,.next taken proj,congrArg (_ :: ·) labels,final⟩

/-- Each sample comes from a single concrete run starting at the initial
    state of this Lean program. No uniqueness of hidden data is required. -/
def Replayed {b : Spec} (impl : Implementation b) (ts : List Trace) : Prop :=
  ∀ t ∈ ts, t.service = b.service →
    ∃ es u, Software.Run impl.program impl.program.init es u ∧
      Projects impl.projection impl.program.init es u t.steps ∧
      es.map impl.projection.label = t.steps.map Behavior.Edge.event ∧
      impl.projection.state u = finish b.initial t.steps

theorem replayed {bs : List Spec} {ts : List Trace} {b : Spec} {impl : Implementation b}
    (safe : Safe bs ts) (member : b ∈ bs) (lifts : Lifts impl) : Replayed impl ts := by
  intro t seen same
  have chain := (safe.runs b member t seen same).1
  rw [← impl.projection.initial] at chain
  have witness := restore lifts impl.program.init t.steps chain
    (fun e taken => (safe.edges b member e).mpr ⟨t,seen,same,taken⟩)
  rwa [impl.projection.initial] at witness

-- Json.parse rejects duplicate keys. Checking size and reading each required
-- field by exact name also rejects extra fields, missing fields and nulls.
private def readStep (j : Lean.Json) : Option Behavior.Edge := do
  guard ((← j.getObj?.toOption).size == 3)
  return ⟨← (j.getObjValAs? String "source").toOption,
    ← (j.getObjValAs? String "event").toOption, ← (j.getObjValAs? String "target").toOption⟩

private def readTrace (j : Lean.Json) : Option Trace := do
  guard ((← j.getObj?.toOption).size == 3)
  let steps ← (j.getObjValAs? (List Lean.Json) "steps").toOption
  return ⟨← (j.getObjValAs? String "service").toOption,
    ← (j.getObjValAs? String "id").toOption, ← steps.mapM readStep⟩

/-- Preserve the file order and compare all fields to the certified data. -/
def read? (raw : String) : Option (List Trace) := do
  let rows ← (← (Lean.Json.parse raw).toOption).getArr?.toOption
  rows.toList.mapM readTrace

end SfCore.BehaviorTrace
