import SfCore.Progress
import SfCore.CodegenSoundness
import SfCore.Universality

/-! Closed witnesses and counterexamples for the boundaries of the formal claims. -/
namespace SfCore.Examples

/-- The two edges into Compute and Publish determine their queue capacities. -/
def graph : Certificate :=
  { ranks := [0,0,0], edges := [⟨0,1,false,some 32⟩, ⟨1,2,false,some 16⟩] }

def chain : FlatPipeline :=
  { stages := [⟨0,0,2,64⟩, ⟨0,0,4,32⟩, ⟨0,0,1,16⟩] }

theorem linked_chain : chain.SafeIn graph [0,1,2] :=
  FlatPipeline.soundIn _ _ _ (FlatPipeline.sound _ (by decide))
    (Certificate.sound _ (by decide)) (by decide)

theorem chain_bound (f : Nat → Nat × Nat) (h : FlatPipeline.Admissible chain.stages f) :
    FlatPipeline.occupancy chain.stages f ≤ 119 :=
  linked_chain.pipeline.total f h

theorem chain_dynamic_bound {load : FlatPipeline.Load} {a b : Nat}
    (run : FlatPipeline.Run chain load a b) :
    FlatPipeline.occupancy chain.stages load ≤ 119 ∧ b ≤ a ∧ a ≤ b + 119 :=
  run.bound

theorem chain_transfers :
    ∃ load, FlatPipeline.Run chain load 1 0 ∧ load 0 = (0,0) ∧ load 1 = (1,0) :=
  linked_chain.pipeline.first_handoff

open FlatPipeline in
theorem chain_drains_in_six :
    ∃ load, Advances chain (enqueue empty 0) load 6 ∧ Idle chain load ∧ Run chain load 1 1 :=
  linked_chain.pipeline.first_entry.drain linked_chain.pipeline

open FlatPipeline in
theorem chain_every_six_drains {load : Load} (path : Advances chain (enqueue empty 0) load 6) :
    Idle chain load ∧ Run chain load 1 1 ∧ ∀ k, Run chain load 1 k → k = 1 :=
  (linked_chain.pipeline.first_entry.drain_all linked_chain.pipeline path (.inl rfl)).2

open FlatPipeline in
theorem chain_stops_at_six {load : Load} {n : Nat}
    (path : Advances chain (enqueue empty 0) load n) (stop : Stopped chain load) :
    n = 6 ∧ Idle chain load ∧ Run chain load 1 1 ∧ ∀ k, Run chain load 1 k → k = 1 :=
  linked_chain.pipeline.first_entry.drain_all linked_chain.pipeline path (.inr stop)

open FlatPipeline in
theorem chain_cannot_take_seven (load : Load) :
    ¬ Advances chain (enqueue empty 0) load 7 := by
  intro path
  have impossible : effort chain.stages load + 7 = 6 := path.remaining
  omega

theorem reverse_edge_rejected : chain.checkIn graph [2,1,0] = false := by decide
theorem repeated_node_rejected : chain.checkIn graph [0,1,1] = false := by decide
theorem missing_node_rejected : chain.checkIn graph [0,1] = false := by decide
theorem synchronous_link_rejected :
    chain.checkIn { graph with edges := [⟨0,1,true,some 32⟩, ⟨1,2,false,some 16⟩] }
      [0,1,2] = false := by decide
theorem mismatched_capacity_rejected :
    chain.checkIn { graph with edges := [⟨0,1,false,some 31⟩, ⟨1,2,false,some 16⟩] }
      [0,1,2] = false := by decide
theorem absent_capacity_rejected :
    chain.checkIn { graph with edges := [⟨0,1,false,none⟩, ⟨1,2,false,some 16⟩] }
      [0,1,2] = false := by decide
theorem fork_rejected :
    chain.checkIn { graph with edges := ⟨0,2,false,some 16⟩ :: graph.edges }
      [0,1,2] = false := by decide
theorem duplicate_rejected :
    chain.checkIn { graph with edges := ⟨0,1,false,some 32⟩ :: graph.edges }
      [0,1,2] = false := by decide
theorem cycle_in_chain_rejected :
    chain.checkIn { graph with edges := ⟨2,0,false,some 64⟩ :: graph.edges }
      [0,1,2] = false := by decide
theorem reordered_links_accepted :
    chain.checkIn { graph with edges := graph.edges.reverse } [0,1,2] = true := by decide
theorem mismatched_types_unsafe :
    ¬FlatPipeline.Safe ⟨[⟨0,1,2,64⟩, ⟨2,3,4,32⟩]⟩ := by
  intro h
  have bad := FlatPipeline.complete _ h
  contradiction
theorem missing_endpoint_rejected :
    Certificate.check ⟨[1], [⟨0,1,true,none⟩]⟩ = false := by decide
theorem zero_capacity_rejected :
    Certificate.check ⟨[1,0], [⟨0,1,true,some 0⟩]⟩ = false := by decide

