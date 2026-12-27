/-!
# SF-Core: Universal Language-Agnostic Architecture Metamodel (Syntax)

An abstraction of the declarations in `proto/sf/arch/v2/arch.proto`.
Several schema values are erased or grouped by their observable behavior.
It defines the six orthogonal primitives:
1. Algebraic data / wire types (`ProtoVal`)
2. Cells / stateful transition components (`CellSpec`)
3. Typed endpoints and channels (`Endpoint`, `Channel`)
4. Execution / concurrency discipline (`ConcurrencyModel`)
5. Data-flow locality & backpressure (`LocalityMode`, `BackpressureMode`, `DeliveryGuarantee`)
6. Deployment targets & composition combinators (`TargetLang`, `DeploymentUnit`, `Arch.*`)
-/

namespace SfCore

abbrev PortId := Nat

/-- Interaction mode of a port/channel (mirrors `sf.arch.v2.InteractionKind`). -/
inductive InteractionKind where
  | unspecified
  | syncRPC
  | asyncMsg
  | stream
  | batch
  | pubsub
  | sharedView
  | timerTick
  | signal
  deriving DecidableEq, Repr

/-- Execution & concurrency discipline of a cell (mirrors `sf.arch.v2.ConcurrencyModel`). -/
inductive ConcurrencyModel where
  | statelessParallel
  | singleWriter
  | partitionedSharded
  | dataflowPipeline
  | durableWorkflow
  | crdt
  deriving DecidableEq, Repr

/-- Data/compute locality strategy (mirrors `sf.arch.v2.LocalityMode`). -/
inductive LocalityMode where
  | unspecified
  | moveDataToCompute
  | moveComputeToData
  | zeroCopyShared
  deriving DecidableEq, Repr

/-- Backpressure & buffering discipline (mirrors `sf.arch.v2.BackpressureKind`). -/
inductive BackpressureMode where
  | unbounded
  | boundedRingBuffer (cap : Nat)
  | boundedBlock (cap : Nat)
  | dropOldest (cap : Nat)
  | dropNewest (cap : Nat)
  deriving DecidableEq, Repr

/-- Whether pushing one more element into a buffer of length `len` is permitted. -/
def BackpressureMode.allowsPush : BackpressureMode → Nat → Prop
  | .unbounded, _ => True
  | .boundedRingBuffer cap, len => len < cap
  | .boundedBlock cap, len => len < cap
  | .dropOldest cap, _ | .dropNewest cap, _ => 0 < cap

/-- Capacity invariant maintained by a buffer under its backpressure mode. -/
def BackpressureMode.respectsCap : BackpressureMode → Nat → Prop
  | .unbounded, _ => True
  | .boundedRingBuffer cap, len => len ≤ cap
  | .boundedBlock cap, len => len ≤ cap
  | .dropOldest cap, len | .dropNewest cap, len => len ≤ cap

/-- At capacity a dropping queue still accepts an offer. Trimming the
    prefix/suffix models which item is lost. Other modes require space. -/
def BackpressureMode.offer {M : Type} (bp : BackpressureMode) (xs : List M) (m : M) : List M :=
  match bp with
  | .dropOldest cap => (xs ++ [m]).drop (xs.length + 1 - cap)
  | .dropNewest cap => (xs ++ [m]).take cap
  | _ => xs ++ [m]

theorem BackpressureMode.drop_oldest_full {M : Type} (first m : M) (rest : List M) :
    (dropOldest (rest.length + 1)).offer (first :: rest) m = rest ++ [m] := by
  simp [offer]

theorem BackpressureMode.drop_newest_full {M : Type} (xs : List M) (m : M) :
    (dropNewest xs.length).offer xs m = xs := by
  simp [offer]

theorem BackpressureMode.respectsCap_zero (bp : BackpressureMode) :
    bp.respectsCap 0 := by
  cases bp <;> simp [BackpressureMode.respectsCap]

