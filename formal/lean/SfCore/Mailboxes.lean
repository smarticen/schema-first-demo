import SfCore.Correspondence

/-!
# Typed single-writer mailboxes

The capacity excludes the running handler. Each key belongs to one shard.
The FNV-1a implementation is exercised by the two backend probes. The proofs
below are parametric in the digest and assume no statistical distribution.
-/
namespace SfCore.Translation

structure Actor where
  node : Nat
  command : String
  state : String
  key : String
  sharded : Bool
  shardCount : Nat
  pressure : Nat
  capacity : Nat
  deriving DecidableEq

structure Mailbox where
  node : Nat
  command : String
  state : String
  key : String
  capacity : Nat
  workers : Nat
  shards : Nat
  block : Bool
  deriving DecidableEq

abbrev Actor.Valid (a : Actor) (g : Graph) : Prop :=
  a.node < g.services.length ∧ a.command ≠ "" ∧ a.state ≠ "" ∧
  (if a.sharded then a.key ≠ "" else a.key = "" ∧ a.shardCount = 0) ∧
  ((a.pressure = 0 ∧ a.capacity = 0) ∨
    ((a.pressure = 4 ∨ a.pressure = 6) ∧ 0 < a.capacity))

def Actor.lower (a : Actor) : Mailbox where
  node := a.node
  command := a.command
  state := a.state
  key := a.key
  capacity := if a.pressure = 0 then 256 else a.capacity
  workers := 1
  shards := if a.sharded then (if a.shardCount = 0 then 4 else a.shardCount) else 1
  block := a.pressure != 6

def actorsValid (g : Graph) (ds : List Actor) : Bool :=
  decide (ds.map Actor.node).Nodup && ds.all (fun a => decide (a.Valid g))

structure Actors (g : Graph) (ds : List Actor) : Prop where
  unique : (ds.map Actor.node).Nodup
  valid : ∀ a ∈ ds, a.Valid g