/-- Even a malicious choice of the rank table cannot certify this cycle. -/
theorem cycle_rejected (ranks : List Nat) :
    Certificate.check ⟨ranks, [⟨0,1,true,none⟩, ⟨1,0,true,none⟩]⟩ = false := by
  let c : Certificate := ⟨ranks, [⟨0,1,true,none⟩, ⟨1,0,true,none⟩]⟩
  change c.check = false
  cases h : c.check with
  | false => rfl
  | true =>
    have valid := (Certificate.check_iff c).mp h
    have h₁ : c.rank 1 < c.rank 0 := (valid ⟨0,1,true,none⟩ (by simp [c])).2.2.2 rfl
    have h₂ : c.rank 0 < c.rank 1 := (valid ⟨1,0,true,none⟩ (by simp [c])).2.2.2 rfl
    omega

/-- One external input, two possible outgoing destinations. Only the second
    recipient should receive the message. -/
def branching : ActorSystem Nat (fun _ => Nat) Nat where
  init := fun _ => 0
  receive := fun _ s m s' sends => s' = s+1 ∧ sends = [(2,m)]
  edges := [(0,1),(0,2)]
  ingress := [0]

theorem addressed_delivery (m : Nat) :
    ∃ c, Steps (embedActors branching) (initConfig (embedActors branching)) [.input 0 m, .tau] c ∧
      c.buffers 0 = [] ∧ c.buffers 1 = [m] ∧ c.buffers 2 = [] ∧
      c.cellState 0 = 1 ∧ c.cellState 1 = 0 := by
  let a := embedActors branching
  let init := initConfig a
  let mid := { init with buffers := pushBuf init.buffers 2 m }
  have first : Step a init (.input 0 m) mid :=
    .extInput (arch := a) (cfg := init) (cid := 2) (ch := ActorSystem.inbox 0 0) rfl rfl trivial
  have valid : ∀ d x, (d,x) ∈ [(2,m)] → (0,d) ∈ branching.edges := by
    simp [branching]
  have second := Step.cellStepMsg (arch := a) (cfg := mid) (n := 0)
    (inCid := 2) (inP := 0) (inCh := ActorSystem.inbox 0 0) (s' := 1)
    (m := m) (rest := []) (outs := branching.outputs 0 [(2,m)]) rfl rfl rfl
    ⟨[(2,m)], ⟨rfl,rfl⟩, rfl, valid⟩
    ((actor_routing_exact branching 0 [(2,m)] valid (setBuf mid.buffers 2 []) _).mpr rfl)
  exact ⟨_, .cons first (.single second), rfl, rfl, rfl, rfl, rfl⟩

/-- A boundary can fill this queue once. Its destination has no enabled
    kernel. Acyclicity alone therefore cannot imply global progress. -/
def blocked : Arch Unit (fun _ => Unit) Unit :=
  { cells := fun _ => ⟨(), (fun _ _ _ _ => False), .singleWriter, ⟨"worker",.go,"local"⟩⟩
    channels := [⟨.external 0,.cell () 0,.asyncMsg,.boundedBlock 1,
      .moveDataToCompute,.atMostOnce⟩] }

theorem ranked_but_stuck :
    HasTopologicalRank blocked ∧
    ∃ full, Step blocked (initConfig blocked) (.input 0 ()) full ∧
      full.buffers 0 = [()] ∧ ∀ ev c, ¬Step blocked full ev c := by
  constructor
  · refine ⟨fun _ => 0, ?_⟩
    simp [SyncEdge, blocked]
  · let full := { initConfig blocked with buffers := pushBuf (fun _ => []) 0 () }
    refine ⟨full, .extInput (arch := blocked) (cfg := initConfig blocked) (cid := 0)
      (ch := ⟨.external 0,.cell () 0,.asyncMsg,.boundedBlock 1,.moveDataToCompute,.atMostOnce⟩)
      rfl rfl (Nat.zero_lt_succ 0), rfl, ?_⟩
    intro ev c hs
    cases hs with
    | @extInput cid _ _ _ hc _ allowed =>
      cases cid with
      | zero =>
        cases hc
        exact (Nat.lt_irrefl 1) allowed
      | succ i => simp [blocked] at hc
    | @extOutput cid _ _ _ _ hc dst _ =>
      cases cid with
      | zero => cases hc; cases dst
      | succ i => simp [blocked] at hc
    | cellStepMsg _ _ _ kernel _ | cellStepTick kernel _ => exact kernel

/-- Two individually lossless codecs need not be interoperable. -/
def direct : ProtoCodec Nat Nat := ⟨id, some, fun _ => rfl⟩
def shifted : ProtoCodec Nat Nat :=
  ⟨Nat.succ, fun | 0 => none | n+1 => some n, fun _ => rfl⟩

theorem incompatible_codec : shifted.decode (direct.encode 0) = none := rfl

theorem own_roundtrips_insufficient : ¬ shifted.Compatible direct := by
  intro h
  have impossible := h.request 0
  rw [incompatible_codec] at impossible
  contradiction

/-- An encoder can choose a different layout flag while retaining all values. -/
def annotated (layout : Bool) : ProtoCodec Nat (Bool × Nat) :=
  ⟨fun n => (layout,n), fun x => some x.2, fun _ => rfl⟩

theorem different_encodings :
    (annotated true).Compatible (annotated false) ∧
    (∀ n, (annotated true).encode n ≠ (annotated false).encode n) := by
  exact ⟨⟨fun _ => rfl, fun _ => rfl⟩, fun _ eq => Bool.noConfusion (congrArg Prod.fst eq)⟩

theorem mismatch_rejects_valid_input (spec : CellSpec Unit Nat) (out : List (PortId × Nat)) :
    ¬ (LangBackend.mk (lang := .typescript) shifted).wrapStep spec ()
        (some (direct.encode 0)) () out :=
  LangBackend.reject_invalid _ _ _ _ _ _ incompatible_codec

/-! Serialized interactions lift into the asynchronous model. Even when all
    buffers are drained, queueing two requests can change the visible order. -/
def echo : InteractiveSoftware Unit Unit Unit where
  init := ()
  trans := fun _ i _ os => os = [i]

abbrev Packet := Unit ⊕ Unit
def request : Packet := .inl ()
def reply : Packet := .inr ()
def burst : List (ObsEvent Packet) :=
  [.input 0 request, .input 0 request, .tau, .tau, .output 1 reply, .output 1 reply]

theorem drained_burst :
    ∃ c, Steps (embedInteractive echo) (initConfig (embedInteractive echo)) burst c ∧
      ∀ i, c.buffers i = [] := by
  let a := embedInteractive echo
  let inbound : Channel Unit :=
    ⟨.external 0, .cell () 0, .asyncMsg, .unbounded, .moveDataToCompute, .atLeastOnce⟩
  let outbound : Channel Unit :=
    ⟨.cell () 1, .external 1, .asyncMsg, .unbounded, .moveDataToCompute, .atLeastOnce⟩
  have hi : a.channels[0]? = some inbound := rfl
  have ho : a.channels[1]? = some outbound := rfl
  let c₀ := initConfig a
  let c₁ := { c₀ with buffers := pushBuf c₀.buffers 0 request }
  let c₂ := { c₁ with buffers := pushBuf c₁.buffers 0 request }
  let c₃ := { c₂ with buffers := pushBuf (setBuf c₂.buffers 0 [request]) 1 reply }
  let c₄ := { c₃ with buffers := pushBuf (setBuf c₃.buffers 0 []) 1 reply }
  let c₅ := { c₄ with buffers := setBuf c₄.buffers 1 [reply] }
  let c₆ := { c₅ with buffers := setBuf c₅.buffers 1 [] }
  have h₁ : Step a c₀ (.input 0 request) c₁ := .extInput hi rfl trivial
  have h₂ : Step a c₁ (.input 0 request) c₂ := .extInput hi rfl trivial
  have h₃ : Step a c₂ .tau c₃ :=
    .cellStepMsg (arch := a) (cfg := c₂) (n := ()) (inP := 0)
      (m := request) (rest := [request]) (s' := ()) (outs := [(1,reply)])
      hi rfl rfl ⟨[()], rfl, rfl⟩ (.cons ho rfl trivial (.nil _))
  have h₄ : Step a c₃ .tau c₄ :=
    .cellStepMsg (arch := a) (cfg := c₃) (n := ()) (inP := 0)
      (m := request) (rest := []) (s' := ()) (outs := [(1,reply)])
      hi rfl rfl ⟨[()], rfl, rfl⟩ (.cons ho rfl trivial (.nil _))
  have h₅ : Step a c₄ (.output 1 reply) c₅ := .extOutput (rest := [reply]) ho rfl rfl
  have h₆ : Step a c₅ (.output 1 reply) c₆ := .extOutput (rest := []) ho rfl rfl
  refine ⟨c₆, .cons h₁ (.cons h₂ (.cons h₃ (.cons h₄ (.cons h₅ (.single h₆))))), ?_⟩
  intro i
  by_cases h : i = 1
  · subst i; rfl
  · by_cases h0 : i = 0
    · subst i; rfl
    · simp [c₆, c₅, c₄, c₃, c₂, c₁, c₀, initConfig, setBuf, pushBuf, h, h0]

theorem burst_not_serialized : ¬ InteractiveRun echo () (visibleTrace burst) () := by
  have shape : ∀ tr, InteractiveRun echo () tr () →
      tr = [] ∨ ∃ tail, tr = .input 0 request :: .output 1 reply :: tail := by
    intro tr run
    cases run with
    | refl => exact .inl rfl
    | @step _ _ _ input outs rest h _ =>
      change outs = [input] at h
      subst outs
      exact .inr ⟨rest, rfl⟩
  intro h
  rcases shape _ h with he | ⟨_, he⟩ <;> cases he

end SfCore.Examples
