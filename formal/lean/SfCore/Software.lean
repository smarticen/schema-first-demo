import SfCore.Semantics

/-!
# Labelled software models

An action is a record of a source transition. It can include a caller, input,
return value, exception, internal event or scheduler choice. The architecture
exports records on one observation port. Environment interaction is already
part of the source relation. This encoding makes no input-readiness promise.

The one-slot blocking queue forces exact alternation of commit and observation.
We prove inversion of *all* target steps, including partially observed runs.
Neither state nor action types need be finite, computable or decidable.
-/
namespace SfCore.Software

variable {S E : Type} (p : LTS S E)

inductive Run : S → List E → S → Prop where
  | done (s) : Run s [] s
  | next {s t u e es} : p.step s e t → Run t es u → Run s (e :: es) u

abbrev Store (S E : Type) := Config (fun _ : Unit => S) E

def compile (d : DeploymentUnit) : Arch Unit (fun _ => S) E where
  cells := fun _ =>
    { init := p.init
      step := fun s input t outs =>
        input = none ∧ ∃ e, p.step s e t ∧ outs = [(0,e)]
      concurrency := .singleWriter
      deployment := d }
  channels := [
    { src := .cell () 0, dst := .external 0, interaction := .asyncMsg,
      backpressure := .boundedBlock 1, locality := .moveDataToCompute, delivery := .fifoPerKey }]

def idle (s : S) : Store S E := ⟨fun _ => s, fun _ => []⟩
def pending (s : S) (e : E) : Store S E :=
  ⟨fun _ => s, fun i => if i = 0 then [e] else []⟩

variable (d : DeploymentUnit)

theorem initial : initConfig (compile p d) = idle p.init := rfl

private theorem single {α : Type} {a b : α} {i : Nat} (h : [a][i]? = some b) :
    i = 0 ∧ b = a := by
  cases i <;> simp_all [eq_comm]

