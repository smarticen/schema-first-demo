import SfCore.Paradigms

/-!
Finite, kernel-reducible certificates exported by sf. The checker never asks a
caller to assert a graph property. Its input consists exclusively of data.
An edge index is the position in the list. Ranks decrease on synchronous calls.
-/
namespace SfCore

structure Edge where
  src : Nat
  dst : Nat
  sync : Bool
  capacity : Option Nat
  deriving DecidableEq, Repr

structure Certificate where
  ranks : List Nat
  edges : List Edge
  deriving Repr

namespace Certificate

def rank (c : Certificate) (n : Nat) : Nat := c.ranks[n]?.getD 0

/-- Finite obligations on the claimed witness. Endpoint bounds prevent a
    missing destination from being interpreted as a rank-zero leaf. -/
abbrev ValidEdge (c : Certificate) (e : Edge) : Prop :=
  e.src < c.ranks.length ∧ e.dst < c.ranks.length ∧
  0 < e.capacity.getD 1 ∧ (e.sync = true → c.rank e.dst < c.rank e.src)

def check (c : Certificate) : Bool :=
  c.edges.all fun e => decide (c.ValidEdge e)

theorem check_iff (c : Certificate) :
    c.check = true ↔ ∀ e ∈ c.edges, c.ValidEdge e := by
  simp only [check, List.all_eq_true, decide_eq_true_eq]

/-- Projection to the abstract FIFO semantics. It records capacity only.
    The policy for a full queue, port names, and transports are erased. -/
def channel (e : Edge) : Channel Nat where
  src := .cell e.src 0
  dst := .cell e.dst 0
  interaction := if e.sync then .syncRPC else .asyncMsg
  backpressure := match e.capacity with
    | some k => .boundedBlock k
    | none => .unbounded
  locality := .moveDataToCompute
  delivery := .atMostOnce

def project (c : Certificate) {S : Nat → Type} {M : Type}
    (cells : (n : Nat) → CellSpec (S n) M) : Arch Nat S M :=
  { cells, channels := c.edges.map channel }

theorem ranked (c : Certificate) (hc : c.check = true)
    {S : Nat → Type} {M : Type} (cells : (n : Nat) → CellSpec (S n) M) :
    HasTopologicalRank (c.project cells) := by
  refine ⟨c.rank, ?_⟩
  rintro u v ⟨ch, hmem, hsync, ⟨p, hs⟩, ⟨q, hd⟩⟩
  obtain ⟨e, hm, rfl⟩ := List.mem_map.mp hmem
  obtain ⟨rfl, _⟩ := Endpoint.cell.inj hs
  obtain ⟨rfl, _⟩ := Endpoint.cell.inj hd
  have h : e.sync = true := by simpa [channel] using hsync
  exact ((check_iff c).mp hc e hm).2.2.2 h

/-- Consequences for *every* choice of state types and kernels. Acyclicity
    concerns just the synchronous call subgraph, not arbitrary waits. -/
structure Safe (c : Certificate) : Prop where
  endpoints : ∀ e ∈ c.edges, e.src < c.ranks.length ∧ e.dst < c.ranks.length
  positive : ∀ e ∈ c.edges, ∀ k, e.capacity = some k → 0 < k
  acyclic : ∀ {S : Nat → Type} {M : Type} (cells : (n : Nat) → CellSpec (S n) M) (n : Nat),
    ¬ SyncPath (c.project cells) n n
  bounded : ∀ {S : Nat → Type} {M : Type} (cells : (n : Nat) → CellSpec (S n) M)
    {cfg : Config S M} {tr : List (ObsEvent M)} {cid : Nat} {e : Edge} {k : Nat},
    Steps (c.project cells) (initConfig (c.project cells)) tr cfg →
    c.edges[cid]? = some e → e.capacity = some k → (cfg.buffers cid).length ≤ k

theorem sound (c : Certificate) (hc : c.check = true) : c.Safe := by
  have good := (check_iff c).mp hc
  constructor
  · intro e he
    exact ⟨(good e he).1, (good e he).2.1⟩
  · intro e he k hk
    simpa [hk] using (good e he).2.2.1
  · intro S M cells n
    exact acyclic_sync_no_deadlock_cycle (ranked c hc cells) n
  · intro S M cells cfg tr cid e k hsteps he hk
    have hch : (c.project cells).channels[cid]? = some (channel e) := by
      simp [project, List.getElem?_map, he]
    have h := (steps_preserve_bounded (initConfig_bounded _) hsteps) cid (channel e) hch
    simpa [channel, hk, BackpressureMode.respectsCap] using h

end Certificate

/-- Input and output are IDs of message descriptors in the same symbol table. -/
structure FlatStage where
  input : Nat
  output : Nat
  parallelism : Nat
  capacity : Nat
  deriving DecidableEq, Repr

namespace FlatStage

/-- A single stage projected onto its queue length and running count.
    Admission and completion can be driven by any surrounding environment. -/
