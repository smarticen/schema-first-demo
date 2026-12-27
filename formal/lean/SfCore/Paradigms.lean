import SfCore.Semantics

/-!
# State isolation, abstract queue bounds, locality, merge convergence and sync paths

These properties use the small-step model. Thread scheduling, physical memory,
cross-replica delivery and progress of implementations are outside this model.
-/

namespace SfCore

/-! ## Paradigm 1: Actor Model & State Isolation -/

structure ActorSystem (ActorId : Type) [DecidableEq ActorId] (AS : ActorId → Type) (Msg : Type) where
  init    : (a : ActorId) → AS a
  receive : (a : ActorId) → AS a → Msg → AS a → List (ActorId × Msg) → Prop
  edges   : List (ActorId × ActorId)
  /-- Only explicitly exposed actors may receive external messages. -/
  ingress : List ActorId := []

namespace ActorSystem

variable {A : Type} [DecidableEq A] {S : A → Type} {M : Type}

def link (cid : Nat) (edge : A × A) : Channel A :=
  { src := .cell edge.1 cid, dst := .cell edge.2 0, interaction := .asyncMsg
    backpressure := .unbounded, locality := .moveDataToCompute, delivery := .causal }

def inbox (port : Nat) (a : A) : Channel A :=
  { src := .external port, dst := .cell a 0, interaction := .asyncMsg
    backpressure := .unbounded, locality := .moveDataToCompute, delivery := .causal }

/-- A destination chooses its declared edge index. Parallel edges to the
    same recipient use the first declaration. No receiver identity is erased. -/
def outputs (sys : ActorSystem A S M) (a : A) (sends : List (A × M)) :
    List (PortId × M) :=
  sends.map fun (d, m) => (sys.edges.idxOf (a, d), m)

end ActorSystem

/-- Embed an Actor system into `SF-Core` with `ConcurrencyModel.singleWriter` and `asyncMsg`. -/
def embedActors {ActorId : Type} [DecidableEq ActorId] {AS : ActorId → Type} {Msg : Type}
    (sys : ActorSystem ActorId AS Msg) : Arch ActorId AS Msg :=
  { cells := fun a =>
      { init := sys.init a
        step := fun s optIn s' outs =>
          match optIn with
          | some m =>
            ∃ sends : List (ActorId × Msg),
              sys.receive a s m s' sends ∧
              outs = sys.outputs a sends ∧
              ∀ d msg, (d, msg) ∈ sends → (a, d) ∈ sys.edges
          | none => False
        concurrency := .singleWriter
        deployment := { unitId := "actor-mesh", lang := .go, zone := "cluster" } }
    channels := sys.edges.mapIdx ActorSystem.link ++ sys.ingress.mapIdx ActorSystem.inbox }

section Routing
variable {A : Type} [DecidableEq A] {S : A → Type} {M : Type}
    (sys : ActorSystem A S M)

theorem actor_declared_link {a d : A} (mem : (a, d) ∈ sys.edges) :
    let i := sys.edges.idxOf (a, d)
    (embedActors sys).channels[i]? = some (ActorSystem.link i (a, d)) := by
  have h := List.idxOf_lt_length_iff.mpr mem
  dsimp [embedActors]
  rw [List.getElem?_append_left (by simpa using h), List.getElem?_mapIdx,
    List.getElem?_eq_getElem h, List.getElem_idxOf h]
  rfl

theorem actor_source_identifies_edge {cid p : Nat} {ch : Channel A} {a : A}
    (hc : (embedActors sys).channels[cid]? = some ch)
    (hs : ch.src = .cell a p) : cid = p := by
  dsimp [embedActors] at hc
  by_cases h : cid < sys.edges.length
  · rw [List.getElem?_append_left (by simpa using h), List.getElem?_mapIdx,
      List.getElem?_eq_getElem h] at hc
    cases hc
    exact (Endpoint.cell.inj hs).2
  · rw [List.getElem?_append_right (by simpa using Nat.le_of_not_gt h),
      List.getElem?_mapIdx] at hc
    rcases Option.map_eq_some_iff.mp hc with ⟨_, _, rfl⟩
    cases hs

