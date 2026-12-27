import SfCore.Progress
import SfCore.Trace

/-!
# Translation validation

Source rows use the numeric tags of sf.arch.v2. The reader of the descriptor
set, the extractor of compiled declarations and the language toolchains remain
outside Lean. The finite checks below relate their *data* to the graph, the
typed pipeline, its budgets and observable request logs.
-/
namespace SfCore.Translation

/-- Adjacent comparisons suffice even on a large descriptor set. -/
def ordered : List String → Bool
  | [] | [_] => true
  | x::y::ys => decide (x < y) && ordered (y::ys)
theorem ordered_pairwise {xs : List String} (h : ordered xs = true) :
    xs.Pairwise (· < ·) := by
  induction xs with
  | nil => simp
  | cons x xs ih =>
    cases xs with
    | nil => simp
    | cons y ys =>
      simp only [ordered, Bool.and_eq_true, decide_eq_true_eq] at h
      have tail := ih h.2
      refine List.pairwise_cons.mpr ⟨?_, tail⟩
      intro z hz
      rcases List.mem_cons.mp hz with rfl | hmem
      · exact h.1
      exact Std.lt_trans h.1 (List.rel_of_pairwise_cons tail hmem)

theorem uniqueNames {xs : List String} (h : ordered xs = true) : xs.Nodup := by
  apply (ordered_pairwise h).imp
  intro x y lt eq
  exact Std.lt_irrefl (eq ▸ lt)

/-- No coercion of different channel disciplines into the same local link. -/
structure Link where
  src : Nat
  dst : Nat
  interaction : Nat
  pressure : Nat
  capacity : Nat
  delivery : Nat
  transport : Nat
  combinator : Nat
  locality : Nat
  sourcePort : String
  targetPort : String
  payload : String
  partition : String
  deriving DecidableEq

/-- Only synchronous calls contribute to ranks. Bounded ring buffers, blocking
    queues and both drop modes contribute a bound to the graph abstraction. -/
def Link.erase (l : Link) : Edge :=
  ⟨l.src, l.dst, l.interaction == 1, if 2 ≤ l.pressure then some l.capacity else none⟩

abbrev Link.Known (l : Link) : Prop :=
  l.interaction ≤ 8 ∧ l.pressure ≤ 6 ∧ l.delivery ≤ 6 ∧
  l.transport ≤ 8 ∧ l.combinator ≤ 5 ∧ l.locality ≤ 3 ∧
  (if l.pressure < 2 then l.capacity = 0 else 0 < l.capacity) ∧
  (l.pressure = 2 ∨ l.pressure = 3 → 2 ≤ l.capacity ∧ (l.capacity &&& (l.capacity - 1)) = 0)

abbrev Link.Local (l : Link) : Prop :=
  l.interaction = 2 ∧ l.pressure = 4 ∧ l.delivery ≤ 1 ∧
  l.transport = 1 ∧ l.combinator = 2 ∧ l.locality < 3 ∧ l.partition = ""

structure Graph where
  services : List String
  types : List String
  links : List Link
  boundary : List Link

/-- Only the distinguished index after the last service can stand for an
    external endpoint. Exactly one side of each boundary edge is external. -/
abbrev Graph.Outside (g : Graph) (l : Link) : Prop :=
  l.Known ∧ ((l.src = g.services.length ∧ l.dst < g.services.length) ∨
             (l.src < g.services.length ∧ l.dst = g.services.length))

def Graph.check (g : Graph) (m : Certificate) : Bool :=
  ordered g.services && ordered g.types &&
  decide (g.services.length = m.ranks.length) &&
  g.links.all (fun l => decide l.Known) &&
  g.boundary.all (fun l => decide (g.Outside l)) &&
  decide (g.links.map Link.erase = m.edges)

structure Graph.Agrees (g : Graph) (m : Certificate) : Prop where
  services : g.services.Nodup
  messages : g.types.Nodup
  size : g.services.length = m.ranks.length
  known : ∀ l ∈ g.links, l.Known
  external : ∀ l ∈ g.boundary, g.Outside l
  exactEdges : g.links.map Link.erase = m.edges

theorem Graph.sound (g : Graph) (m : Certificate) (h : g.check m = true) : g.Agrees m := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  obtain ⟨⟨⟨⟨⟨services,types⟩,size⟩,known⟩,external⟩,edges⟩ := h
  exact ⟨uniqueNames services, uniqueNames types, size, known, external, edges⟩

