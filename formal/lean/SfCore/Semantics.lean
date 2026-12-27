import SfCore.Syntax

/-!
# SF-Core: Small-Step Operational Semantics & Bisimulation

Defines the labelled transition system (LTS) semantics of any `Arch N S M`.
Routing follows declared channels and their buffer policies. Message types
share the carrier M. Delivery and placement metadata do not drive this LTS.
-/

namespace SfCore

/-- Functional update on a dependent per-cell state map. -/
def updateState {N : Type} [DecidableEq N] {S : N → Type}
    (st : (n : N) → S n) (n₀ : N) (s' : S n₀) : (n : N) → S n :=
  fun n => if h : n = n₀ then h ▸ s' else st n

@[simp]
theorem updateState_same {N : Type} [DecidableEq N] {S : N → Type}
    (st : (n : N) → S n) (n₀ : N) (s' : S n₀) :
    updateState st n₀ s' n₀ = s' := by
  simp [updateState]

theorem updateState_other {N : Type} [DecidableEq N] {S : N → Type}
    (st : (n : N) → S n) {n n₀ : N} (s' : S n₀) (h : n ≠ n₀) :
    updateState st n₀ s' n = st n := by
  simp [updateState, h]

/-- Append a message to channel `cid`'s FIFO buffer. -/
def pushBuf {M : Type} (bufs : Nat → List M) (cid : Nat) (m : M) : Nat → List M :=
  fun k => if k = cid then bufs k ++ [m] else bufs k

/-- Replace channel `cid`'s buffer with `rest` after consuming its head. -/
def setBuf {M : Type} (bufs : Nat → List M) (cid : Nat) (rest : List M) : Nat → List M :=
  fun k => if k = cid then rest else bufs k

@[simp]
theorem pushBuf_same {M : Type} (bufs : Nat → List M) (cid : Nat) (m : M) :
    pushBuf bufs cid m cid = bufs cid ++ [m] := by
  simp [pushBuf]

theorem pushBuf_other {M : Type} (bufs : Nat → List M) {cid k : Nat} (m : M) (h : k ≠ cid) :
    pushBuf bufs cid m k = bufs k := by
  simp [pushBuf, h]

def offerBuf {M : Type} (bp : BackpressureMode) (bufs : Nat → List M) (cid : Nat) (m : M) :
    Nat → List M :=
  fun k => if k = cid then bp.offer (bufs k) m else bufs k

@[simp] theorem offerBuf_same {M : Type} (bp : BackpressureMode) (bufs : Nat → List M)
    (cid : Nat) (m : M) : offerBuf bp bufs cid m cid = bp.offer (bufs cid) m := by
  simp [offerBuf]

theorem offerBuf_other {M : Type} (bp : BackpressureMode) (bufs : Nat → List M)
    {cid k : Nat} (m : M) (h : k ≠ cid) : offerBuf bp bufs cid m k = bufs k := by
  simp [offerBuf, h]

@[simp]
theorem setBuf_same {M : Type} (bufs : Nat → List M) (cid : Nat) (rest : List M) :
    setBuf bufs cid rest cid = rest := by
  simp [setBuf]

theorem setBuf_other {M : Type} (bufs : Nat → List M) {cid k : Nat} (rest : List M) (h : k ≠ cid) :
    setBuf bufs cid rest k = bufs k := by
  simp [setBuf, h]

/-- Runtime configuration of an architecture: per-cell private state and channel buffers. -/
structure Config {N : Type} (S : N → Type) (M : Type) where
  cellState : (n : N) → S n
  buffers   : Nat → List M

/-- Initial configuration with every cell at `init` and all channel buffers empty. -/
def initConfig {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) : Config S M :=
  { cellState := fun n => (arch.cells n).init
    buffers   := fun _ => [] }

/-- Observable boundary events vs internal silent steps (`tau`). -/
inductive ObsEvent (M : Type) where
  | input  (p : PortId) (m : M)
  | output (p : PortId) (m : M)
  | tau
  deriving DecidableEq, Repr

/-- Filter out internal `tau` events to obtain the externally visible trace. -/
def visibleTrace {M : Type} : List (ObsEvent M) → List (ObsEvent M)
  | [] => []
  | .tau :: rest => visibleTrace rest
  | ev :: rest => ev :: visibleTrace rest

@[simp]
theorem visibleTrace_nil {M : Type} : visibleTrace ([] : List (ObsEvent M)) = [] := rfl

@[simp]
theorem visibleTrace_tau {M : Type} (xs : List (ObsEvent M)) :
    visibleTrace (.tau :: xs) = visibleTrace xs := rfl

@[simp]
theorem visibleTrace_append {M : Type} (xs ys : List (ObsEvent M)) :
    visibleTrace (xs ++ ys) = visibleTrace xs ++ visibleTrace ys := by
  induction xs with
  | nil => rfl
  | cons x xs ih =>
    cases x <;> simp [visibleTrace, ih]

/-- Relational routing of a cell's emitted `(port, message)` pairs along declared outgoing channels. -/
inductive RouteOutputs {N : Type} {S : N → Type} {M : Type}
    (arch : Arch N S M) (src : N) :
    List (PortId × M) → (Nat → List M) → (Nat → List M) → Prop where
  | nil (bufs : Nat → List M) :
      RouteOutputs arch src [] bufs bufs
  | cons {p : PortId} {m : M} {rest : List (PortId × M)}
      {bufs bufs' : Nat → List M} {cid : Nat} {ch : Channel N}
      (hch : arch.channels[cid]? = some ch)
      (hsrc : ch.src = .cell src p)
      (hcap : ch.backpressure.allowsPush (bufs cid).length)
      (hrest : RouteOutputs arch src rest (offerBuf ch.backpressure bufs cid m) bufs') :
      RouteOutputs arch src ((p, m) :: rest) bufs bufs'

/-- Every buffer in `bufs` respects the capacity bound declared by its channel. -/
def BuffersBounded {N : Type} {S : N → Type} {M : Type}
    (arch : Arch N S M) (bufs : Nat → List M) : Prop :=
  ∀ (cid : Nat) (ch : Channel N),
    arch.channels[cid]? = some ch → ch.backpressure.respectsCap (bufs cid).length

theorem initConfig_bounded {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) :
    BuffersBounded arch (initConfig arch).buffers := by
  intro cid ch _
  exact BackpressureMode.respectsCap_zero ch.backpressure

theorem RouteOutputs.preserves_bounded {N : Type} {S : N → Type} {M : Type}
    {arch : Arch N S M} {src : N} {outs : List (PortId × M)}
    {bufs bufs' : Nat → List M}
    (hr : RouteOutputs arch src outs bufs bufs')
    (hb : BuffersBounded arch bufs) :
    BuffersBounded arch bufs' := by
  induction hr with
  | nil _ => exact hb
  | @cons p m rest cur fin cid ch hch hsrc hcap _ ih =>
    apply ih
    intro k ch' hch'
    by_cases hk : k = cid
    · subst hk
      rw [hch] at hch'
      injection hch' with heq
      subst heq
      rw [offerBuf_same]
      exact BackpressureMode.respectsCap_push m hcap
    · rw [offerBuf_other _ _ _ hk]
      exact hb k ch' hch'

theorem RouteOutputs.preserves_other_buf {N : Type} {S : N → Type} {M : Type}
    {arch : Arch N S M} {src : N} {outs : List (PortId × M)}
    {bufs bufs' : Nat → List M} {k : Nat}
    (hr : RouteOutputs arch src outs bufs bufs')
    (hnotSrc : ∀ p ch, arch.channels[k]? = some ch → ch.src ≠ .cell src p) :
    bufs' k = bufs k := by
  induction hr with
  | nil _ => rfl
  | @cons p m rest cur fin cid ch hch hsrc _ _ ih =>
    have hne : k ≠ cid := by
      intro heq
      subst heq
      exact hnotSrc p ch hch hsrc
    rw [ih, offerBuf_other _ _ _ hne]

/-- Small-step operational semantics of `Arch N S M`. -/
inductive Step {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    (arch : Arch N S M) : Config S M → ObsEvent M → Config S M → Prop where
  | extInput {cfg : Config S M} {cid : Nat} {ch : Channel N} {p : PortId} {m : M}
      (hch : arch.channels[cid]? = some ch)
      (hsrc : ch.src = .external p)
      (hcap : ch.backpressure.allowsPush (cfg.buffers cid).length) :
      Step arch cfg (.input p m)
        { cfg with buffers := offerBuf ch.backpressure cfg.buffers cid m }
  | extOutput {cfg : Config S M} {cid : Nat} {ch : Channel N}
      {p : PortId} {m : M} {rest : List M}
      (hch : arch.channels[cid]? = some ch)
      (hdst : ch.dst = .external p)
      (hbuf : cfg.buffers cid = m :: rest) :
      Step arch cfg (.output p m)
        { cfg with buffers := setBuf cfg.buffers cid rest }
  | cellStepMsg {cfg : Config S M} {n : N} {inCid : Nat} {inCh : Channel N}
      {inP : PortId} {m : M} {rest : List M} {s' : S n}
      {outs : List (PortId × M)} {bufs' : Nat → List M}
      (hch : arch.channels[inCid]? = some inCh)
      (hdst : inCh.dst = .cell n inP)
      (hbuf : cfg.buffers inCid = m :: rest)
      (hstep : (arch.cells n).step (cfg.cellState n) (some m) s' outs)
      (hroute : RouteOutputs arch n outs (setBuf cfg.buffers inCid rest) bufs') :
      Step arch cfg .tau
        { cellState := updateState cfg.cellState n s'
          buffers   := bufs' }
  | cellStepTick {cfg : Config S M} {n : N} {s' : S n}
      {outs : List (PortId × M)} {bufs' : Nat → List M}
      (hstep : (arch.cells n).step (cfg.cellState n) none s' outs)
      (hroute : RouteOutputs arch n outs cfg.buffers bufs') :
      Step arch cfg .tau
        { cellState := updateState cfg.cellState n s'
          buffers   := bufs' }

/-- Reflexive-transitive multi-step execution carrying its event trace. -/
inductive Steps {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    (arch : Arch N S M) : Config S M → List (ObsEvent M) → Config S M → Prop where
  | refl (cfg : Config S M) : Steps arch cfg [] cfg
  | cons {cfg₁ cfg₂ cfg₃ : Config S M} {ev : ObsEvent M} {evs : List (ObsEvent M)}
      (h1 : Step arch cfg₁ ev cfg₂) (h2 : Steps arch cfg₂ evs cfg₃) :
      Steps arch cfg₁ (ev :: evs) cfg₃

theorem Steps.single {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg₁ cfg₂ : Config S M} {ev : ObsEvent M}
    (h : Step arch cfg₁ ev cfg₂) : Steps arch cfg₁ [ev] cfg₂ :=
  .cons h (.refl _)

theorem Steps.trans {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg₁ cfg₂ cfg₃ : Config S M} {xs ys : List (ObsEvent M)}
    (h1 : Steps arch cfg₁ xs cfg₂) (h2 : Steps arch cfg₂ ys cfg₃) :
    Steps arch cfg₁ (xs ++ ys) cfg₃ := by
  induction h1 with
  | refl _ => exact h2
  | cons hs _ ih => exact .cons hs (ih h2)

/-- General labelled transition system interface for bisimulation proofs. -/
structure LTS (St Ev : Type) where
  init : St
  step : St → Ev → St → Prop

/-- Strong simulation relation between two labelled transition systems. -/
def IsSimulation {St₁ St₂ Ev : Type}
    (l₁ : LTS St₁ Ev) (l₂ : LTS St₂ Ev) (R : St₁ → St₂ → Prop) : Prop :=
  R l₁.init l₂.init ∧
  ∀ s₁ s₂ ev s₁', R s₁ s₂ → l₁.step s₁ ev s₁' →
    ∃ s₂', l₂.step s₂ ev s₂' ∧ R s₁' s₂'

/-- Strong bisimulation between two labelled transition systems. -/
def IsBisimulation {St₁ St₂ Ev : Type}
    (l₁ : LTS St₁ Ev) (l₂ : LTS St₂ Ev) (R : St₁ → St₂ → Prop) : Prop :=
  IsSimulation l₁ l₂ R ∧ IsSimulation l₂ l₁ (fun s₂ s₁ => R s₁ s₂)

def Bisimilar {St₁ St₂ Ev : Type} (l₁ : LTS St₁ Ev) (l₂ : LTS St₂ Ev) : Prop :=
  ∃ R, IsBisimulation l₁ l₂ R

end SfCore
