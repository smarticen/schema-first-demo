import SfCore.Software
import SfCore.ProtoSource

/-!
# Finite control contracts from CellOptions.behavior

Only the application roots own behavior contracts. Recover their complete
transition tables from the input bytes, in descriptor order, independently
of the proposed IR rows. No assumptions about handwritten handlers are made.
-/
namespace SfCore.Behavior

structure Edge where
  source : String
  event : String
  target : String
  deriving DecidableEq

structure Spec where
  service : String
  states : List String
  initial : String
  terminal : List String
  edges : List Edge
  deriving DecidableEq

open Protobuf in
def read (raw : Bytes) (roots : List String) : Option (List Spec) := do
  let files ← originalFiles raw roots
  let groups ← files.mapM fun f => do
    if !f.input then return []
    let rows ← (← f.fields.children 6).mapM fun svc => do
      let cell ← (← svc.child 3).child 51001
      let some b ← cell.child? 15 | return []
      let edges ← (← b.children 4).mapM fun t => do
        return (⟨← t.str 1, ← t.str 2, ← t.str 3⟩ : Edge)
      return [Spec.mk (qualify f.packageName (← svc.str 1))
        (← b.strings 1) (← b.str 2) (← b.strings 3) edges]
    return rows.flatten
  return groups.flatten

private theorem extend {S E : Type} {p : LTS S E} {s t u : S} {xs : List E}
    (h : Software.Run p s xs t) {e : E} (m : p.step t e u) :
    Software.Run p s (xs ++ [e]) u := by
  induction h with
  | done => exact .next m (.done _)
  | next edge _ ih => exact .next edge (ih m)

namespace Spec
variable (b : Spec)

def machine : LTS String String :=
  ⟨b.initial, fun s e t => Edge.mk s e t ∈ b.edges⟩

/-- Each iteration adds the direct successors. Repeated visits through
    cycles never enlarge the set beyond the declared state table. -/
def closure : Nat → List String
  | 0 => [b.initial]
  | n+1 =>
    let prev := closure n
    b.states.filter fun s => decide (s ∈ prev ∨ ∃ t ∈ b.edges, t.source ∈ prev ∧ t.target = s)

/-- Unicode White_Space, matching strings.TrimSpace in the IR validator. -/
private def whitespace (c : Char) : Bool :=
  let n := c.toNat
  (9 ≤ n && n ≤ 13) || n == 32 || n == 133 || n == 160 || n == 5760 ||
    (8192 ≤ n && n ≤ 8202) || n == 8232 || n == 8233 || n == 8239 ||
    n == 8287 || n == 12288

def validName (s : String) : Bool :=
  match s.toList with
  | [] => false
  | c :: cs => !whitespace c && !whitespace (cs.getLast?.getD c)

abbrev Valid : Prop :=
  b.states.Nodup ∧ (∀ s ∈ b.states, validName s = true) ∧ b.initial ∈ b.states ∧
  b.terminal.Nodup ∧ (∀ s ∈ b.terminal, s ∈ b.states) ∧ b.edges.Nodup ∧
  (∀ t ∈ b.edges, t.source ∈ b.states ∧ validName t.event = true ∧ t.target ∈ b.states) ∧
  (∀ s ∈ b.states, s ∈ b.closure b.states.length ∧
    (s ∉ b.terminal ↔ ∃ t ∈ b.edges, t.source = s))

instance : Decidable b.Valid := by unfold Valid; infer_instance

private theorem reached {s : String} {n : Nat} (h : s ∈ b.closure n) :
    ∃ events, Software.Run b.machine b.initial events s := by
  induction n generalizing s with
  | zero =>
    simp [closure] at h
    exact ⟨[], h.symm ▸ Software.Run.done b.initial⟩
  | succ n ih =>
    simp only [closure, List.mem_filter, decide_eq_true_eq] at h
    rcases h.2 with old | ⟨edge,member,prev,rfl⟩
    · exact ih old
    · obtain ⟨xs,r⟩ := ih prev
      exact ⟨_, extend r (e := edge.event) member⟩

theorem reachable (h : b.Valid) (s : String) :
    s ∈ b.states ↔ ∃ events, Software.Run b.machine b.initial events s := by
  constructor
  · exact fun mem => b.reached (h.2.2.2.2.2.2.2 s mem).1
  · rintro ⟨_,r⟩
    suffices ∀ a es t, Software.Run b.machine a es t → a ∈ b.states → t ∈ b.states from
      this _ _ _ r h.2.2.1
    intro a es t run mem
    induction run with
    | done => exact mem
    | @next a u v e es move _ ih =>
      exact ih (h.2.2.2.2.2.2.1 ⟨a,e,u⟩ move).2.2

/-- This is availability of an abstract move, not eventual termination. -/
theorem progress (h : b.Valid) {s : String} (mem : s ∈ b.states) :
    s ∉ b.terminal ↔ ∃ e t, b.machine.step s e t := by
  rw [(h.2.2.2.2.2.2.2 _ mem).2]
  constructor
  · rintro ⟨t,m,rfl⟩
    exact ⟨t.event,t.target,m⟩
  · rintro ⟨e,t,m⟩
    exact ⟨⟨s,e,t⟩,m,rfl⟩