theorem BackpressureMode.respectsCap_push {M : Type} {bp : BackpressureMode} {xs : List M}
    (m : M) (h : bp.allowsPush xs.length) : bp.respectsCap (bp.offer xs m).length := by
  cases bp <;> simp [allowsPush, respectsCap, offer] at h ⊢ <;> omega

theorem BackpressureMode.respectsCap_pop {bp : BackpressureMode} {len : Nat}
    (h : bp.respectsCap len) : bp.respectsCap (len - 1) := by
  cases bp <;> simp [BackpressureMode.respectsCap] at h ⊢ <;> omega

/-- Delivery & ordering guarantee (mirrors `sf.arch.v2.DeliveryGuarantee`). -/
inductive DeliveryGuarantee where
  | unspecified
  | atMostOnce
  | atLeastOnce
  | exactlyOnce
  | causal
  | totalOrder
  | fifoPerKey
  deriving DecidableEq, Repr

/-- Target implementation language (mirrors `sf.arch.v2.TargetLanguage`). -/
inductive TargetLang where
  | go
  | java
  | rust
  | typescript
  | python
  | cpp
  deriving DecidableEq, Repr

/-- Deployment unit & locality zone metadata (mirrors `sf.arch.v2.DeploymentSpec`). -/
structure DeploymentUnit where
  unitId : String
  lang   : TargetLang
  zone   : String
  deriving DecidableEq, Repr

/-- Algebraic Protobuf-compatible value universe (products, sums, scalars, lists). -/
inductive ProtoVal where
  | unit
  | bool (b : Bool)
  | int  (z : Int)
  | nat  (n : Nat)
  | str  (s : String)
  | pair (a b : ProtoVal)
  | inl  (a : ProtoVal)
  | inr  (b : ProtoVal)
  | list (xs : List ProtoVal)
  deriving Repr

/-- A channel endpoint: either the system boundary or a specific cell's port. -/
inductive Endpoint (N : Type) where
  | external (p : PortId)
  | cell     (n : N) (p : PortId)
  deriving DecidableEq, Repr

def Endpoint.map {N₁ N₂ : Type} (f : N₁ → N₂) : Endpoint N₁ → Endpoint N₂
  | .external p => .external p
  | .cell n p   => .cell (f n) p

/-- A single stateful computational cell (mirrors `sf.arch.v2.CellOptions`). -/
structure CellSpec (S M : Type) where
  init        : S
  step        : S → Option M → S → List (PortId × M) → Prop
  concurrency : ConcurrencyModel
  deployment  : DeploymentUnit

/-- A typed directed channel between two endpoints (mirrors `sf.arch.v2.ChannelSpec`). -/
structure Channel (N : Type) where
  src          : Endpoint N
  dst          : Endpoint N
  interaction  : InteractionKind
  backpressure : BackpressureMode
  locality     : LocalityMode
  delivery     : DeliveryGuarantee
  deriving DecidableEq, Repr

def Channel.map {N₁ N₂ : Type} (f : N₁ → N₂) (ch : Channel N₁) : Channel N₂ :=
  { ch with src := ch.src.map f, dst := ch.dst.map f }

/-- A complete SF-Core architecture indexed by cell identity type `N`,
    heterogeneous per-cell state family `S : N → Type`, and message type `M`. -/
structure Arch (N : Type) (S : N → Type) (M : Type) where
  cells    : (n : N) → CellSpec (S n) M
  channels : List (Channel N)

namespace Arch

/-- Atomic single-cell architecture with one external input port and one external output port. -/
def atomic {S M : Type} (spec : CellSpec S M) (inPort outPort : PortId)
    (bp : BackpressureMode := .unbounded)
    (inter : InteractionKind := .asyncMsg)
    (loc : LocalityMode := .moveDataToCompute)
    (deliv : DeliveryGuarantee := .atLeastOnce) :
    Arch Unit (fun _ => S) M :=
  { cells := fun _ => spec
    channels :=
      [ { src := .external inPort, dst := .cell () inPort,
          interaction := inter, backpressure := bp, locality := loc, delivery := deliv },
        { src := .cell () outPort, dst := .external outPort,
          interaction := inter, backpressure := bp, locality := loc, delivery := deliv } ] }

