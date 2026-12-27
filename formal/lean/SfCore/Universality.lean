import SfCore.Semantics

/-!
# Expressiveness of the abstract small-step language

* Counter-machine execution is simulated for every finite step count.
  This library does not derive general computability from first principles.
* Serialized interactive runs lift to asynchronous traces. The converse for
  arbitrary schedules is false, as witnessed by the echo counterexample.
* An independent receive/tick semantics on indexed directed edges agrees with
  the compiled distributed system on exact configurations and finite traces.
* Parallel composition preserves left steps. The pipe constructor adds a
  channel. Scheduling, eventual delivery, and fairness are separate questions.
-/

namespace SfCore

/-! ## Theorem 1: Computational Universality (2-Counter Minsky Machines) -/

/-- Instruction set of a Turing-complete 2-counter Minsky machine. -/
inductive MinskyInstr where
  | inc     (reg : Bool) (next : Nat)
  | decJump (reg : Bool) (nextNZ nextZ : Nat)
  | halt
  deriving DecidableEq, Repr

abbrev MinskyProg := Nat → MinskyInstr

/-- Machine configuration `(pc, r0, r1)`. -/
abbrev MinskyState := Nat × Nat × Nat

/-- Single deterministic step of a 2-counter Minsky machine. -/
def minskyStep (prog : MinskyProg) : MinskyState → MinskyState
  | (pc, r0, r1) =>
    match prog pc with
    | .inc false next => (next, r0 + 1, r1)
    | .inc true  next => (next, r0, r1 + 1)
    | .decJump false nextNZ nextZ =>
      match r0 with
      | 0     => (nextZ, 0, r1)
      | r0'+1 => (nextNZ, r0', r1)
    | .decJump true nextNZ nextZ =>
      match r1 with
      | 0     => (nextZ, r0, 0)
      | r1'+1 => (nextNZ, r0, r1')
    | .halt => (pc, r0, r1)

/-- Run a Minsky machine for exactly `k` steps. -/
def minskyRun (prog : MinskyProg) : Nat → MinskyState → MinskyState
  | 0, st => st
  | k + 1, st => minskyRun prog k (minskyStep prog st)

/-- Compile any 2-counter Minsky machine into an `SF-Core` architecture. -/
def compileMinsky (prog : MinskyProg) (init : MinskyState) :
    Arch Unit (fun _ => MinskyState) ProtoVal :=
  { cells := fun _ =>
      { init := init
        step := fun s optIn s' outs =>
          optIn = none ∧ s' = minskyStep prog s ∧ outs = []
        concurrency := .singleWriter
        deployment := { unitId := "minsky-core", lang := .go, zone := "local" } }
    channels := [] }

theorem minsky_step_forward (prog : MinskyProg) (init : MinskyState)
    (cfg : Config (fun _ : Unit => MinskyState) ProtoVal) :
    Step (compileMinsky prog init) cfg .tau
      { cfg with cellState := fun _ => minskyStep prog (cfg.cellState ()) } := by
  have h := Step.cellStepTick (arch := compileMinsky prog init) (cfg := cfg) (n := ())
    (s' := minskyStep prog (cfg.cellState ())) (outs := []) (bufs' := cfg.buffers)
    ⟨rfl, rfl, rfl⟩ (.nil cfg.buffers)
  have heq :
      ({ cellState := updateState cfg.cellState () (minskyStep prog (cfg.cellState ()))
         buffers := cfg.buffers } : Config (fun _ : Unit => MinskyState) ProtoVal) =
      { cfg with cellState := fun _ => minskyStep prog (cfg.cellState ()) } := by
    cases cfg
    congr
    funext u
    cases u
    simp
  rw [← heq]
  exact h

theorem minsky_steps_forward (prog : MinskyProg) (init : MinskyState) :
    ∀ (k : Nat) (cfg : Config (fun _ : Unit => MinskyState) ProtoVal),
      ∃ tr cfg',
        Steps (compileMinsky prog init) cfg tr cfg' ∧
        cfg'.cellState () = minskyRun prog k (cfg.cellState ()) ∧
        tr.length = k
  | 0, cfg => ⟨[], cfg, .refl cfg, rfl, rfl⟩
  | k + 1, cfg => by
    let cfg₁ : Config (fun _ : Unit => MinskyState) ProtoVal :=
      { cfg with cellState := fun _ => minskyStep prog (cfg.cellState ()) }
    have hs1 : Step (compileMinsky prog init) cfg .tau cfg₁ :=
      minsky_step_forward prog init cfg
    obtain ⟨tr, cfg', hrest, hst, hlen⟩ := minsky_steps_forward prog init k cfg₁
    refine ⟨.tau :: tr, cfg', .cons hs1 hrest, ?_, ?_⟩
    · simpa [cfg₁, minskyRun] using hst
    · simp [hlen]