inductive Reachable (s : FlatStage) : Nat → Nat → Prop where
  | empty : Reachable s 0 0
  | accept {q w : Nat} (prior : Reachable s q w) (space : q < s.capacity) :
      Reachable s (q+1) w
  | start {q w : Nat} (prior : Reachable s (q+1) w) (free : w < s.parallelism) :
      Reachable s q (w+1)
  | finish {q w : Nat} (prior : Reachable s q (w+1)) :
      Reachable s q w

theorem limits {s : FlatStage} {q w : Nat} (run : s.Reachable q w) :
    q ≤ s.capacity ∧ w ≤ s.parallelism := by
  induction run <;> omega

/-- Each local limit can actually be attained from empty by admission and
    dispatch. This does not assume simultaneous saturation of other stages. -/
theorem saturate (s : FlatStage) (hc : 0 < s.capacity) :
    s.Reachable s.capacity s.parallelism := by
  have workers : ∀ n, n ≤ s.parallelism → s.Reachable 0 n := by
    intro n
    induction n with
    | zero => exact fun _ => .empty
    | succ n ih =>
      intro bound
      exact .start (.accept (ih (by omega)) hc) (by omega)
  have queue : ∀ n, n ≤ s.capacity → s.Reachable n s.parallelism := by
    intro n
    induction n with
    | zero => exact fun _ => workers _ (Nat.le_refl _)
    | succ n ih =>
      intro bound
      exact .accept (ih (by omega)) (by omega)
  exact queue _ (Nat.le_refl _)

end FlatStage

structure FlatPipeline where
  stages : List FlatStage
  deriving Repr

namespace FlatPipeline

def linked : List FlatStage → Bool
  | [] => true
  | a :: rest =>
    (match rest with
      | [] => true
      | b :: _ => a.output == b.input) && linked rest

def check (p : FlatPipeline) : Bool :=
  decide (2 ≤ p.stages.length) &&
    p.stages.all (fun s => decide (0 < s.parallelism ∧ 0 < s.capacity)) &&
    linked p.stages

def Adjacent (xs : List FlatStage) : Prop :=
  ∀ i a b, xs[i]? = some a → xs[i+1]? = some b → a.output = b.input

theorem linked_iff (xs : List FlatStage) : linked xs = true ↔ Adjacent xs := by
  induction xs with
  | nil => simp [linked, Adjacent]
  | cons x xs ih =>
    rw [linked.eq_def]
    simp only [Bool.and_eq_true, ih]
    constructor
    · rintro ⟨hd, tail⟩ i a b ha hb
      cases i with
      | zero =>
        cases xs with
        | nil => simp at hb
        | cons y ys =>
          simp at ha hb
          subst a b
          simpa using hd
      | succ i => exact tail i a b ha hb
    · intro h
      constructor
      · cases xs with
        | nil => rfl
        | cons y ys => simpa using h 0 x y rfl rfl
      · intro i a b ha hb
        exact h (i+1) a b ha hb

/-- An over-approximation: forget correlations between stages, retaining
    only their independently reachable local histories. -/
def Admissible (xs : List FlatStage) (load : Nat → Nat × Nat) : Prop :=
  ∀ (i : Nat) (s : FlatStage), xs[i]? = some s → s.Reachable (load i).1 (load i).2

/-- Sum a cost indexed by the number of downstream stages and local load. -/
def tally (cost : Nat → Nat × Nat → Nat) : List FlatStage → (Nat → Nat × Nat) → Nat
  | [], _ => 0
  | _ :: rest, f => cost rest.length (f 0) + tally cost rest (fun i => f (i+1))

def occupancy := tally (fun _ v => v.1 + v.2)

def budget (xs : List FlatStage) : Nat :=
  (xs.map (fun s => s.capacity + s.parallelism)).sum

theorem occupancy_le_budget {xs : List FlatStage} {load : Nat → Nat × Nat}
    (h : Admissible xs load) : occupancy xs load ≤ budget xs := by
  induction xs generalizing load with
  | nil => exact Nat.le_refl _
  | cons s xs ih =>
    obtain ⟨hq, hw⟩ := FlatStage.limits (h 0 s rfl)
    have tail : Admissible xs (fun i => load (i+1)) := by
      intro i t ht
      exact h (i+1) t ht
    exact Nat.add_le_add (Nat.add_le_add hq hw) (ih tail)

structure Safe (p : FlatPipeline) : Prop where
  nontrivial : 2 ≤ p.stages.length
  positive : ∀ s ∈ p.stages, 0 < s.parallelism ∧ 0 < s.capacity
  adjacent : Adjacent p.stages
  total : ∀ load, Admissible p.stages load → occupancy p.stages load ≤ budget p.stages
  attainable : ∀ s ∈ p.stages, s.Reachable s.capacity s.parallelism

theorem check_iff (p : FlatPipeline) :
    p.check = true ↔ 2 ≤ p.stages.length ∧
      (∀ s ∈ p.stages, 0 < s.parallelism ∧ 0 < s.capacity) ∧ Adjacent p.stages := by
  simp [check, List.all_eq_true, linked_iff, and_assoc]

