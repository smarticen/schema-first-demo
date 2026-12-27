import SfCore.Correspondence

/-!
# A routing interpretation of the original channels

The rank certificate forgets everything except endpoints, synchronization
and capacity. Interpret the descriptor rows a second time without that
erasure. The operational semantics is over abstract message queues. A ring
has a single capacity here; writer contention and physical transport are
outside the model. External edges never induce a local synchronous call.
-/
namespace SfCore.Translation

def Link.kind (l : Link) : InteractionKind :=
  match l.interaction with
  | 1 => .syncRPC
  | 2 => .asyncMsg
  | 3 => .stream
  | 4 => .batch
  | 5 => .pubsub
  | 6 => .sharedView
  | 7 => .timerTick
  | 8 => .signal
  | _ => .unspecified

theorem Link.sync_iff (l : Link) : l.kind = .syncRPC ↔ l.interaction = 1 := by
  unfold kind
  split <;> simp_all

def Link.queue (l : Link) : BackpressureMode :=
  match l.pressure with
  | 2 | 3 => .boundedRingBuffer l.capacity
  | 4 => .boundedBlock l.capacity
  | 5 => .dropOldest l.capacity
  | 6 => .dropNewest l.capacity
  | _ => .unbounded

def Link.placement (l : Link) : LocalityMode :=
  match l.locality with
  | 1 => .moveDataToCompute
  | 2 => .moveComputeToData
  | 3 => .zeroCopyShared
  | _ => .unspecified

def Link.guarantee (l : Link) : DeliveryGuarantee :=
  match l.delivery with
  | 1 => .atMostOnce
  | 2 => .atLeastOnce
  | 3 => .exactlyOnce
  | 4 => .causal
  | 5 => .totalOrder
  | 6 => .fifoPerKey
  | _ => .unspecified

def Graph.allLinks (g : Graph) := g.links ++ g.boundary

def Graph.portNames (g : Graph) :=
  g.allLinks.map Link.sourcePort ++ g.allLinks.map Link.targetPort

def Graph.port (g : Graph) (name : String) : PortId := g.portNames.idxOf name

theorem Graph.port_name {g : Graph} {s : String} (h : s ∈ g.portNames) :
    g.portNames[g.port s]? = some s := by
  have lt := List.idxOf_lt_length_iff.mpr h
  exact (List.getElem?_eq_getElem lt).trans (congrArg some (List.getElem_idxOf lt))

theorem Graph.port_injective {g : Graph} {a b : String} (ha : a ∈ g.portNames)
    (hb : b ∈ g.portNames) (eq : g.port a = g.port b) : a = b := by
  have h := Graph.port_name ha
  rw [eq, Graph.port_name hb] at h
  exact (Option.some.inj h).symm

def Graph.endAt (g : Graph) (n : Nat) (name : String) : SfCore.Endpoint Nat :=
  if n = g.services.length then .external (g.port name) else .cell n (g.port name)

def Graph.channel (g : Graph) (l : Link) : Channel Nat :=
  ⟨g.endAt l.src l.sourcePort, g.endAt l.dst l.targetPort, l.kind, l.queue, l.placement, l.guarantee⟩

def Graph.interpret (g : Graph) {S : Nat → Type} {M : Type}
    (cells : (n : Nat) → CellSpec (S n) M) : Arch Nat S M :=
  { cells, channels := g.allLinks.map g.channel }

/-- Transport one rank witness to the real internal edges. External input
    and output channels cannot acquire a fake internal endpoint. -/