theorem minsky_steps_sound (prog : MinskyProg) (init : MinskyState)
    {cfg cfg' : Config (fun _ : Unit => MinskyState) ProtoVal} {tr : List (ObsEvent ProtoVal)}
    (hsteps : Steps (compileMinsky prog init) cfg tr cfg') :
    cfg'.cellState () = minskyRun prog tr.length (cfg.cellState ()) := by
  induction hsteps with
  | refl _ => rfl
  | @cons c1 c2 c3 ev evs hs _ ih =>
    cases hs with
    | extInput hch => simp [compileMinsky] at hch
    | extOutput hch => simp [compileMinsky] at hch
    | cellStepMsg hch => simp [compileMinsky] at hch
    | cellStepTick hstep hroute =>
      rcases hstep with ⟨_, hs', houts⟩
      subst hs'
      subst houts
      rw [ih]
      simp [minskyRun, updateState_same]

/-- **Theorem 1 (Turing Completeness — Sound & Complete)**:
    For every 2-counter Minsky machine `prog`, initial state `init`, and step bound `k`,
    `compileMinsky prog init` simulates `prog` in lockstep (both directions). -/
theorem turing_completeness_sound_and_complete (prog : MinskyProg) (init : MinskyState) (k : Nat) :
    (∃ tr cfg',
      Steps (compileMinsky prog init) (initConfig (compileMinsky prog init)) tr cfg' ∧
      cfg'.cellState () = minskyRun prog k init ∧
      tr.length = k) ∧
    (∀ tr cfg',
      Steps (compileMinsky prog init) (initConfig (compileMinsky prog init)) tr cfg' →
      cfg'.cellState () = minskyRun prog tr.length init) :=
  ⟨minsky_steps_forward prog init k (initConfig (compileMinsky prog init)),
   fun _ _ h => minsky_steps_sound prog init h⟩

/-! ## Theorem 2: Interactive & Reactive Universality -/

/-- Arbitrary stateful, possibly nondeterministic, possibly infinite-state interactive software. -/
structure InteractiveSoftware (State In Out : Type) where
  init  : State
  trans : State → In → State → List Out → Prop

/-- Multi-step observable execution of an interactive software system. -/
inductive InteractiveRun {State In Out : Type} (sys : InteractiveSoftware State In Out) :
    State → List (ObsEvent (In ⊕ Out)) → State → Prop where
  | refl (s : State) : InteractiveRun sys s [] s
  | step {s s' s'' : State} {inp : In} {outs : List Out}
      {rest : List (ObsEvent (In ⊕ Out))}
      (ht : sys.trans s inp s' outs)
      (hrest : InteractiveRun sys s' rest s'') :
      InteractiveRun sys s
        ([.input 0 (.inl inp)] ++ outs.map (fun o => .output 1 (.inr o)) ++ rest)
        s''

/-- Embed any interactive software system into an `SF-Core` architecture. -/
def embedInteractive {State In Out : Type} (sys : InteractiveSoftware State In Out) :
    Arch Unit (fun _ => State) (In ⊕ Out) :=
  { cells := fun _ =>
      { init := sys.init
        step := fun s optIn s' outs =>
          match optIn with
          | some (.inl inp) =>
            ∃ os : List Out, sys.trans s inp s' os ∧ outs = os.map (fun o => (1, .inr o))
          | _ => False
        concurrency := .singleWriter
        deployment := { unitId := "interactive-cell", lang := .go, zone := "local" } }
    channels :=
      [ { src := .external 0, dst := .cell () 0,
          interaction := .asyncMsg, backpressure := .unbounded,
          locality := .moveDataToCompute, delivery := .atLeastOnce },
        { src := .cell () 1, dst := .external 1,
          interaction := .asyncMsg, backpressure := .unbounded,
          locality := .moveDataToCompute, delivery := .atLeastOnce } ] }

private def emptyBufs {M : Type} : Nat → List M := fun _ => []

private theorem routeOutputs_interactive {State In Out : Type}
    (sys : InteractiveSoftware State In Out)
    (os : List Out) (bufs : Nat → List (In ⊕ Out)) :
    RouteOutputs (embedInteractive sys) ()
      (os.map (fun o => (1, .inr o))) bufs
      (setBuf bufs 1 (bufs 1 ++ os.map .inr)) := by
  induction os generalizing bufs with
  | nil =>
    have heq : setBuf bufs 1 (bufs 1) = bufs := by
      funext k; by_cases hk : k = 1 <;> simp [setBuf, hk]
    simpa [heq] using RouteOutputs.nil bufs
  | cons o os ih =>
    have hch : (embedInteractive sys).channels[1]? =
        some { src := .cell () 1, dst := .external 1,
               interaction := .asyncMsg, backpressure := .unbounded,
               locality := .moveDataToCompute, delivery := .atLeastOnce } := rfl
    have hrest := ih (pushBuf bufs 1 (.inr o))
    have hbufEq :
        setBuf (pushBuf bufs 1 (.inr o)) 1 (pushBuf bufs 1 (.inr o) 1 ++ os.map .inr) =
        setBuf bufs 1 (bufs 1 ++ (o :: os).map .inr) := by
      funext k
      by_cases hk : k = 1
      · subst hk; simp [setBuf, pushBuf, List.append_assoc]
      · simp [setBuf, pushBuf, hk]
    rw [hbufEq] at hrest
    exact RouteOutputs.cons hch rfl trivial hrest

private theorem emitOutputs_interactive {State In Out : Type}
    (sys : InteractiveSoftware State In Out) (s : State) (os : List Out) :
    ∃ tr,
      Steps (embedInteractive sys)
        { cellState := fun _ => s, buffers := setBuf emptyBufs 1 (os.map .inr) }
        tr
        { cellState := fun _ => s, buffers := emptyBufs } ∧
      visibleTrace tr = os.map (fun o => .output 1 (.inr o)) := by
  induction os with
  | nil =>
    have hb : setBuf (emptyBufs (M := In ⊕ Out)) 1 [] = emptyBufs := by
      funext k; by_cases hk : k = 1 <;> simp [setBuf, emptyBufs, hk]
    exact ⟨[], by simpa [hb] using Steps.refl _, rfl⟩
  | cons o os ih =>
    obtain ⟨tr, hrest, hvis⟩ := ih
    have hch : (embedInteractive sys).channels[1]? =
        some { src := .cell () 1, dst := .external 1,
               interaction := .asyncMsg, backpressure := .unbounded,
               locality := .moveDataToCompute, delivery := .atLeastOnce } := rfl
    have hs : Step (embedInteractive sys)
        { cellState := fun _ => s, buffers := setBuf emptyBufs 1 ((o :: os).map .inr) }
        (.output 1 (.inr o))
        { cellState := fun _ => s, buffers := setBuf emptyBufs 1 (os.map .inr) } := by
      have h := Step.extOutput (arch := embedInteractive sys)
        (cfg := { cellState := fun _ => s, buffers := setBuf emptyBufs 1 ((o :: os).map .inr) })
        (cid := 1) (p := 1) (m := .inr o) (rest := os.map .inr)
        hch rfl (by simp [setBuf_same])
      have hbEq :
          setBuf (setBuf (emptyBufs (M := In ⊕ Out)) 1 ((o :: os).map .inr)) 1 (os.map .inr) =
          setBuf emptyBufs 1 (os.map .inr) := by
        funext k; by_cases hk : k = 1 <;> simp [setBuf, hk]
      dsimp only at h
      rw [hbEq] at h
      exact h
    exact ⟨.output 1 (.inr o) :: tr, .cons hs hrest, by simp [visibleTrace, hvis]⟩

/-- **Theorem 2a (Reactive Step Completeness)**:
    Every single transition of an arbitrary interactive software system is faithfully
    simulated by `embedInteractive sys` with the exact same observable I/O trace. -/
theorem reactive_step_complete {State In Out : Type}
    (sys : InteractiveSoftware State In Out)
    {s s' : State} {inp : In} {outs : List Out}
    (ht : sys.trans s inp s' outs) :
    ∃ tr,
      Steps (embedInteractive sys)
        { cellState := fun _ => s, buffers := emptyBufs }
        tr
        { cellState := fun _ => s', buffers := emptyBufs } ∧
      visibleTrace tr = [.input 0 (.inl inp)] ++ outs.map (fun o => .output 1 (.inr o)) := by
  let c0 : Config (fun _ : Unit => State) (In ⊕ Out) :=
    { cellState := fun _ => s, buffers := emptyBufs }
  let c1 : Config (fun _ : Unit => State) (In ⊕ Out) :=
    { cellState := fun _ => s, buffers := pushBuf emptyBufs 0 (.inl inp) }
  let c2 : Config (fun _ : Unit => State) (In ⊕ Out) :=
    { cellState := fun _ => s', buffers := setBuf emptyBufs 1 (outs.map .inr) }
  have hch0 : (embedInteractive sys).channels[0]? =
      some { src := .external 0, dst := .cell () 0,
             interaction := .asyncMsg, backpressure := .unbounded,
             locality := .moveDataToCompute, delivery := .atLeastOnce } := rfl
  have hs1 : Step (embedInteractive sys) c0 (.input 0 (.inl inp)) c1 :=
    Step.extInput hch0 rfl trivial
  have hpop : setBuf (pushBuf (emptyBufs (M := In ⊕ Out)) 0 (.inl inp)) 0 [] = emptyBufs := by
    funext k; by_cases hk : k = 0 <;> simp [setBuf, pushBuf, emptyBufs, hk]
  have hroute :
      RouteOutputs (embedInteractive sys) ()
        (outs.map (fun o => (1, .inr o)))
        (setBuf (pushBuf emptyBufs 0 (.inl inp)) 0 [])
        (setBuf emptyBufs 1 (outs.map .inr)) := by
    rw [hpop]
    simpa [emptyBufs] using routeOutputs_interactive sys outs emptyBufs
  have hs2 : Step (embedInteractive sys) c1 .tau c2 := by
    have h := Step.cellStepMsg (arch := embedInteractive sys) (cfg := c1) (n := ())
      (inCid := 0) (inP := 0) (m := .inl inp) (rest := []) (s' := s')
      (outs := outs.map (fun o => (1, .inr o)))
      (bufs' := setBuf emptyBufs 1 (outs.map .inr))
      hch0 rfl (by simp [c1, pushBuf_same, emptyBufs]) ⟨outs, ht, rfl⟩ hroute
    have hstEq : updateState c1.cellState () s' = fun _ => s' := by
      funext u; cases u; simp [updateState]
    simpa [c2, hstEq] using h
  obtain ⟨trOut, hs3, hvis3⟩ := emitOutputs_interactive sys s' outs
  refine ⟨.input 0 (.inl inp) :: .tau :: trOut, .cons hs1 (.cons hs2 hs3), ?_⟩
  simp [visibleTrace, hvis3]

/-- **Theorem 2b (Reactive Step Soundness)**:
    Any `cellStepMsg` executed by `embedInteractive sys` must come from a genuine
    transition of `sys`. -/
theorem reactive_step_sound {State In Out : Type}
    (sys : InteractiveSoftware State In Out)
    {s s' : State} {m : In ⊕ Out} {outs : List (PortId × (In ⊕ Out))}
    (hstep : ((embedInteractive sys).cells ()).step s (some m) s' outs) :
    ∃ (inp : In) (os : List Out),
      m = .inl inp ∧ sys.trans s inp s' os ∧ outs = os.map (fun o => (1, .inr o)) := by
  cases m with
  | inl inp =>
    rcases hstep with ⟨os, ht, houts⟩
    exact ⟨inp, os, rfl, ht, houts⟩
  | inr _ =>
    exact False.elim hstep

/-- **Theorem 2c (Multi-Step Reactive Trace Universality)**:
    Every finite observable execution of ANY interactive software system is faithfully
    realized by `embedInteractive sys` with the exact same visible trace. -/
theorem reactive_trace_universality {State In Out : Type}
    (sys : InteractiveSoftware State In Out)
    {s s' : State} {trace : List (ObsEvent (In ⊕ Out))}
    (hrun : InteractiveRun sys s trace s') :
    ∃ tr,
      Steps (embedInteractive sys)
        { cellState := fun _ => s, buffers := emptyBufs }
        tr
        { cellState := fun _ => s', buffers := emptyBufs } ∧
      visibleTrace tr = trace := by
  induction hrun with
  | refl s =>
    exact ⟨[], .refl _, rfl⟩
  | @step s1 s2 s3 inp outs rest ht _ ih =>
    obtain ⟨tr1, hs1, hv1⟩ := reactive_step_complete sys ht
    obtain ⟨tr2, hs2, hv2⟩ := ih
    refine ⟨tr1 ++ tr2, Steps.trans hs1 hs2, ?_⟩
    simp [visibleTrace_append, hv1, hv2]

/-! ## Theorem 3: Concurrent & Distributed Universality (Arbitrary Cyclic Networks) -/

/-- A multi-node asynchronous distributed system over an arbitrary directed graph
    (cycles explicitly permitted). Each edge is identified by its index in `edges`. -/
structure DistSystem (Node : Type) [DecidableEq Node] (LS : Node → Type) (Msg : Type) where
  edges : List (Node × Node)
  init  : (n : Node) → LS n
  step  : (n : Node) → LS n → Option Msg → LS n → List (Nat × Msg) → Prop

/-- Compile any distributed system into an `SF-Core` architecture with one channel per edge. -/
def compileDistSystem {Node : Type} [DecidableEq Node] {LS : Node → Type} {Msg : Type}
    (ds : DistSystem Node LS Msg) : Arch Node LS Msg :=
  { cells := fun n =>
      { init := ds.init n
        step := ds.step n
        concurrency := .singleWriter
        deployment := { unitId := "dist-cluster", lang := .go, zone := "cluster" } }
    channels := ds.edges.mapIdx fun cid (src, dst) =>
      { src := .cell src cid
        dst := .cell dst cid
        interaction := .asyncMsg
        backpressure := .unbounded
        locality := .moveDataToCompute
        delivery := .atLeastOnce } }

/-- Routing outputs in `compileDistSystem` mirrors pushing messages onto exact edge indices. -/
private theorem routeOutputs_dist_iff {Node : Type} [DecidableEq Node]
    {LS : Node → Type} {Msg : Type} (ds : DistSystem Node LS Msg)
    (src : Node) (outs : List (Nat × Msg)) (bufs bufs' : Nat → List Msg) :
    RouteOutputs (compileDistSystem ds) src outs bufs bufs' ↔
    (∀ (cid : Nat) (m : Msg), (cid, m) ∈ outs → ∃ dst, ds.edges[cid]? = some (src, dst)) ∧
    bufs' = outs.foldl (fun acc (cid, m) => pushBuf acc cid m) bufs := by
  constructor
  · intro hr
    induction hr with
    | nil _ => exact ⟨(fun _ _ h => nomatch h), rfl⟩
    | @cons p m rest cur fin cid ch hch hsrc _ _ ih =>
      simp only [compileDistSystem, List.getElem?_mapIdx] at hch
      cases he : ds.edges[cid]? with
      | none => simp [he] at hch
      | some e =>
        cases e with
        | mk s d =>
          simp [he] at hch
          subst hch
          simp only [Endpoint.cell.injEq] at hsrc
          rcases hsrc with ⟨hs, hp⟩
          subst hs; subst hp
          rcases ih with ⟨hmem, hfold⟩
          refine ⟨?_, hfold⟩
          intro k mk hk
          simp only [List.mem_cons] at hk
          rcases hk with heq | hk
          · injection heq with h1 h2; subst h1; subst h2
            exact ⟨d, he⟩
          · exact hmem k mk hk
  · intro ⟨hmem, hfold⟩
    subst hfold
    induction outs generalizing bufs with
    | nil => exact .nil bufs
    | cons pm rest ih =>
      cases pm with
      | mk cid m =>
        obtain ⟨dst, he⟩ := hmem cid m (by simp)
        have hch : (compileDistSystem ds).channels[cid]? =
            some { src := .cell src cid
                   dst := .cell dst cid
                   interaction := .asyncMsg
                   backpressure := .unbounded
                   locality := .moveDataToCompute
                   delivery := .atLeastOnce } := by
          simp [compileDistSystem, List.getElem?_mapIdx, he]
        exact .cons hch rfl trivial (ih (pushBuf bufs cid m) (fun k mk hk => hmem k mk (by simp [hk])))

/-- **Theorem 3a (Distributed Universality — Forward)**:
    Every message-driven transition in an arbitrary (possibly cyclic) distributed system
    executes as a single `Step` in `compileDistSystem ds`. -/
theorem distributed_universality_forward {Node : Type} [DecidableEq Node]
    {LS : Node → Type} {Msg : Type} (ds : DistSystem Node LS Msg)
    {cfg : Config LS Msg} {n : Node} {inCid : Nat} {src : Node}
    {m : Msg} {rest : List Msg} {s' : LS n} {outs : List (Nat × Msg)}
    (hedge : ds.edges[inCid]? = some (src, n))
    (hbuf : cfg.buffers inCid = m :: rest)
    (hstep : ds.step n (cfg.cellState n) (some m) s' outs)
    (hvalid : ∀ cid om, (cid, om) ∈ outs → ∃ dst, ds.edges[cid]? = some (n, dst)) :
    Step (compileDistSystem ds) cfg .tau
      { cellState := updateState cfg.cellState n s'
        buffers := outs.foldl (fun acc (cid, om) => pushBuf acc cid om) (setBuf cfg.buffers inCid rest) } := by
  have hch : (compileDistSystem ds).channels[inCid]? =
      some { src := .cell src inCid
             dst := .cell n inCid
             interaction := .asyncMsg
             backpressure := .unbounded
             locality := .moveDataToCompute
             delivery := .atLeastOnce } := by
    simp [compileDistSystem, List.getElem?_mapIdx, hedge]
  have hr := (routeOutputs_dist_iff ds n outs (setBuf cfg.buffers inCid rest) _).mpr ⟨hvalid, rfl⟩
  exact Step.cellStepMsg hch rfl hbuf hstep hr

/-- A coarse backward projection of a compiled step, retaining the node
    relation and allowed destinations. See distributed_step_iff for FIFO effects. -/
theorem distributed_universality_backward {Node : Type} [DecidableEq Node]
    {LS : Node → Type} {Msg : Type} (ds : DistSystem Node LS Msg)
    {cfg cfg' : Config LS Msg} {ev : ObsEvent Msg}
    (hs : Step (compileDistSystem ds) cfg ev cfg') :
    ev = .tau ∧
    ∃ (n : Node) (optIn : Option Msg) (s' : LS n) (outs : List (Nat × Msg)),
      ds.step n (cfg.cellState n) optIn s' outs ∧
      cfg'.cellState = updateState cfg.cellState n s' ∧
      (∀ cid om, (cid, om) ∈ outs → ∃ dst, ds.edges[cid]? = some (n, dst)) := by
  cases hs with
  | @extInput cid ch p m hch hsrc _ =>
    simp [compileDistSystem, List.getElem?_mapIdx] at hch
    rcases hch with ⟨a, b, _, rfl⟩
    simp at hsrc
  | @extOutput cid ch p m rest hch hdst _ =>
    simp [compileDistSystem, List.getElem?_mapIdx] at hch
    rcases hch with ⟨a, b, _, rfl⟩
    simp at hdst
  | @cellStepMsg n inCid inCh inP m rest s' outs bufs' _ _ _ hstep hroute =>
    have ⟨hvalid, _⟩ := (routeOutputs_dist_iff ds n outs _ bufs').mp hroute
    exact ⟨rfl, n, some m, s', outs, hstep, rfl, hvalid⟩
  | @cellStepTick n s' outs bufs' hstep hroute =>
    have ⟨hvalid, _⟩ := (routeOutputs_dist_iff ds n outs _ bufs').mp hroute
    exact ⟨rfl, n, none, s', outs, hstep, rfl, hvalid⟩

section Distributed
variable {N : Type} [DecidableEq N] {S : N → Type} {M : Type}

/-- Source semantics with explicit FIFO effects. A receive removes precisely
    the head at its declared incoming edge before appending ordered sends.
    A tick does not dequeue. In particular a self-loop uses the post-pop FIFO. -/
inductive DistStep (ds : DistSystem N S M) : Config S M → Config S M → Prop where
  | receive {cfg : Config S M} {n src : N} {i : Nat} {m : M} {tail : List M}
      {s : S n} {outs : List (Nat × M)}
      (edge : ds.edges[i]? = some (src, n)) (head : cfg.buffers i = m :: tail)
      (kernel : ds.step n (cfg.cellState n) (some m) s outs)
      (declared : ∀ j x, (j,x) ∈ outs → ∃ d, ds.edges[j]? = some (n,d)) :
      DistStep ds cfg
        { cellState := updateState cfg.cellState n s
          buffers := outs.foldl (fun bs o => pushBuf bs o.1 o.2) (setBuf cfg.buffers i tail) }
  | tick {cfg : Config S M} {n : N} {s : S n} {outs : List (Nat × M)}
      (kernel : ds.step n (cfg.cellState n) none s outs)
      (declared : ∀ j x, (j,x) ∈ outs → ∃ d, ds.edges[j]? = some (n,d)) :
      DistStep ds cfg
        { cellState := updateState cfg.cellState n s
          buffers := outs.foldl (fun bs o => pushBuf bs o.1 o.2) cfg.buffers }

theorem distributed_step_iff (ds : DistSystem N S M)
    {cfg cfg' : Config S M} {ev : ObsEvent M} :
    Step (compileDistSystem ds) cfg ev cfg' ↔ ev = .tau ∧ DistStep ds cfg cfg' := by
  constructor
  · intro h
    cases h with
    | @extInput _ _ _ _ hch hsrc _ =>
      simp [compileDistSystem, List.getElem?_mapIdx] at hch
      rcases hch with ⟨_, _, _, rfl⟩
      cases hsrc
    | @extOutput _ _ _ _ _ hch hdst _ =>
      simp [compileDistSystem, List.getElem?_mapIdx] at hch
      rcases hch with ⟨_, _, _, rfl⟩
      cases hdst
    | @cellStepMsg n i ch p m tail s outs bs hch hdst hbuf kernel route =>
      simp [compileDistSystem, List.getElem?_mapIdx] at hch
      rcases hch with ⟨src, dst, edge, rfl⟩
      obtain ⟨rfl, rfl⟩ := Endpoint.cell.inj hdst
      obtain ⟨valid, rfl⟩ := (routeOutputs_dist_iff ds _ _ _ _).mp route
      exact ⟨rfl, .receive edge hbuf kernel valid⟩
    | cellStepTick kernel route =>
      obtain ⟨valid, rfl⟩ := (routeOutputs_dist_iff ds _ _ _ _).mp route
      exact ⟨rfl, .tick kernel valid⟩
  · rintro ⟨rfl, step⟩
    cases step with
    | receive edge head kernel valid =>
      exact distributed_universality_forward ds edge head kernel valid
    | tick kernel valid =>
      exact .cellStepTick kernel ((routeOutputs_dist_iff ds _ _ _ _).mpr ⟨valid, rfl⟩)

inductive DistRun (ds : DistSystem N S M) : Config S M → Nat → Config S M → Prop where
  | done (c) : DistRun ds c 0 c
  | next {a b c k} (one : DistStep ds a b) (tail : DistRun ds b k c) : DistRun ds a (k+1) c

theorem distributed_trace_iff (ds : DistSystem N S M)
    {a b : Config S M} {tr : List (ObsEvent M)} :
    Steps (compileDistSystem ds) a tr b ↔
      ∃ n, tr = List.replicate n .tau ∧ DistRun ds a n b := by
  constructor
  · intro h
    induction h with
    | refl _ => exact ⟨0, rfl, .done _⟩
    | cons first _ ih =>
      obtain ⟨n, rfl, run⟩ := ih
      obtain ⟨rfl, step⟩ := (distributed_step_iff ds).mp first
      exact ⟨n+1, by rw [List.replicate_succ], .next step run⟩
  · rintro ⟨n, rfl, run⟩
    induction run with
    | done _ => exact .refl _
    | next one _ ih =>
      rw [List.replicate_succ]
      exact .cons ((distributed_step_iff ds).mpr ⟨rfl, one⟩) ih

end Distributed

/-! ## Theorem 4: Compositional & Hierarchical Architectural Growth -/

/-- **Theorem 4a (Parallel Non-Interference)**:
    In `Arch.parallel a₁ a₂`, any transition executed by a left cell `.inl n₁`
    leaves every right cell `.inr n₂`'s private state completely unchanged. -/
theorem parallel_noninterference_left {N₁ N₂ : Type} [DecidableEq N₁] [DecidableEq N₂]
    {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (_a₁ : Arch N₁ S₁ M) (_a₂ : Arch N₂ S₂ M)
    (cfg : Config (Sum.elim S₁ S₂) M) (n₁ : N₁) (s' : S₁ n₁) (n₂ : N₂) :
    updateState cfg.cellState (.inl n₁) s' (.inr n₂) = cfg.cellState (.inr n₂) := by
  simp [updateState]; rfl

/-- Symmetric non-interference for right cells leaving left cells unchanged. -/
theorem parallel_noninterference_right {N₁ N₂ : Type} [DecidableEq N₁] [DecidableEq N₂]
    {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (_a₁ : Arch N₁ S₁ M) (_a₂ : Arch N₂ S₂ M)
    (cfg : Config (Sum.elim S₁ S₂) M) (n₂ : N₂) (s' : S₂ n₂) (n₁ : N₁) :
    updateState cfg.cellState (.inr n₂) s' (.inl n₁) = cfg.cellState (.inl n₁) := by
  simp [updateState]; rfl

private theorem getElem?_append_left_some {α : Type} {xs ys : List α} {i : Nat} {a : α}
    (h : xs[i]? = some a) : (xs ++ ys)[i]? = some a := by
  rcases Nat.lt_or_ge i xs.length with hi | hge
  · rw [List.getElem?_append_left hi, h]
  · simp [List.getElem?_eq_none hge] at h

private theorem routeOutputs_parallel_left {N₁ N₂ : Type}
    {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (a₁ : Arch N₁ S₁ M) (a₂ : Arch N₂ S₂ M)
    {src : N₁} {outs : List (PortId × M)} {bufs bufs' : Nat → List M}
    (hr : RouteOutputs a₁ src outs bufs bufs') :
    RouteOutputs (Arch.parallel a₁ a₂) (.inl src) outs bufs bufs' := by
  induction hr with
  | nil bufs => exact .nil bufs
  | @cons p m rest cur fin cid ch hch hsrc hcap _ ih =>
    have hch' : (Arch.parallel a₁ a₂).channels[cid]? =
        some (Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) ch) := by
      simp only [Arch.parallel]
      apply getElem?_append_left_some
      simp [List.getElem?_map, hch]
    have hsrc' : (Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) ch).src = .cell (.inl src) p := by
      simp [Channel.map, Endpoint.map, hsrc]
    exact .cons hch' hsrc' hcap ih

/-- **Theorem 4b (Parallel Lifting)**:
    Any step taken by `a₁` lifts identically into `Arch.parallel a₁ a₂`,
    leaving every state in `a₂` invariant. -/
theorem parallel_lift_left {N₁ N₂ : Type} [DecidableEq N₁] [DecidableEq N₂]
    {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (a₁ : Arch N₁ S₁ M) (a₂ : Arch N₂ S₂ M)
    (st₂ : (n₂ : N₂) → S₂ n₂)
    {cfg₁ cfg₁' : Config S₁ M} {ev : ObsEvent M}
    (hs : Step a₁ cfg₁ ev cfg₁') :
    Step (Arch.parallel a₁ a₂)
      { cellState := fun x => match x with | .inl n₁ => cfg₁.cellState n₁ | .inr n₂ => st₂ n₂
        buffers := cfg₁.buffers }
      ev
      { cellState := fun x => match x with | .inl n₁ => cfg₁'.cellState n₁ | .inr n₂ => st₂ n₂
        buffers := cfg₁'.buffers } := by
  cases hs with
  | @extInput cid ch p m hch hsrc hcap =>
    have hch' : (Arch.parallel a₁ a₂).channels[cid]? =
        some (Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) ch) := by
      simp only [Arch.parallel]
      apply getElem?_append_left_some
      simp [List.getElem?_map, hch]
    exact Step.extInput hch' (by simp [Channel.map, Endpoint.map, hsrc]) hcap
  | @extOutput cid ch p m rest hch hdst hbuf =>
    have hch' : (Arch.parallel a₁ a₂).channels[cid]? =
        some (Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) ch) := by
      simp only [Arch.parallel]
      apply getElem?_append_left_some
      simp [List.getElem?_map, hch]
    exact Step.extOutput hch' (by simp [Channel.map, Endpoint.map, hdst]) hbuf
  | @cellStepMsg n inCid inCh inP m rest s' outs bufs' hch hdst hbuf hstep hroute =>
    have hch' : (Arch.parallel a₁ a₂).channels[inCid]? =
        some (Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) inCh) := by
      simp only [Arch.parallel]
      apply getElem?_append_left_some
      simp [List.getElem?_map, hch]
    let stInit : (x : N₁ ⊕ N₂) → Sum.elim S₁ S₂ x :=
      fun x => match x with | .inl n₁ => cfg₁.cellState n₁ | .inr n₂ => st₂ n₂
    have h := Step.cellStepMsg (arch := Arch.parallel a₁ a₂)
      (cfg := { cellState := stInit, buffers := cfg₁.buffers })
      (n := .inl n) (inCid := inCid) (inCh := Channel.map (Sum.inl : N₁ → N₁ ⊕ N₂) inCh)
      (inP := inP) (m := m) (rest := rest) (s' := s') (outs := outs) (bufs' := bufs')
      hch' (by simp [Channel.map, Endpoint.map, hdst]) hbuf hstep
      (routeOutputs_parallel_left a₁ a₂ hroute)
    have hstEq :
        updateState stInit (.inl n) s' =
        (fun x => match x with | .inl n₁ => updateState cfg₁.cellState n s' n₁ | .inr n₂ => st₂ n₂) := by
      funext x
      cases x with
      | inl n₁ =>
        by_cases h1 : n₁ = n
        · subst h1; simp [updateState]
        · simp [updateState, stInit, h1]
      | inr n₂ =>
        simp [updateState, stInit]
    simpa [stInit, hstEq] using h
  | @cellStepTick n s' outs bufs' hstep hroute =>
    let stInit : (x : N₁ ⊕ N₂) → Sum.elim S₁ S₂ x :=
      fun x => match x with | .inl n₁ => cfg₁.cellState n₁ | .inr n₂ => st₂ n₂
    have h := Step.cellStepTick (arch := Arch.parallel a₁ a₂)
      (cfg := { cellState := stInit, buffers := cfg₁.buffers })
      (n := .inl n) (s' := s') (outs := outs) (bufs' := bufs')
      hstep (routeOutputs_parallel_left a₁ a₂ hroute)
    have hstEq :
        updateState stInit (.inl n) s' =
        (fun x => match x with | .inl n₁ => updateState cfg₁.cellState n s' n₁ | .inr n₂ => st₂ n₂) := by
      funext x
      cases x with
      | inl n₁ =>
        by_cases h1 : n₁ = n
        · subst h1; simp [updateState]
        · simp [updateState, stInit, h1]
      | inr n₂ =>
        simp [updateState, stInit]
    simpa [stInit, hstEq] using h

/-- **Theorem 4c (Pipeline Composition Channel Existence)**:
    In `Arch.pipe a₁ a₂ srcCell srcPort dstCell dstPort`, the inter-stage connecting
    channel exists at the exact index `(Arch.parallel a₁ a₂).channels.length`, linking
    stage 1's output port directly to stage 2's input port. -/
theorem pipe_channel_exists {N₁ N₂ : Type} {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (a₁ : Arch N₁ S₁ M) (a₂ : Arch N₂ S₂ M)
    (srcCell : N₁) (srcPort : PortId) (dstCell : N₂) (dstPort : PortId)
    (bp : BackpressureMode) (inter : InteractionKind) (loc : LocalityMode) (deliv : DeliveryGuarantee) :
    let piped := Arch.pipe a₁ a₂ srcCell srcPort dstCell dstPort bp inter loc deliv
    let cid := (Arch.parallel a₁ a₂).channels.length
    piped.channels[cid]? = some
      { src := .cell (.inl srcCell) srcPort
        dst := .cell (.inr dstCell) dstPort
        interaction := inter
        backpressure := bp
        locality := loc
        delivery := deliv } := by
  simp [Arch.pipe]

/-- With an enabled source and a willing sink, a fresh nonzero-capacity
    bridge admits a two-step execution delivering exactly the emitted message.
    This is an existence result. It does not assume a fair scheduler. -/
theorem pipe_delivery {N₁ N₂ : Type} [DecidableEq N₁] [DecidableEq N₂]
    {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (left : Arch N₁ S₁ M) (right : Arch N₂ S₂ M)
    (src : N₁) (dst : N₂) (outPort inPort extra : Nat) (m : M)
    (s₁ : S₁ src) (s₂ : S₂ dst)
    (emit : (left.cells src).step (left.cells src).init none s₁ [(outPort, m)])
    (receive : (right.cells dst).step (right.cells dst).init (some m) s₂ []) :
    let pipe := Arch.pipe left right src outPort dst inPort (.boundedBlock (extra+1))
    let cid := (Arch.parallel left right).channels.length
    ∃ mid final, Step pipe (initConfig pipe) .tau mid ∧ mid.buffers cid = [m] ∧
      Step pipe mid .tau final ∧ final.buffers cid = [] ∧
      final.cellState (.inl src) = s₁ ∧ final.cellState (.inr dst) = s₂ := by
  intro pipe cid
  have bridge := pipe_channel_exists left right src outPort dst inPort
    (.boundedBlock (extra+1)) .stream .moveDataToCompute .fifoPerKey
  let start := initConfig pipe
  let mid : Config (Sum.elim S₁ S₂) M :=
    { cellState := updateState start.cellState (.inl src) s₁
      buffers := offerBuf (.boundedBlock (extra+1)) start.buffers cid m }
  have first : Step pipe start .tau mid :=
    .cellStepTick (arch := pipe) (cfg := start) (n := .inl src) (s' := s₁)
      (outs := [(outPort,m)]) emit
      (.cons bridge rfl (Nat.zero_lt_succ extra) (.nil _))
  have queued : mid.buffers cid = [m] := by
    simp [mid, start, initConfig, BackpressureMode.offer]
  have enabled : (pipe.cells (.inr dst)).step (mid.cellState (.inr dst)) (some m) s₂ [] := by
    simp only [mid, updateState, reduceCtorEq, ↓reduceDIte]
    exact receive
  have second := Step.cellStepMsg (arch := pipe) (cfg := mid) (n := .inr dst)
    (inCid := cid) (inP := inPort) (s' := s₂) bridge rfl queued enabled (.nil _)
  refine ⟨mid, _, first, queued, second, ?_, ?_, ?_⟩
  · exact setBuf_same _ _ _
  · simp [mid, updateState]
  · simp [updateState]

end SfCore