end Spec

abbrev Checked (raw : Protobuf.Bytes) (roots services : List String) (bs : List Spec) : Prop :=
  read raw roots = some bs ∧ (bs.map Spec.service).Nodup ∧
    ∀ b ∈ bs, b.service ∈ services ∧ b.Valid

/-- Lookup requires proof that the named contract exists in the application. -/
def named (bs : List Spec) (service : String)
    (h : (bs.find? (fun b => b.service == service)).isSome) : Spec :=
  (bs.find? (fun b => b.service == service)).get h

theorem named_mem (bs : List Spec) (service : String)
    (h : (bs.find? (fun b => b.service == service)).isSome) :
    named bs service h ∈ bs :=
  List.get_find?_mem h

theorem named_service (bs : List Spec) (service : String)
    (h : (bs.find? (fun b => b.service == service)).isSome) :
    (named bs service h).service = service :=
  eq_of_beq (List.find?_some (p := fun b : Spec => b.service == service) (Option.some_get h).symm)

theorem named_valid {raw : Protobuf.Bytes} {roots services : List String} {bs : List Spec}
    (check : Checked raw roots services bs) (service : String)
    (h : (bs.find? (fun b => b.service == service)).isSome) :
    (named bs service h).Valid :=
  (check.2.2 _ (named_mem bs service h)).2

/-- Characterize the exact stable states of the compiled observer and
    identify its terminal configurations independently of the Go checks. -/
def Safe (bs : List Spec) : Prop :=
  ∀ b ∈ bs, ∀ d : DeploymentUnit, ∀ s : String,
    (s ∈ b.states ↔ ∃ tr, Steps (Software.compile b.machine d)
      (initConfig (Software.compile b.machine d)) tr (Software.idle s)) ∧
    (s ∈ b.states → (s ∉ b.terminal ↔ ∃ ev c,
      Step (Software.compile b.machine d) (Software.idle s) ev c))

theorem sound {raw : Protobuf.Bytes} {roots services : List String} {bs : List Spec}
    (check : Checked raw roots services bs) : Safe bs := by
  intro b member d s
  have valid := (check.2.2 _ member).2
  constructor
  · rw [b.reachable valid s]
    constructor
    · rintro ⟨_,r⟩
      exact ⟨_,Software.realize b.machine d r⟩
    · rintro ⟨tr,steps⟩
      rcases Software.invert b.machine d b.initial tr _ steps with
        ⟨es,u,r,_,eq⟩ | ⟨_,_,_,_,_,_,_,eq⟩
      · have same : s = u := congrArg (fun c => c.cellState ()) eq
        exact ⟨es,same.symm ▸ r⟩
      · have bad := congrArg (fun c => c.buffers 0) eq
        contradiction
  · intro mem
    rw [b.progress valid mem]
    constructor
    · rintro ⟨e,t,m⟩
      exact ⟨_,_,Software.commit b.machine d m⟩
    · rintro ⟨_,_,step⟩
      obtain ⟨_,e,t,m,_⟩ := Software.idle_step b.machine d step
      exact ⟨e,t,m⟩

/-- A concrete program may keep arbitrary additional (even unbounded) data.
    The application supplies the abstraction maps and proves one local
    simulation condition for each concrete step. No trace or reachability
    facts are required as inputs. -/
structure Refinement {S E : Type} (program : LTS S E) (b : Spec) where
  state : S → String
  label : E → String
  initial : state program.init = b.initial
  preserves : ∀ {s e t}, program.step s e t →
    Edge.mk (state s) (label e) (state t) ∈ b.edges

namespace Refinement
variable {S E : Type} {program : LTS S E} {b : Spec}
  (r : Refinement program b) {s t : S} {events : List E}

theorem project (run : Software.Run program s events t) :
    Software.Run b.machine (r.state s) (events.map r.label) (r.state t) := by
  induction run with
  | done => exact .done _
  | next move _ tail => exact .next (r.preserves move) tail

theorem trace (d : DeploymentUnit) (run : Software.Run program program.init events t) :
    ∃ tr, Steps (Software.compile b.machine d) (initConfig (Software.compile b.machine d))
      tr (Software.idle (r.state t)) ∧
      visibleTrace tr = (events.map r.label).map (ObsEvent.output 0) := by
  have path := r.project run
  rw [r.initial] at path
  exact (Software.exact_run b.machine d _ _ _).mp path