/-- Parallel (tensor) composition `A₁ ⊗ A₂`. -/
def parallel {N₁ N₂ : Type} {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (a₁ : Arch N₁ S₁ M) (a₂ : Arch N₂ S₂ M) :
    Arch (N₁ ⊕ N₂) (Sum.elim S₁ S₂) M :=
  { cells := fun
      | .inl n₁ => a₁.cells n₁
      | .inr n₂ => a₂.cells n₂
    channels :=
      a₁.channels.map (Channel.map Sum.inl) ++
      a₂.channels.map (Channel.map Sum.inr) }

/-- Sequential pipeline composition `A₁ ≫ A₂` connecting `(srcCell, srcPort)` to `(dstCell, dstPort)`. -/
def pipe {N₁ N₂ : Type} {S₁ : N₁ → Type} {S₂ : N₂ → Type} {M : Type}
    (a₁ : Arch N₁ S₁ M) (a₂ : Arch N₂ S₂ M)
    (srcCell : N₁) (srcPort : PortId) (dstCell : N₂) (dstPort : PortId)
    (bp : BackpressureMode := .unbounded)
    (inter : InteractionKind := .stream)
    (loc : LocalityMode := .moveDataToCompute)
    (deliv : DeliveryGuarantee := .fifoPerKey) :
    Arch (N₁ ⊕ N₂) (Sum.elim S₁ S₂) M :=
  let p := parallel a₁ a₂
  { p with
    channels := p.channels ++
      [ { src := .cell (.inl srcCell) srcPort
          dst := .cell (.inr dstCell) dstPort
          interaction := inter
          backpressure := bp
          locality := loc
          delivery := deliv } ] }

/-- Feedback composition adding a directed channel inside an existing architecture. -/
def feedback {N : Type} {S : N → Type} {M : Type}
    (a : Arch N S M)
    (srcCell : N) (srcPort : PortId) (dstCell : N) (dstPort : PortId)
    (bp : BackpressureMode := .unbounded)
    (inter : InteractionKind := .asyncMsg)
    (loc : LocalityMode := .moveDataToCompute)
    (deliv : DeliveryGuarantee := .causal) :
    Arch N S M :=
  { a with
    channels := a.channels ++
      [ { src := .cell srcCell srcPort
          dst := .cell dstCell dstPort
          interaction := inter
          backpressure := bp
          locality := loc
          delivery := deliv } ] }

/-- Partitioned sharding combinator replicating an architecture across keys `K`,
    pinning each shard's deployment zone to `zoneOf k`. -/
def shard (K : Type) {N : Type} {S : N → Type} {M : Type}
    (a : Arch N S M) (zoneOf : K → String) (keys : List K)
    (loc : LocalityMode := .moveComputeToData) :
    Arch (K × N) (fun p => S p.2) M :=
  { cells := fun (k, n) =>
      let c := a.cells n
      { c with deployment := { c.deployment with zone := zoneOf k } }
    channels :=
      keys.flatMap fun k =>
        a.channels.map fun ch =>
          { ch with
            src := ch.src.map (fun n => (k, n))
            dst := ch.dst.map (fun n => (k, n))
            locality := loc } }

end Arch

/-- A channel is cross-zone when both endpoints are cells placed in different locality zones. -/
def Channel.isCrossZone {N : Type} {S : N → Type} {M : Type}
    (arch : Arch N S M) (ch : Channel N) : Bool :=
  match ch.src, ch.dst with
  | .cell s _, .cell d _ => (arch.cells s).deployment.zone != (arch.cells d).deployment.zone
  | _, _ => false

end SfCore