/-- Every well-addressed finite send list has exactly its specified effect,
    including repeated sends to the same mailbox in emission order. -/
theorem actor_routing_exact (a : A) (sends : List (A × M))
    (valid : ∀ d m, (d, m) ∈ sends → (a, d) ∈ sys.edges) (before after : Nat → List M) :
    RouteOutputs (embedActors sys) a (sys.outputs a sends) before after ↔
      after = sends.foldl (fun bs dm => pushBuf bs (sys.edges.idxOf (a, dm.1)) dm.2) before := by
  induction sends generalizing before with
  | nil =>
    constructor
    · intro r
      cases r
      rfl
    · rintro rfl
      exact .nil _
  | cons dm rest ih =>
    rcases dm with ⟨d, m⟩
    have hc := actor_declared_link sys (valid d m (by simp))
    have tail := ih (fun z u h => valid z u (List.mem_cons_of_mem _ h))
    constructor
    · intro r
      cases r with
      | @cons _ _ _ _ _ cid ch he hsrc _ routed =>
        have hi := actor_source_identifies_edge sys he hsrc
        subst cid
        rw [hc] at he
        cases he
        exact (tail (pushBuf before (sys.edges.idxOf (a,d)) m)).mp routed
    · intro result
      exact .cons hc rfl trivial ((tail (pushBuf before (sys.edges.idxOf (a,d)) m)).mpr result)

end Routing

/-- Isolation obtained directly from an arbitrary global transition, with
    no assumption about which actor fired or how its state was updated. -/
