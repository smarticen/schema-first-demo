import SfCore.Routing
import SfCore.Wire

/-!
# Coverage of the local execution projection

A list of selected workers alone cannot detect a shared omission by the
source reader and both generators. Start again with all IR services, in
the order of the checked symbol table, including services with no RPCs.
Only explicit channels claim a worker. Derived dependency and event
edges still count in the graph and in pipeline closure.
-/
namespace SfCore.Translation

structure Site where
  name : String
  owned : Bool
  hosted : Bool
  hidden : Bool
  unit : String
  methods : List String
  ports : List Port
  concurrency : Nat
  stateMode : Nat
  state : String
  partition : String
  shards : Nat
  parallelism : Nat
  batch : Nat
  watermark : Nat
  pinned : Bool
  custom : Bool
  storage : String
  wal : Bool
  snapshots : Nat
  supervised : Bool
  /-- Zero means the current backend. This keeps the local catalog comparable
      for peer builds while retaining the actual language of each remote cell. -/
  remoteLanguage : Nat
  deriving DecidableEq

structure Catalog where
  sites : List Site
  explicit : Nat
  deriving DecidableEq

abbrev Exposure := Nat × String × Bool × Bool × Bool

def Method.exposure (m : Method) : Exposure :=
  (m.endpoint.service, m.endpoint.method, m.owned, m.hosted, m.hidden)

def Catalog.exposures (c : Catalog) : List Exposure :=
  c.sites.zipIdx.flatMap fun (s, i) =>
    s.methods.map fun name => (i, name, s.owned, s.hosted, s.hidden)

def Site.localKernel (s : Site) : Bool :=
  s.owned && s.hosted && s.hidden && s.methods.isEmpty && !s.custom &&
  s.batch == 0 && s.watermark == 0 && !s.pinned &&
  !s.wal && s.snapshots == 0 && s.storage.isEmpty

def Site.stage (s : Site) (d : Decl) : Bool :=
  s.localKernel && !s.supervised && s.partition.isEmpty && s.shards == 0 &&
  s.unit == d.unit && s.concurrency == d.concurrency && s.parallelism == d.parallelism &&
  s.stateMode == (if d.stateMode == 0 then 1 else d.stateMode) &&
  (s.ports == [d.ingress, d.egress] || s.ports == [d.egress, d.ingress])

def Catalog.explicitLinks (c : Catalog) (g : Graph) :=
  g.links.take c.explicit ++ g.boundary

def Catalog.workerInput (c : Catalog) (g : Graph) (i : Nat) (s : Site) : Option Port := do
  let [p] := s.ports | none
  guard s.localKernel
  guard (decide ((Operator.mk i p s.parallelism).Valid g))
  guard (! (c.explicitLinks g).any fun l => l.src == i || l.dst == i)
  return p

def Catalog.actors (c : Catalog) (g : Graph) (wire : Wire.Schema) : List Actor :=
  c.sites.zipIdx.filterMap fun (s, i) => do
    guard (s.concurrency == 2 || s.concurrency == 3)
    guard (s.stateMode == 2 && !s.state.isEmpty && s.parallelism == 0)
    let p ← c.workerInput g i s
    let sharded := s.concurrency == 3
    let key := if sharded then (s.partition.dropPrefix "msg.").toString else ""
    let a : Actor := ⟨i,p.payload,s.state,key,sharded,s.shards,p.pressure,p.capacity⟩
    guard (Wire.keyExists wire a)
    return a

def Catalog.operators (c : Catalog) (g : Graph) : List Operator :=
  c.sites.zipIdx.filterMap fun (s, i) => do
    guard (s.concurrency == 4 && s.stateMode == 1 && s.shards == 0 && s.partition.isEmpty)
    let p ← c.workerInput g i s
    return ⟨i,p,s.parallelism⟩

def Catalog.localPipeline (c : Catalog) (l : Link) : Bool :=
  l.combinator == 2 && ((c.sites[l.src]?.any Site.hosted) || (c.sites[l.dst]?.any Site.hosted))

def together (paths : List (List Decl)) (l : Link) : Bool :=
  paths.any fun path =>
    (path.any fun d => d.node == l.src) && (path.any fun d => d.node == l.dst)

def Catalog.pending (c : Catalog) (g : Graph) (paths : List (List Decl)) : List Link :=
  g.allLinks.filter fun l => c.localPipeline l && !together paths l

/-- Every type index must belong to a stage of a checked path. Otherwise
    an unused index could pull an unrelated import into the wire schema. -/