theorem infinite (d : DeploymentUnit) (states : Nat → S) (actions : Nat → E)
    (start : states 0 = program.init)
    (run : ∀ i, program.step (states i) (actions i) (states (i+1))) :
    ∃ (cfg : Nat → Software.Store String String) (tr : Nat → ObsEvent String),
      cfg 0 = initConfig (Software.compile b.machine d) ∧
      (∀ n, Step (Software.compile b.machine d) (cfg n) (tr n) (cfg (n+1))) ∧
      ∀ i, cfg (i*2) = Software.idle (r.state (states i)) ∧
        tr (i*2+1) = .output 0 (r.label (actions i)) :=
  Software.realize_infinite b.machine d (r.state ∘ states) (r.label ∘ actions)
    ((congrArg r.state start).trans r.initial) (fun i => r.preserves (run i))

theorem stateInvariant (valid : b.Valid) (run : Software.Run program program.init events t) :
    r.state t ∈ b.states := by
  have path := r.project run
  rw [r.initial] at path
  exact (b.reachable valid _).mpr ⟨_,path⟩

theorem terminal (valid : b.Valid) (stop : r.state s ∈ b.terminal) :
    ¬ ∃ e t, program.step s e t := by
  rintro ⟨e,t,move⟩
  have mem := valid.2.2.2.2.1 _ stop
  exact (b.progress valid mem).mpr ⟨_,_,r.preserves move⟩ stop

end Refinement

/-- Each witness certifies a concrete step together with a path to its source.
    Checking coverage only requires decidable equality on abstract edges. -/
structure Witness {S E : Type} (program : LTS S E) where
  s : S
  e : E
  t : S
  es : List E
  reached : Software.Run program program.init es s
  taken : program.step s e t

namespace Witness
variable {S E : Type} {program : LTS S E} {b : Spec} (r : Refinement program b)

def project (w : Witness program) : Edge :=
  ⟨r.state w.s, r.label w.e, r.state w.t⟩

theorem covers (traces : List (Witness program))
    (check : ∀ edge ∈ b.edges, edge ∈ traces.map (project r)) :
    ∀ edge ∈ b.edges, ∃ s e t es, Software.Run program program.init es s ∧ program.step s e t ∧
      Edge.mk (r.state s) (r.label e) (r.state t) = edge := by
  intro edge mem
  obtain ⟨w,_,eq⟩ := List.mem_map.mp (check edge mem)
  exact ⟨w.s,w.e,w.t,w.es,w.reached,w.taken,eq⟩

end Witness

/-- A program and its local simulation, with a reachable witness per edge.
    Different edges can require different concrete histories. -/
structure Implementation (b : Spec) where
  State : Type
  Action : Type
  program : LTS State Action
  projection : Refinement program b
  covers : ∀ edge ∈ b.edges, ∃ (s : State) (e : Action) (t : State) (es : List Action),
    Software.Run program program.init es s ∧ program.step s e t ∧
    Edge.mk (projection.state s) (projection.label e) (projection.state t) = edge

namespace Implementation
variable {b : Spec} (impl : Implementation b)

/-- States and edges are exact as sets. Concrete traces project into the
    contract, but witnesses of individual edges need not compose. -/
structure Conforms : Prop where
  states : ∀ name, name ∈ b.states ↔ ∃ es s,
    Software.Run impl.program impl.program.init es s ∧ impl.projection.state s = name
  edges : ∀ edge, edge ∈ b.edges ↔ ∃ s e t es,
    Software.Run impl.program impl.program.init es s ∧ impl.program.step s e t ∧
    Edge.mk (impl.projection.state s) (impl.projection.label e) (impl.projection.state t) = edge
  traces : ∀ es t, Software.Run impl.program impl.program.init es t →
    Software.Run b.machine b.initial (es.map impl.projection.label) (impl.projection.state t)
  terminal : ∀ s, impl.projection.state s ∈ b.terminal → ¬ ∃ e t, impl.program.step s e t

private theorem incoming {s t : String} {es : List String}
    (run : Software.Run b.machine s es t) :
    t = s ∨ ∃ edge ∈ b.edges, edge.target = t := by
  induction run with
  | done => exact .inl rfl
  | next move _ ih =>
    right
    rcases ih with rfl | witness
    · exact ⟨_,move,rfl⟩
    · exact witness

theorem sound (valid : b.Valid) : impl.Conforms where
  states := by
    intro name
    constructor
    · intro mem
      obtain ⟨_,run⟩ := (b.reachable valid name).mp mem
      rcases incoming run with rfl | ⟨edge,member,rfl⟩
      · exact ⟨[],_,.done _,impl.projection.initial⟩
      · obtain ⟨s,e,t,es,path,step,eq⟩ := impl.covers edge member
        exact ⟨_,t,extend path step,congrArg Edge.target eq⟩
    · rintro ⟨_,_,run,rfl⟩
      exact impl.projection.stateInvariant valid run
  edges := by
    intro edge
    refine ⟨impl.covers edge, ?_⟩
    rintro ⟨_,_,_,_,_,move,rfl⟩
    exact impl.projection.preserves move
  traces := by
    intro es t run
    have path := impl.projection.project run
    rwa [impl.projection.initial] at path
  terminal := fun _ => impl.projection.terminal valid

end Implementation
end SfCore.Behavior