theorem step_changes_at_most_one {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg cfg' : Config S M} {ev : ObsEvent M} {a b : N}
    (hne : a ≠ b) (step : Step arch cfg ev cfg') :
    cfg'.cellState a = cfg.cellState a ∨ cfg'.cellState b = cfg.cellState b := by
  cases step with
  | extInput | extOutput => exact .inl rfl
  | @cellStepMsg n _ _ _ _ _ s' _ _ | @cellStepTick n s' _ _ =>
    by_cases h : a = n
    · subst a
      exact .inr (updateState_other cfg.cellState s' (Ne.symm hne))
    · exact .inl (updateState_other cfg.cellState s' h)

/-- **Theorem (`actor_state_isolation`)**:
    In any `SF-Core` architecture (and in particular every embedded Actor system),
    a transition of actor `a` leaves the private state of every other actor `b ≠ a`
    strictly identical. -/
theorem actor_state_isolation {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg cfg' : Config S M} {a b : N} (hab : b ≠ a)
    (hstep_a :
      (∃ inCid inCh inP m rest s' outs bufs',
        arch.channels[inCid]? = some inCh ∧
        inCh.dst = .cell a inP ∧
        cfg.buffers inCid = m :: rest ∧
        (arch.cells a).step (cfg.cellState a) (some m) s' outs ∧
        RouteOutputs arch a outs (setBuf cfg.buffers inCid rest) bufs' ∧
        cfg' = { cellState := updateState cfg.cellState a s', buffers := bufs' }) ∨
      (∃ s' outs bufs',
        (arch.cells a).step (cfg.cellState a) none s' outs ∧
        RouteOutputs arch a outs cfg.buffers bufs' ∧
        cfg' = { cellState := updateState cfg.cellState a s', buffers := bufs' })) :
    cfg'.cellState b = cfg.cellState b := by
  rcases hstep_a with ⟨_, _, _, _, _, s', _, _, _, _, _, _, _, hcfg'⟩ | ⟨s', _, _, _, _, hcfg'⟩ <;>
  · subst hcfg'
    exact updateState_other cfg.cellState s' hab

/-! ## Paradigm 2: Bounded FIFO buffers -/

/-- A single-step transition of ANY `SF-Core` architecture preserves channel buffer bounds. -/
theorem step_preserves_bounded {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg cfg' : Config S M} {ev : ObsEvent M}
    (hb : BuffersBounded arch cfg.buffers)
    (hs : Step arch cfg ev cfg') :
    BuffersBounded arch cfg'.buffers := by
  cases hs with
  | @extInput cid ch p m hch _ hcap =>
    intro k ch' hch'
    dsimp only
    by_cases hk : k = cid
    · subst hk
      rw [hch] at hch'
      injection hch' with heq; subst heq
      rw [offerBuf_same]
      exact BackpressureMode.respectsCap_push m hcap
    · rw [offerBuf_other _ _ _ hk]
      exact hb k ch' hch'
  | @extOutput cid ch p m rest hch _ hbuf =>
    intro k ch' hch'
    dsimp only
    by_cases hk : k = cid
    · subst hk
      rw [hch] at hch'
      injection hch' with heq; subst heq
      have hlen := hb k ch hch
      have hr : rest.length = (cfg.buffers k).length - 1 := by simp [hbuf]
      rw [setBuf_same, hr]
      exact BackpressureMode.respectsCap_pop hlen
    · rw [setBuf_other _ _ hk]
      exact hb k ch' hch'
  | @cellStepMsg n inCid inCh inP m rest s' outs bufs' hch _ hbuf _ hroute =>
    apply RouteOutputs.preserves_bounded hroute
    intro k ch' hch'
    by_cases hk : k = inCid
    · subst hk
      rw [hch] at hch'
      injection hch' with heq; subst heq
      have hlen := hb k inCh hch
      have hr : rest.length = (cfg.buffers k).length - 1 := by simp [hbuf]
      rw [setBuf_same, hr]
      exact BackpressureMode.respectsCap_pop hlen
    · rw [setBuf_other _ _ hk]
      exact hb k ch' hch'
  | @cellStepTick n s' outs bufs' _ hroute =>
    exact RouteOutputs.preserves_bounded hroute hb

theorem steps_preserve_bounded {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {c₁ c₂ : Config S M} {evs : List (ObsEvent M)}
    (hb : BuffersBounded arch c₁.buffers) (hs : Steps arch c₁ evs c₂) :
    BuffersBounded arch c₂.buffers := by
  induction hs with
  | refl _ => exact hb
  | cons h1 _ ih => exact ih (step_preserves_bounded hb h1)

/-- An abstract bounded FIFO remains within capacity. This theorem concerns
    sequential transition semantics and makes no lock-freedom claim. -/
theorem ring_buffer_capacity_safe {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    {arch : Arch N S M} {cfg' : Config S M} {tr : List (ObsEvent M)}
    (hsteps : Steps arch (initConfig arch) tr cfg')
    {cid cap : Nat} {ch : Channel N}
    (hch : arch.channels[cid]? = some ch)
    (hbp : ch.backpressure = .boundedRingBuffer cap) :
    (cfg'.buffers cid).length ≤ cap := by
  have h := steps_preserve_bounded (initConfig_bounded arch) hsteps
  simpa [hbp, BackpressureMode.respectsCap] using h cid ch hch

/-! ## Paradigm 3: Compute-Near-Data / Partitioned Locality Pipeline -/

/-- Total number of cross-zone channels in an architecture. -/
def crossZoneChannelCount {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) : Nat :=
  (arch.channels.filter (Channel.isCrossZone arch)).length

/-- **Theorem (`compute_near_data_zero_shuffle`)**:
    Sharding ANY architecture with `Arch.shard` (pinning every cell of shard `k` to
    `zoneOf k` and setting `LocalityMode.moveComputeToData`) produces an architecture
    with **EXACTLY ZERO** cross-zone shuffle channels. -/
theorem compute_near_data_zero_shuffle {K N : Type} {S : N → Type} {M : Type}
    (a : Arch N S M) (zoneOf : K → String) (keys : List K) :
    crossZoneChannelCount (Arch.shard K a zoneOf keys .moveComputeToData) = 0 := by
  unfold crossZoneChannelCount
  rw [List.length_eq_zero_iff, List.filter_eq_nil_iff]
  intro ch hch
  simp only [Arch.shard, List.mem_flatMap, List.mem_map] at hch
  rcases hch with ⟨k, _, c, _, rfl⟩
  cases hsrc : c.src <;> cases hdst : c.dst <;>
    simp [Channel.isCrossZone, Endpoint.map, Arch.shard]

/-- **Theorem (`shard_transparency`)**:
    Running a keyed fold/reduce independently on each shard `k` (local compute near data)
    produces the exact same result for key `k` as running the centralized unsharded fold
    filtered to key `k`. -/
theorem shard_transparency {K V Acc : Type} [DecidableEq K]
    (init : Acc) (f : Acc → V → Acc) (events : List (K × V)) (target : K) :
    ((events.filter (fun p => p.1 == target)).map Prod.snd).foldl f init =
    events.foldl (fun acc p => if p.1 = target then f acc p.2 else acc) init := by
  induction events generalizing init with
  | nil => rfl
  | cons p rest ih =>
    cases p with
    | mk k v =>
      by_cases hk : k = target
      · subst hk; simp [ih]
      · simp [hk, ih]

/-! ## Paradigm 4: CRDT / Local-First Replicated State (Strong Eventual Consistency) -/

/-- Join-semilattice algebraic contract for coordination-free replicated state. -/
class JoinSemilattice (S : Type) where
  join       : S → S → S
  join_comm  : ∀ a b, join a b = join b a
  join_assoc : ∀ a b c, join (join a b) c = join a (join b c)
  join_idem  : ∀ a, join a a = a

/-- Fold a log of CRDT state updates starting from initial state `s₀`. -/
def applyUpdates {S : Type} [JoinSemilattice S] (s₀ : S) (ops : List S) : S :=
  ops.foldl JoinSemilattice.join s₀

private theorem join_foldl_comm {S : Type} [JoinSemilattice S]
    (x acc : S) (xs : List S) :
    JoinSemilattice.join x (xs.foldl JoinSemilattice.join acc) =
    xs.foldl JoinSemilattice.join (JoinSemilattice.join x acc) := by
  induction xs generalizing acc with
  | nil => rfl
  | cons y ys ih =>
    simp only [List.foldl_cons]
    rw [ih]
    congr 1
    calc JoinSemilattice.join x (JoinSemilattice.join acc y)
        = JoinSemilattice.join (JoinSemilattice.join x acc) y := (JoinSemilattice.join_assoc x acc y).symm

private theorem join_foldl_swap {S : Type} [JoinSemilattice S]
    (x acc : S) (xs : List S) :
    xs.foldl JoinSemilattice.join (JoinSemilattice.join acc x) =
    JoinSemilattice.join x (xs.foldl JoinSemilattice.join acc) := by
  rw [JoinSemilattice.join_comm acc x, join_foldl_comm]

private theorem join_absorb_mem {S : Type} [JoinSemilattice S]
    {x : S} {xs : List S} (hmem : x ∈ xs) (acc : S) :
    JoinSemilattice.join x (xs.foldl JoinSemilattice.join acc) =
    xs.foldl JoinSemilattice.join acc := by
  induction xs generalizing acc with
  | nil => cases hmem
  | cons y ys ih =>
    simp only [List.foldl_cons]
    simp only [List.mem_cons] at hmem
    rcases hmem with rfl | hrest
    · rw [join_foldl_comm]
      congr 1
      calc JoinSemilattice.join x (JoinSemilattice.join acc x)
          = JoinSemilattice.join (JoinSemilattice.join x x) acc := by
            rw [JoinSemilattice.join_comm acc x, ← JoinSemilattice.join_assoc]
        _ = JoinSemilattice.join x acc := by rw [JoinSemilattice.join_idem]
        _ = JoinSemilattice.join acc x := JoinSemilattice.join_comm x acc
    · exact ih hrest (JoinSemilattice.join acc y)

private theorem foldl_subset_absorb {S : Type} [JoinSemilattice S]
    {xs ys : List S} (hsub : ∀ x, x ∈ xs → x ∈ ys) (acc : S) :
    xs.foldl JoinSemilattice.join (ys.foldl JoinSemilattice.join acc) =
    ys.foldl JoinSemilattice.join acc := by
  induction xs generalizing acc with
  | nil => rfl
  | cons x rest ih =>
    simp only [List.foldl_cons]
    rw [JoinSemilattice.join_comm _ x, join_absorb_mem (hsub x (by simp))]
    exact ih (fun z hz => hsub z (by simp [hz])) acc

private theorem foldl_append_comm {S : Type} [JoinSemilattice S]
    (acc : S) (xs ys : List S) :
    (xs ++ ys).foldl JoinSemilattice.join acc =
    (ys ++ xs).foldl JoinSemilattice.join acc := by
  simp only [List.foldl_append]
  induction xs generalizing acc with
  | nil => rfl
  | cons x rest ih =>
    simp only [List.foldl_cons]
    rw [ih (JoinSemilattice.join acc x)]
    rw [join_foldl_swap x acc ys]
    rw [JoinSemilattice.join_comm x (ys.foldl JoinSemilattice.join acc)]

/-- **Theorem (`crdt_strong_eventual_consistency`)**:
    Any two replicas that have received the same set of updates — in ANY order and
    with ANY number of duplicate redeliveries — converge to the **exact same state**. -/
theorem crdt_strong_eventual_consistency {S : Type} [JoinSemilattice S]
    (s₀ : S) (xs ys : List S) (hsame : ∀ x, x ∈ xs ↔ x ∈ ys) :
    applyUpdates s₀ xs = applyUpdates s₀ ys := by
  unfold applyUpdates
  calc xs.foldl JoinSemilattice.join s₀
      = ys.foldl JoinSemilattice.join (xs.foldl JoinSemilattice.join s₀) :=
        (foldl_subset_absorb (fun x hx => (hsame x).mpr hx) s₀).symm
    _ = (xs ++ ys).foldl JoinSemilattice.join s₀ := by rw [List.foldl_append]
    _ = (ys ++ xs).foldl JoinSemilattice.join s₀ := foldl_append_comm s₀ xs ys
    _ = xs.foldl JoinSemilattice.join (ys.foldl JoinSemilattice.join s₀) := by rw [List.foldl_append]
    _ = ys.foldl JoinSemilattice.join s₀ := foldl_subset_absorb (fun x hx => (hsame x).mp hx) s₀

/-! ## Paradigm 5: Acyclic Synchronous RPC / Microservices (`sf.v1` Embedding) -/

/-- Directed synchronous RPC call dependency edge in an architecture. -/
def SyncEdge {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) (u v : N) : Prop :=
  ∃ ch ∈ arch.channels,
    ch.interaction = .syncRPC ∧
    (∃ p₁, ch.src = .cell u p₁) ∧
    (∃ p₂, ch.dst = .cell v p₂)

/-- Nonempty directed path of synchronous RPC calls. -/
inductive SyncPath {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) : N → N → Prop where
  | single {u v : N} (h : SyncEdge arch u v) : SyncPath arch u v
  | step   {u v w : N} (h1 : SyncEdge arch u v) (h2 : SyncPath arch v w) : SyncPath arch u w

/-- A topological rank strictly decreasing along every synchronous RPC edge
    (enforced at compile time by `sf lint`'s cycle check). -/
def HasTopologicalRank {N : Type} {S : N → Type} {M : Type} (arch : Arch N S M) : Prop :=
  ∃ rank : N → Nat, ∀ u v, SyncEdge arch u v → rank v < rank u

theorem syncPath_rank_lt {N : Type} {S : N → Type} {M : Type}
    {arch : Arch N S M} {rank : N → Nat}
    (hr : ∀ u v, SyncEdge arch u v → rank v < rank u)
    {u v : N} (hp : SyncPath arch u v) : rank v < rank u := by
  induction hp with
  | single h => exact hr _ _ h
  | step h1 _ ih => exact Nat.lt_trans ih (hr _ _ h1)

/-- **Theorem (`acyclic_sync_no_deadlock_cycle`)**:
    Any `SF-Core` architecture whose synchronous RPC graph admits a topological ranking
    (such as every valid `sf.v1` microservice graph) cannot contain a synchronous deadlock cycle. -/
theorem acyclic_sync_no_deadlock_cycle {N : Type} {S : N → Type} {M : Type}
    {arch : Arch N S M} (htopo : HasTopologicalRank arch) (n : N) :
    ¬ SyncPath arch n n := by
  obtain ⟨rank, hr⟩ := htopo
  intro hp
  have hlt : rank n < rank n := syncPath_rank_lt hr hp
  exact Nat.lt_irrefl (rank n) hlt

end SfCore