/-- Strict rank descent holds on the descriptor links themselves. -/
theorem Graph.Agrees.decreases {g : Graph} {m : Certificate} (h : g.Agrees m)
    (ok : m.check = true) {l : Link} (mem : l ∈ g.links) (sync : l.interaction = 1) :
    m.rank l.dst < m.rank l.src := by
  have he : l.erase ∈ m.edges := h.exactEdges ▸ List.mem_map_of_mem mem
  exact ((Certificate.check_iff m).mp ok l.erase he).2.2.2 (by simp [Link.erase,sync])

/-- Preserve the exact port annotations. An absent queue on an interior
    port inherits its link's policy. An explicit unbounded queue cannot. -/
structure Port where
  name : String
  payload : String
  direction : Nat
  interaction : Nat
  delivery : Nat
  locality : Nat
  timer : Nat
  pressure : Nat
  capacity : Nat
  deriving DecidableEq

abbrev Port.Valid (p : Port) (dir : Nat) : Prop :=
  p.name ≠ "" ∧ p.payload ≠ "" ∧ p.direction = dir ∧ p.interaction = 2 ∧
  p.delivery ≤ 1 ∧ p.locality < 3 ∧ p.timer = 0

abbrev Port.omitted (p : Port) : Prop := p.pressure = 0 ∧ p.capacity = 0

abbrev Port.accepts (p : Port) (l : Link) : Prop :=
  p.omitted ∨ (p.pressure = l.pressure ∧ p.capacity = l.capacity)

/-- Service and type IDs index the checked symbol tables. A zero parallelism
    in the original descriptor denotes a single ordered worker. -/
structure Decl where
  node : Nat
  input : Nat
  output : Nat
  parallelism : Nat
  pressure : Nat
  capacity : Nat
  ingress : Port
  egress : Port
  unit : String
  owned : Bool
  hosted : Bool
  hidden : Bool
  methods : Nat
  concurrency : Nat
  stateMode : Nat
  deriving DecidableEq

def Decl.lower (d : Decl) : FlatStage :=
  ⟨d.input, d.output, max d.parallelism 1, d.capacity⟩

abbrev Decl.Typed (g : Graph) (d : Decl) : Prop :=
  g.types[d.input]? = some d.ingress.payload ∧ g.types[d.output]? = some d.egress.payload ∧
  d.ingress.Valid 1 ∧ d.egress.Valid 2 ∧ d.ingress.name ≠ d.egress.name ∧
  d.unit ≠ "" ∧ d.owned = true ∧ d.hosted = true ∧ d.hidden = true ∧ d.methods = 0 ∧
  d.concurrency = 4 ∧ (d.stateMode = 0 ∨ d.stateMode = 1 ∨ d.stateMode = 6) ∧
  d.pressure = 4 ∧ d.capacity ≤ 2147483647 ∧ d.parallelism ≤ 2147483647

/-- The first queue must be declared by the entry. The final result is
    returned directly, so an extra queue there would be a contract change. -/
def ends (ds : List Decl) : Bool :=
  match ds.head?, ds.getLast? with
  | some first, some last =>
    decide (first.ingress.pressure = first.pressure ∧ first.ingress.capacity = first.capacity ∧
      last.egress.omitted)
  | _, _ => false

abbrev Link.Connects (l : Link) (a b : Decl) : Prop :=
  a.unit = b.unit ∧ a.egress.name = l.sourcePort ∧ b.ingress.name = l.targetPort ∧
  a.egress.payload = b.ingress.payload ∧ (l.payload = "" ∨ l.payload = a.egress.payload) ∧
  a.egress.accepts l ∧ b.ingress.accepts l ∧ b.pressure = l.pressure ∧ b.capacity = l.capacity

def Link.follows (l : Link) (ds : List Decl) : Bool :=
  match ds.find? (·.node == l.src), ds.find? (·.node == l.dst) with
  | some a, some b => decide (l.Connects a b)
  | _, _ => false