def pathTypes (paths : List (List Decl)) : List String :=
  paths.flatten.flatMap fun d => [d.ingress.payload, d.egress.payload]

def Catalog.check (c : Catalog) (g : Graph) (wire : Wire.Schema) (ms : List Method)
    (as : List Actor) (os : List Operator) (paths : List (List Decl)) (missing : Nat) : Bool :=
  decide (c.sites.map Site.name = g.services ∧ c.explicit ≤ g.links.length) &&
  decide (c.exposures = ms.map Method.exposure) &&
  decide (c.actors g wire = as) && decide (c.operators g = os) &&
  decide ((as.map Actor.node ++ os.map Operator.node ++ paths.flatten.map Decl.node).Nodup) &&
  paths.flatten.all (fun d => c.sites[d.node]?.any (·.stage d)) &&
  decide ((c.pending g paths).length = missing) &&
  g.types.all (fun name => decide (name ∈ pathTypes paths))

structure Coverage (c : Catalog) (g : Graph) (wire : Wire.Schema) (ms : List Method)
    (as : List Actor) (os : List Operator) (paths : List (List Decl)) (missing : Nat) : Prop where
  names : c.sites.map Site.name = g.services ∧ c.explicit ≤ g.links.length
  exposures : c.exposures = ms.map Method.exposure
  actors : c.actors g wire = as
  operators : c.operators g = os
  exclusive : (as.map Actor.node ++ os.map Operator.node ++ paths.flatten.map Decl.node).Nodup
  stages : ∀ d ∈ paths.flatten, c.sites[d.node]?.any (·.stage d) = true
  remaining : (c.pending g paths).length = missing
  noUnusedTypes : ∀ name ∈ g.types, name ∈ pathTypes paths

variable {c : Catalog} {g : Graph} {wire : Wire.Schema} {ms : List Method} {as : List Actor}
  {os : List Operator} {paths : List (List Decl)} {missing : Nat}

theorem Catalog.sound (h : c.check g wire ms as os paths missing = true) :
    Coverage c g wire ms as os paths missing := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  obtain ⟨⟨⟨⟨⟨⟨⟨size,exp⟩,actors⟩,operators⟩,exclusive⟩,stages⟩,rem⟩,types⟩ := h
  exact ⟨size,exp,actors,operators,exclusive,stages,rem,types⟩

/-- A zero residual count is a claim about every local PIPELINE link,
    including links to external or non-hosted services. -/
theorem Coverage.complete (h : Coverage c g wire ms as os paths 0) :
    ∀ l ∈ g.allLinks, c.localPipeline l = true →
      ∃ path ∈ paths, (∃ a ∈ path, a.node = l.src) ∧ (∃ b ∈ path, b.node = l.dst) := by
  intro l hl localLink
  have covered : together paths l = true := by
    apply Classical.byContradiction
    intro bad
    have mem : l ∈ c.pending g paths := List.mem_filter.mpr ⟨hl, by simp [localLink,bad]⟩
    rw [List.length_eq_zero_iff.mp h.remaining] at mem
    contradiction
  simpa only [together, List.any_eq_true, Bool.and_eq_true, beq_iff_eq] using covered

/-- The observed typed constructors account for exactly the eligible
    workers derived from the complete catalog, in service order. -/
theorem Coverage.constructors {boxes stages : List Mailbox}
    (h : Coverage c g wire ms as os paths missing)
    (hm : Mailboxes g as boxes) (hw : Workers g as os stages) :
    (c.actors g wire).map Actor.lower = boxes ∧ (c.operators g).map Operator.lower = stages := by
  rw [h.actors, h.operators]
  exact ⟨hm.exactRows, hw.exactRows⟩

/-- Every emitted chain has a source-side path certificate. The inductive
    relation also rules out extra or missing chains, even for an empty plan. -/
inductive Wiring (g : Graph) (m : Certificate) :
    List (List Decl) → List (List Binding) → Prop where
  | nil : Wiring g m [] []
  | cons {ds : List Decl} {ns : List Nat} {p : FlatPipeline} {bs : List Binding}
      {tail : List (List Decl)} {rest : List (List Binding)}
      (path : Path g ds m ns p) (bound : Emitted ds m ns p bs)
      (more : Wiring g m tail rest) : Wiring g m (ds :: tail) (bs :: rest)

variable {model : Certificate} {actual : List (List Binding)}

theorem Wiring.exactRows (h : Wiring g model paths actual) :
    paths.map (List.map Decl.bind) = actual := by
  induction h with
  | nil => rfl
  | cons _ bound _ ih => simp only [List.map_cons, bound.exactRows, ih]