theorem actorsSound (g : Graph) (ds : List Actor) (h : actorsValid g ds = true) :
    Actors g ds := by
  simp only [actorsValid, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  exact ⟨h.1, h.2⟩

structure Mailboxes (g : Graph) (ds : List Actor) (actual : List Mailbox) : Prop where
  declared : Actors g ds
  exactRows : ds.map Actor.lower = actual

variable {g : Graph} {ds : List Actor} {actual : List Mailbox} {m : Mailbox}

theorem Mailboxes.bounds (h : Mailboxes g ds actual) (mem : m ∈ actual) :
    0 < m.shards ∧ 0 < m.capacity ∧ m.workers = 1 := by
  rw [← h.exactRows] at mem
  obtain ⟨a, ha, rfl⟩ := List.mem_map.mp mem
  have q := (h.declared.valid a ha).2.2.2.2
  simp only [Actor.lower]
  refine ⟨?_, ?_, trivial⟩
  · split
    · split <;> omega
    · decide
  · split <;> omega

/-- No assumption that the number of shards is a power of two. -/
theorem Mailboxes.address (h : Mailboxes g ds actual) (mem : m ∈ actual) (digest : Nat) :
    digest % m.shards < m.shards := Nat.mod_lt _ (h.bounds mem).1

/-- Reuse the independent queue/worker transitions for one shard. -/
def Mailbox.stage (m : Mailbox) : FlatStage := ⟨0,0,m.workers,m.capacity⟩

theorem Mailboxes.serial (h : Mailboxes g ds actual) (mem : m ∈ actual)
    {waiting running : Nat} (run : m.stage.Reachable waiting running) :
    waiting ≤ m.capacity ∧ running ≤ 1 ∧ waiting + running ≤ m.capacity + 1 := by
  have b := (h.bounds mem).2.2
  obtain ⟨hq, hw⟩ := FlatStage.limits run
  simp only [Mailbox.stage, b] at hq hw
  omega

theorem Mailboxes.dropNewest (h : Mailboxes g ds actual)
    {a : Actor} (mem : a ∈ ds) (drop : a.pressure = 6) :
    ∃ m ∈ actual, m.node = a.node ∧ m.block = false ∧ m.capacity = a.capacity := by
  rw [← h.exactRows]
  exact ⟨a.lower, List.mem_map_of_mem mem, by simp [Actor.lower, drop]⟩

/-- One declared input, no channel and no promised output type. This is
    deliberately a distinct judgment from a connected multi-stage path. -/
structure Operator where
  node : Nat
  ingress : Port
  parallelism : Nat
  deriving DecidableEq

abbrev Operator.Valid (o : Operator) (g : Graph) : Prop :=
  o.node < g.services.length ∧ o.ingress.name ≠ "" ∧ o.ingress.payload ≠ "" ∧
  o.ingress.direction = 1 ∧ (o.ingress.interaction = 0 ∨ o.ingress.interaction = 2) ∧
  o.ingress.locality < 3 ∧ o.ingress.timer = 0 ∧ o.parallelism ≤ 2147483647 ∧
  (o.ingress.omitted ∨ ((o.ingress.pressure = 4 ∨ o.ingress.pressure = 6) ∧
    0 < o.ingress.capacity ∧ o.ingress.capacity ≤ 2147483647)) ∧
  (o.ingress.delivery ≤ 1 ∨
   (o.ingress.delivery = 6 ∧ o.parallelism ≤ 1 ∧ o.ingress.pressure ≠ 6))

def Operator.lower (o : Operator) : Mailbox where
  node := o.node
  command := o.ingress.payload
  state := ""
  key := ""
  capacity := if o.ingress.pressure = 0 then 256 else o.ingress.capacity
  workers := max 1 o.parallelism
  shards := 1
  block := o.ingress.pressure != 6

def operatorsValid (g : Graph) (as : List Actor) (os : List Operator) : Bool :=
  decide ((as.map Actor.node) ++ (os.map Operator.node)).Nodup &&
    os.all (fun o => decide (o.Valid g))

structure Operators (g : Graph) (as : List Actor) (os : List Operator) : Prop where
  unique : ((as.map Actor.node) ++ (os.map Operator.node)).Nodup
  valid : ∀ o ∈ os, o.Valid g

theorem operatorsSound (g : Graph) (as : List Actor) (os : List Operator)
    (h : operatorsValid g as os = true) : Operators g as os := by
  simp only [operatorsValid, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  exact ⟨h.1,h.2⟩

structure Workers (g : Graph) (as : List Actor) (os : List Operator) (ws : List Mailbox) : Prop where
  declared : Operators g as os
  exactRows : os.map Operator.lower = ws

theorem Workers.bounds {as : List Actor} {os : List Operator} {ws : List Mailbox}
    (h : Workers g as os ws) (mem : m ∈ ws)
    {waiting running : Nat} (run : m.stage.Reachable waiting running) :
    m.shards = 1 ∧ 0 < m.workers ∧ 0 < m.capacity ∧
    waiting ≤ m.capacity ∧ running ≤ m.workers ∧ waiting + running ≤ m.capacity + m.workers := by
  rw [← h.exactRows] at mem
  obtain ⟨o, ho, rfl⟩ := List.mem_map.mp mem
  have valid := h.declared.valid o ho
  have cap : 0 < o.lower.capacity := by
    rcases valid with ⟨_,_,_,_,_,_,_,_,q,_⟩
    simp only [Operator.lower]
    split
    · decide
    · rcases q with empty | full
      · exact absurd empty.1 (by assumption)
      · exact full.2.1
  have ⟨hq, hw⟩ := FlatStage.limits run
  simp only [Mailbox.stage] at hq hw
  exact ⟨rfl, Nat.lt_of_lt_of_le (by decide : 0 < 1) (Nat.le_max_left _ _), cap, hq, hw, Nat.add_le_add hq hw⟩

end SfCore.Translation