theorem Link.endpoints {l : Link} {ds : List Decl} (h : l.follows ds = true) :
    ∃ a ∈ ds, ∃ b ∈ ds, a.node = l.src ∧ b.node = l.dst ∧ l.Connects a b := by
  unfold follows at h
  split at h
  · next a b ha hb =>
      have src := List.find?_some ha
      have dst := List.find?_some hb
      exact ⟨a, List.mem_of_find?_eq_some ha, b, List.mem_of_find?_eq_some hb,
        beq_iff_eq.mp src, beq_iff_eq.mp dst, of_decide_eq_true h⟩
  · contradiction

def checkPath (g : Graph) (ds : List Decl) (ns : List Nat) (p : FlatPipeline) : Bool :=
  decide (ds.map Decl.node = ns) && decide (ds.map Decl.lower = p.stages) &&
  ds.all (fun d => decide (d.Typed g)) && ends ds &&
  g.boundary.all (fun l => decide (l.src ∉ ns ∧ l.dst ∉ ns)) &&
  g.links.all (fun l => decide (l.src ∈ ns ∨ l.dst ∈ ns → l.Local ∧ l.follows ds = true))

structure Path (g : Graph) (ds : List Decl) (m : Certificate) (ns : List Nat) (p : FlatPipeline) : Prop where
  graph : g.Agrees m
  connected : p.SafeIn m ns
  order : ds.map Decl.node = ns
  stages : ds.map Decl.lower = p.stages
  typed : ∀ d ∈ ds, d.Typed g
  exterior : ends ds = true
  closed : ∀ l ∈ g.boundary, l.src ∉ ns ∧ l.dst ∉ ns
  links : ∀ l ∈ g.links, l.src ∈ ns ∨ l.dst ∈ ns → l.Local ∧ l.follows ds = true

theorem pathSound (g : Graph) (ds : List Decl) (m : Certificate) (ns : List Nat) (p : FlatPipeline)
    (graph : g.Agrees m) (safe : p.SafeIn m ns) (h : checkPath g ds ns p = true) :
    Path g ds m ns p := by
  simp only [checkPath, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  obtain ⟨⟨⟨⟨⟨order,stages⟩,typed⟩,exterior⟩,closed⟩,links⟩ := h
  exact ⟨graph, safe, order, stages, typed, exterior, closed, links⟩

/-- Exact order, including kernel identity, is observable even if several
    adjacent types, capacities or worker counts coincide. -/
structure Binding where
  node : Nat
  stage : FlatStage
  deriving DecidableEq

def Decl.bind (d : Decl) : Binding := ⟨d.node,d.lower⟩

def observed (bs : List Binding) : FlatPipeline := ⟨bs.map Binding.stage⟩

structure Emitted (ds : List Decl) (m : Certificate) (ns : List Nat) (p : FlatPipeline)
    (bs : List Binding) : Prop where
  exactRows : ds.map Decl.bind = bs
  order : bs.map Binding.node = ns
  same : observed bs = p
  connected : (observed bs).SafeIn m (bs.map Binding.node)

variable {g : Graph} {ds : List Decl} {m : Certificate} {ns : List Nat} {p : FlatPipeline}
  {bs cs : List Binding}

theorem Path.emitted (h : Path g ds m ns p) (matchRows : ds.map Decl.bind = bs) :
    Emitted ds m ns p bs := by
  have order : bs.map Binding.node = ns := by
    rw [← matchRows, List.map_map]
    exact h.order
  have same : observed bs = p := by
    unfold observed
    rw [← matchRows, List.map_map]
    change FlatPipeline.mk (ds.map Decl.lower) = p
    rw [h.stages]
  exact ⟨matchRows, order, same, by rw [same,order]; exact h.connected⟩

theorem Emitted.unique (a : Emitted ds m ns p bs) (b : Emitted ds m ns p cs) :
    bs = cs := a.exactRows.symm.trans b.exactRows

theorem Emitted.budget (h : Emitted ds m ns p bs) :
    FlatPipeline.budget (observed bs).stages = FlatPipeline.budget p.stages := by rw [h.same]

theorem Emitted.run (h : Emitted ds m ns p bs) {x : FlatPipeline.Load} {a b : Nat} :
    FlatPipeline.Run (observed bs) x a b ↔ FlatPipeline.Run p x a b := by rw [h.same]

theorem Emitted.trace (h : Emitted ds m ns p bs) {cases : List Trace.Case} {events : List Trace.Event} :
    Trace.Valid (observed bs) cases events ↔ Trace.Valid p cases events := by rw [h.same]

end SfCore.Translation