theorem Wiring.lookup (h : Wiring g model paths actual) {ds : List Decl} (member : ds ∈ paths) :
    ∃ bs ∈ actual, ∃ ns p, Path g ds model ns p ∧ Emitted ds model ns p bs := by
  induction h with
  | nil => contradiction
  | cons path bound _ ih =>
    rcases List.mem_cons.mp member with rfl | later
    · exact ⟨_, List.mem_cons_self, _, _, path, bound⟩
    · obtain ⟨bs, mem, proof⟩ := ih later
      exact ⟨bs, List.mem_cons_of_mem _ mem, proof⟩

/-- A required local channel is realized by a particular observed chain,
    including its actual callback order, stage budgets and endpoint ports. -/
abbrev Realized (c : Catalog) (g : Graph) (m : Certificate) (paths : List (List Decl))
    (actual : List (List Binding)) : Prop :=
  ∀ l ∈ g.allLinks, c.localPipeline l = true →
    ∃ ds ∈ paths, ∃ bs ∈ actual, ∃ ns p,
      Path g ds m ns p ∧ Emitted ds m ns p bs ∧ l.follows ds = true ∧
      (observed bs).SafeIn m (bs.map Binding.node)

theorem Coverage.realized (h : Coverage c g wire ms as os paths 0)
    (w : Wiring g model paths actual) : Realized c g model paths actual := by
  intro l mem localLink
  obtain ⟨ds, present, ⟨a, stage, src⟩, _⟩ := h.complete l mem localLink
  obtain ⟨bs, found, ns, p, path, binding⟩ := w.lookup present
  have inside : l.src ∈ ns := by
    rw [← path.order, ← src]
    exact List.mem_map_of_mem stage
  rcases List.mem_append.mp mem with internal | boundary
  · exact ⟨ds,present,bs,found,ns,p,path,binding,
      (path.links l internal (.inl inside)).2, binding.connected⟩
  · exact False.elim ((path.closed l boundary).1 inside)


/-- Code generation can deliberately leave a local service to user
    code. Preserve every such name, even if all observers skipped it. -/
def Catalog.gaps (c : Catalog) (bound : List Nat) : List String :=
  (c.sites.zipIdx.filter fun (s,i) => s.owned && s.hosted && !bound.contains i).map (·.1.name)

def declaredNodes (ms : List Method) (as : List Actor) (os : List Operator)
    (paths : List (List Decl)) : List Nat :=
  (expose .server ms).map Endpoint.service ++ as.map Actor.node ++
    os.map Operator.node ++ paths.flatten.map Decl.node

def observedNodes (server : List Endpoint) (boxes stages : List Mailbox)
    (bindings : List (List Binding)) : List Nat :=
  server.map Endpoint.service ++ boxes.map Mailbox.node ++
    stages.map Mailbox.node ++ bindings.flatten.map Binding.node

theorem Catalog.gap_iff {xs : List Nat} {name : String} :
    name ∈ c.gaps xs ↔ ∃ p ∈ c.sites.zipIdx,
      (p.1.owned = true ∧ p.1.hosted = true) ∧ p.2 ∉ xs ∧ p.1.name = name := by
  simp only [gaps, List.mem_map, List.mem_filter, Bool.and_eq_true,
    Bool.not_eq_true', List.contains_eq_mem, decide_eq_false_iff_not, and_assoc]

theorem Catalog.allBound {xs : List Nat} (all : c.gaps xs = []) {s : Site} {i : Nat}
    (atSite : c.sites[i]? = some s) (owned : s.owned = true) (here : s.hosted = true) :
    i ∈ xs := by
  apply Classical.byContradiction
  intro lost
  have mem : s.name ∈ c.gaps xs := Catalog.gap_iff.mpr
    ⟨(s,i), List.mem_zipIdx_iff_getElem?.mpr atSite, ⟨owned,here⟩,lost,rfl⟩
  simp [all] at mem

theorem bound_nodes {server : List Endpoint} {boxes stages : List Mailbox}
    (api : Matches g ms .server server) (hm : Mailboxes g as boxes)
    (hw : Workers g as os stages) (w : Wiring g model paths actual) :
    declaredNodes ms as os paths = observedNodes server boxes stages actual := by
  rw [← api.exactRows, ← hm.exactRows, ← hw.exactRows, ← w.exactRows]
  unfold declaredNodes observedNodes
  simp only [List.map_map, Function.comp_def, Actor.lower, Operator.lower,
    Decl.bind, List.map_flatten]

end SfCore.Translation