theorem Graph.Agrees.ranked {g : Graph} {m : Certificate} (h : g.Agrees m)
    (ok : m.check = true) {S : Nat → Type} {M : Type}
    (cells : (n : Nat) → CellSpec (S n) M) : HasTopologicalRank (g.interpret cells) := by
  refine ⟨m.rank, ?_⟩
  rintro u v ⟨ch, mem, sync, ⟨p, src⟩, ⟨q, dst⟩⟩
  obtain ⟨l, hl, rfl⟩ := List.mem_map.mp mem
  change l.kind = .syncRPC at sync
  change g.endAt l.src l.sourcePort = .cell u p at src
  change g.endAt l.dst l.targetPort = .cell v q at dst
  unfold endAt at src dst
  split at src
  · contradiction
  next left =>
    split at dst
    · contradiction
    next right =>
      obtain ⟨rfl, _⟩ := Endpoint.cell.inj src
      obtain ⟨rfl, _⟩ := Endpoint.cell.inj dst
      rcases List.mem_append.mp hl with inside | boundary
      · exact h.decreases ok inside (l.sync_iff.mp sync)
      · rcases (h.external l boundary).2 with pair | pair
        · exact False.elim (left pair.1)
        · exact False.elim (right pair.2)

theorem Link.cap {l : Link} (known : l.Known) {n : Nat} (bounded : 2 ≤ l.pressure)
    (respects : l.queue.respectsCap n) : n ≤ l.capacity := by
  have upper := known.2.1
  have cases : l.pressure = 2 ∨ l.pressure = 3 ∨ l.pressure = 4 ∨
      l.pressure = 5 ∨ l.pressure = 6 := by omega
  rcases cases with h | h | h | h | h <;>
    simpa [queue, h, BackpressureMode.respectsCap] using respects

/-- A blocked full queue cannot accept a new job. Both drop modes remain
    enabled at capacity, but their state updates are observably different. -/
theorem Link.blocked {l : Link} (h : l.pressure = 4) :
    ¬ l.queue.allowsPush l.capacity := by simp [queue,h,BackpressureMode.allowsPush]

theorem Link.rejectsNewest {l : Link} (h : l.pressure = 6) {M : Type}
    {xs : List M} (full : xs.length = l.capacity) (x : M) : l.queue.offer xs x = xs := by
  rw [queue,h,← full]
  exact BackpressureMode.drop_newest_full xs x

theorem Link.replacesOldest {l : Link} (h : l.pressure = 5) {M : Type}
    (old : M) (rest : List M) (full : rest.length + 1 = l.capacity) (x : M) :
    l.queue.offer (old :: rest) x = rest ++ [x] := by
  rw [queue,h,← full]
  exact BackpressureMode.drop_oldest_full old x rest

structure Routed (g : Graph) : Prop where
  names : ∀ l ∈ g.allLinks, g.portNames[g.port l.sourcePort]? = some l.sourcePort ∧
    g.portNames[g.port l.targetPort]? = some l.targetPort
  acyclic : ∀ {S : Nat → Type} {M : Type} (cells : (n : Nat) → CellSpec (S n) M) (n : Nat),
    ¬ SyncPath (g.interpret cells) n n
  bounded : ∀ {S : Nat → Type} {M : Type} (cells : (n : Nat) → CellSpec (S n) M)
    {cfg : Config S M} {tr : List (ObsEvent M)} {i : Nat} {l : Link},
    Steps (g.interpret cells) (initConfig (g.interpret cells)) tr cfg →
    g.allLinks[i]? = some l → 2 ≤ l.pressure → (cfg.buffers i).length ≤ l.capacity

theorem Graph.Agrees.routed {g : Graph} {m : Certificate} (h : g.Agrees m)
    (ok : m.check = true) : Routed g := by
  constructor
  · intro l mem
    exact ⟨Graph.port_name (List.mem_append_left _ (List.mem_map_of_mem mem)),
      Graph.port_name (List.mem_append_right _ (List.mem_map_of_mem mem))⟩
  · intro S M cells n
    exact acyclic_sync_no_deadlock_cycle (h.ranked ok cells) n
  · intro S M cells cfg tr i l run idx bounded
    have hc : (g.interpret cells).channels[i]? = some (g.channel l) := by
      simp only [interpret, List.getElem?_map, idx, Option.map_some]
    have known : l.Known := by
      rcases List.mem_append.mp (List.mem_of_getElem? idx) with inside | boundary
      · exact h.known l inside
      exact (h.external l boundary).1
    exact Link.cap known bounded ((steps_preserve_bounded (initConfig_bounded _) run) i _ hc)

end SfCore.Translation