theorem sound (p : FlatPipeline) (h : p.check = true) : p.Safe := by
  obtain ⟨hlen, hpos, hlinks⟩ := (check_iff p).mp h
  exact ⟨hlen, hpos, hlinks, fun _ hs => occupancy_le_budget hs,
    fun s mem => s.saturate (hpos s mem).2⟩

theorem complete (p : FlatPipeline) (h : p.Safe) : p.check = true :=
  (check_iff p).mpr ⟨h.nontrivial, h.positive, h.adjacent⟩

/-- All internal edges touching a route, including any extra fan-in or fan-out. -/
def incident (c : Certificate) (nodes : List Nat) : List Edge :=
  c.edges.filter fun e => nodes.contains e.src || nodes.contains e.dst

/-- The entry queue belongs to the first input port. Each subsequent queue
    must be supplied by an actual asynchronous channel of the given capacity. -/
def required (p : FlatPipeline) (nodes : List Nat) : List Edge :=
  List.zipWith (fun u pair => ⟨u, pair.1, false, some pair.2.capacity⟩)
    nodes (nodes.tail.zip p.stages.tail)

/-- The projection must coincide as a multiset. Order is immaterial, but a
    reverse edge, fork, extra parallel edge, or ignored branch is significant. -/
def checkIn (p : FlatPipeline) (c : Certificate) (nodes : List Nat) : Bool :=
  decide (p.stages.length = nodes.length) && decide nodes.Nodup &&
  nodes.all (fun n => decide (n < c.ranks.length)) &&
  (incident c nodes).isPerm (p.required nodes)

structure SafeIn (p : FlatPipeline) (c : Certificate) (nodes : List Nat) : Prop where
  pipeline : p.Safe
  topology : c.Safe
  length : p.stages.length = nodes.length
  distinct : nodes.Nodup
  declared : ∀ n ∈ nodes, n < c.ranks.length
  channels : (incident c nodes).Perm (p.required nodes)

theorem soundIn (p : FlatPipeline) (c : Certificate) (nodes : List Nat)
    (hp : p.Safe) (hc : c.Safe) (h : p.checkIn c nodes = true) : p.SafeIn c nodes := by
  simp only [checkIn, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true, List.isPerm_iff] at h
  obtain ⟨⟨⟨len, nodup⟩, known⟩, edges⟩ := h
  exact ⟨hp, hc, len, nodup, known, edges⟩

theorem completeIn {p : FlatPipeline} {c : Certificate} {nodes : List Nat}
    (h : p.SafeIn c nodes) : p.checkIn c nodes = true := by
  simp only [checkIn, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true, List.isPerm_iff]
  exact ⟨⟨⟨h.length, h.distinct⟩, h.declared⟩, h.channels⟩

theorem SafeIn.links {p : FlatPipeline} {c : Certificate} {nodes : List Nat}
    (h : p.SafeIn c nodes) (i u v : Nat) (hu : nodes[i]? = some u) (hv : nodes[i+1]? = some v) :
    ∃ s : FlatStage, p.stages[i+1]? = some s ∧
      ∃ e ∈ c.edges, e.src = u ∧ e.dst = v ∧ e.sync = false ∧ e.capacity = some s.capacity := by
  obtain ⟨hi, _⟩ := List.getElem?_eq_some_iff.mp hv
  have bound : i + 1 < p.stages.length := by rw [h.length]; exact hi
  have hs := List.getElem?_eq_getElem bound
  have found : (⟨u,v,false,some p.stages[i+1].capacity⟩ : Edge) ∈ p.required nodes := by
    refine List.mem_iff_getElem?.mpr ⟨i, ?_⟩
    simp [required, List.zip_eq_zipWith, List.getElem?_zipWith, hu, hv, hs]
  exact ⟨_, hs, _, (List.mem_filter.mp (h.channels.mem_iff.mpr found)).1, rfl, rfl, rfl, rfl⟩

/-- The witness also occurs in the same projected LTS used for reachability. -/
theorem SafeIn.channel {p : FlatPipeline} {c : Certificate} {nodes : List Nat}
    (h : p.SafeIn c nodes) {S : Nat → Type} {M : Type}
    (cells : (n : Nat) → CellSpec (S n) M) {i u v : Nat}
    (hu : nodes[i]? = some u) (hv : nodes[i+1]? = some v) :
    ∃ s : FlatStage, p.stages[i+1]? = some s ∧
      ∃ ch ∈ (c.project cells).channels, ch.src = .cell u 0 ∧ ch.dst = .cell v 0 ∧
        ch.interaction = .asyncMsg ∧ ch.backpressure = .boundedBlock s.capacity := by
  obtain ⟨s, hs, edge, he, hsrc, hdst, hi, hc⟩ := h.links i u v hu hv
  refine ⟨s, hs, Certificate.channel edge, List.mem_map_of_mem he, ?_⟩
  simp [Certificate.channel, hsrc, hdst, hi, hc]

end FlatPipeline
end SfCore