theorem commit {s t : S} {e : E} (h : p.step s e t) :
    Step (compile p d) (idle s) .tau (pending t e) := by
  have step := Step.cellStepTick (arch := compile p d) (cfg := idle s) (n := ())
    (s' := t) (outs := [(0,e)]) (bufs' := (pending t e).buffers)
    ⟨rfl,e,h,rfl⟩ (.cons (cid := 0) (ch := (compile p d).channels[0]'(by exact Nat.zero_lt_succ 0)) rfl rfl
      (Nat.zero_lt_succ 0) (.nil _))
  exact step

theorem observe (t : S) (e : E) :
    Step (compile p d) (pending t e) (.output 0 e) (idle t) := by
  have step := Step.extOutput (arch := compile p d) (cfg := pending t e)
    (cid := 0) (ch := (compile p d).channels[0]'(by exact Nat.zero_lt_succ 0)) (m := e) (p := 0) (rest := []) rfl rfl rfl
  have same : setBuf (pending t e).buffers 0 [] = fun _ => [] := by
    funext i
    simp [pending, setBuf]
  rw [same] at step
  exact step

theorem idle_step {s : S} {ev : ObsEvent E} {c : Store S E}
    (h : Step (compile p d) (idle s) ev c) :
    ev = .tau ∧ ∃ e t, p.step s e t ∧ c = pending t e := by
  cases h with
  | extInput h src => obtain ⟨rfl,rfl⟩ := single h; contradiction
  | extOutput _ _ buf => cases buf
  | cellStepMsg _ _ buf => cases buf
  | @cellStepTick n t outs _ kernel route =>
    cases n
    obtain ⟨_,e,move,rfl⟩ := kernel
    cases route with
    | cons ch _ _ rest =>
      obtain ⟨rfl,rfl⟩ := single ch
      cases rest
      exact ⟨rfl,e,t,move,rfl⟩

theorem pending_step {s : S} {e : E} {ev : ObsEvent E} {c : Store S E}
    (h : Step (compile p d) (pending s e) ev c) :
    ev = .output 0 e ∧ c = idle s := by
  cases h with
  | extInput h src => obtain ⟨rfl,rfl⟩ := single h; contradiction
  | extOutput h dst buf =>
    obtain ⟨rfl,rfl⟩ := single h
    cases dst
    cases buf
    refine ⟨rfl, ?_⟩
    simp [pending, idle]
    funext i
    simp [setBuf]
  | cellStepMsg h dst => obtain ⟨rfl,rfl⟩ := single h; contradiction
  | cellStepTick kernel route =>
    obtain ⟨_,e',_,rfl⟩ := kernel
    cases route with
    | cons ch _ space _ =>
      obtain ⟨rfl,rfl⟩ := single ch
      exact False.elim (Nat.lt_irrefl 1 space)

/-- Contract the forced commit/observation pair into one labelled step. -/
def observed : LTS (Store S E) E where
  init := initConfig (compile p d)
  step := fun c e c' => ∃ mid,
    Step (compile p d) c .tau mid ∧ Step (compile p d) mid (.output 0 e) c'

theorem bisimilar : Bisimilar p (observed p d) := by
  refine ⟨fun s c => c = idle s, ⟨initial p d, ?_⟩, ⟨initial p d, ?_⟩⟩
  · rintro s _ e t rfl move
    exact ⟨_,⟨_,commit p d move,observe p d _ _⟩, rfl⟩
  · rintro _ s e c' rfl ⟨mid,h,k⟩
    obtain ⟨_,f,t,move,rfl⟩ := idle_step p d h
    obtain ⟨evt,rfl⟩ := pending_step p d k
    cases evt
    exact ⟨_,move,rfl⟩

/-- Recorded execution, with the internal commit before each output. -/
def record : List E → List (ObsEvent E)
  | [] => []
  | e :: es => .tau :: .output 0 e :: record es

theorem realize {s t : S} {es : List E} (run : Run p s es t) :
    Steps (compile p d) (idle s) (record es) (idle t) := by
  induction run with
  | done => exact .refl _
  | next move _ rest => exact .cons (commit p d move) (.cons (observe p d _ _) rest)

/-- No unaccounted execution, even if an observer stops between commit and delivery. -/
theorem invert (s : S) (tr : List (ObsEvent E)) (c : Store S E)
    (run : Steps (compile p d) (idle s) tr c) :
    (∃ es t, Run p s es t ∧ tr = record es ∧ c = idle t) ∨
    (∃ es t u e, Run p s es t ∧ p.step t e u ∧ tr = record es ++ [.tau] ∧ c = pending u e) := by
  cases run with
  | refl => exact .inl ⟨[],s,.done s,rfl,rfl⟩
  | cons h tail =>
    obtain ⟨rfl,e,t,m,rfl⟩ := idle_step p d h
    cases tail with
    | refl => exact .inr ⟨[],s,t,e,.done s,m,rfl,rfl⟩
    | cons out rest =>
      obtain ⟨rfl,rfl⟩ := pending_step p d out
      rcases invert t _ _ rest with ⟨es,u,r,rfl,rfl⟩ | ⟨es,u,v,f,r,n,rfl,rfl⟩
      · exact .inl ⟨e::es,u,.next m r,rfl,rfl⟩
      · exact .inr ⟨e::es,u,v,f,.next m r,n,rfl,rfl⟩
termination_by tr

@[simp] theorem recorded (es : List E) :
    visibleTrace (record es) = es.map (ObsEvent.output 0) := by
  induction es with
  | nil => rfl
  | cons e es ih => exact congrArg (ObsEvent.output 0 e :: ·) ih

/-- Finite source traces with their exact final state are precisely the
    drained executions. The trace is arbitrary on the architecture side. -/
theorem exact_run (s t : S) (es : List E) :
    Run p s es t ↔ ∃ tr, Steps (compile p d) (idle s) tr (idle t) ∧
        visibleTrace tr = es.map (ObsEvent.output 0) := by
  refine ⟨fun h => ⟨_,realize p d h, recorded es⟩, ?_⟩
  rintro ⟨tr,steps,eq⟩
  rcases invert p d s tr _ steps with ⟨xs,u,run,rfl,h⟩ | ⟨_,_,_,_,_,_,_,h⟩
  · have state : t = u := congrArg (fun c => c.cellState ()) h
    rw [recorded] at eq
    have actions : xs = es := (List.map_inj_right (fun _ _ h => by simpa using h)).mp eq
    rwa [← actions,state]
  · have bad := congrArg (fun c => c.buffers 0) h
    contradiction

/-- No fairness or termination premise. Each pair of target steps implements
    one transition, including on an infinite execution. -/
theorem infinite_run (states : Nat → S) (events : Nat → E) :
    (states 0 = p.init ∧ ∀ i, p.step (states i) (events i) (states (i+1))) ↔
    (idle (E := E) (states 0) = initConfig (compile p d) ∧
      ∀ i, ∃ c, Step (compile p d) (idle (states i)) .tau c ∧
        Step (compile p d) c (.output 0 (events i)) (idle (states (i+1)))) := by
  constructor
  · rintro ⟨h,move⟩
    exact ⟨congrArg idle h, fun i => ⟨_,commit p d (move i),observe p d _ _⟩⟩
  · rintro ⟨h,steps⟩
    refine ⟨congrArg (fun c => c.cellState ()) h,fun i => ?_⟩
    obtain ⟨c,a,b⟩ := steps i
    obtain ⟨_,e,t,move,rfl⟩ := idle_step p d a
    obtain ⟨evt,state⟩ := pending_step p d b
    have same : states (i+1) = t := congrArg (fun c => c.cellState ()) state
    injection evt with _ eq
    rwa [same,eq]

/-- Expand an infinite source execution into a stream indexed by individual
    steps of the architecture, preserving all events and stable states. -/
theorem realize_infinite (states : Nat → S) (events : Nat → E)
    (start : states 0 = p.init) (run : ∀ i, p.step (states i) (events i) (states (i+1))) :
    ∃ (cfg : Nat → Store S E) (tr : Nat → ObsEvent E),
      cfg 0 = initConfig (compile p d) ∧
      (∀ n, Step (compile p d) (cfg n) (tr n) (cfg (n+1))) ∧
      ∀ i, cfg (i*2) = idle (states i) ∧ tr (i*2+1) = .output 0 (events i) := by
  let cfg : Nat → Store S E := fun n =>
    if n % 2 = 0 then idle (states (n/2)) else pending (states (n/2+1)) (events (n/2))
  let tr : Nat → ObsEvent E := fun n =>
    if n % 2 = 0 then .tau else .output 0 (events (n/2))
  refine ⟨cfg,tr,congrArg idle start,?_,?_⟩
  · intro n
    by_cases even : n % 2 = 0
    · have odd : ¬(n+1) % 2 = 0 := by omega
      have eq : (n+1)/2 = n/2 := by omega
      simp only [cfg,tr,ite_eq_left even,ite_eq_right odd,eq]
      exact commit p d (run _)
    · have next : (n+1) % 2 = 0 := by omega
      have eq : (n+1)/2 = n/2+1 := by omega
      simp only [cfg,tr,ite_eq_right even,ite_eq_left next,eq]
      exact observe p d _ _
  · intro i
    have a : i*2 % 2 = 0 := by omega
    have b : ¬(i*2+1) % 2 = 0 := by omega
    have c : (i*2+1)/2 = i := by omega
    have e : i*2/2 = i := by omega
    simp only [cfg,tr,ite_eq_left a,ite_eq_right b,c,e,and_self]

/-- Recover the source from any infinite sequence of raw architecture steps.
    In particular the caller supplies no grouping of steps, liveness
    assumption or invariant about the queue. -/
theorem invert_infinite (cfg : Nat → Store S E) (tr : Nat → ObsEvent E)
    (start : cfg 0 = initConfig (compile p d))
    (run : ∀ n, Step (compile p d) (cfg n) (tr n) (cfg (n+1))) :
    ∃ (states : Nat → S) (events : Nat → E), states 0 = p.init ∧
      ∀ i, p.step (states i) (events i) (states (i+1)) ∧
        cfg (i*2) = idle (states i) ∧ tr (i*2) = .tau ∧
        cfg (i*2+1) = pending (states (i+1)) (events i) ∧
        tr (i*2+1) = .output 0 (events i) := by
  let states := fun i => (cfg (i*2)).cellState ()
  have pair (i : Nat) (h : cfg (i*2) = idle (states i)) :
      ∃ e t, p.step (states i) e t ∧ tr (i*2) = .tau ∧ cfg (i*2+1) = pending t e ∧
        tr (i*2+1) = .output 0 e ∧ cfg ((i+1)*2) = idle t := by
    have a := run (i*2)
    rw [h] at a
    obtain ⟨silent,e,t,move,mid⟩ := idle_step p d a
    have b := run (i*2+1)
    rw [mid] at b
    obtain ⟨out,next⟩ := pending_step p d b
    exact ⟨e,t,move,silent,mid,out,by rw [Nat.succ_mul]; exact next⟩
  have stable (i : Nat) : cfg (i*2) = idle (states i) := by
    induction i with
    | zero => simp only [states, Nat.zero_mul, start]; rfl
    | succ i ih =>
      obtain ⟨_,_,_,_,_,_,next⟩ := pair i ih
      unfold states
      rw [next]
      rfl
  refine ⟨states,fun i => Classical.choose (pair i (stable i)),?_,?_⟩
  · exact congrArg (fun c => c.cellState ()) start
  · intro i
    obtain ⟨t,move,silent,mid,out,next⟩ := Classical.choose_spec (pair i (stable i))
    have eq : states (i+1) = t := congrArg (fun c => c.cellState ()) next
    rw [eq]
    exact ⟨move,stable i,silent,mid,out⟩

end SfCore.Software
