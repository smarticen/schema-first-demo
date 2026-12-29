import SfCore.ProtoModel

/-!
# Composition of deployment units from a single descriptor snapshot

Slice IDs index the original catalog and Graph.allLinks. Two ends of a cut
therefore reference one complete Link, even for parallel channels. This
checks model ownership and handoffs, not running servers, network delivery
or equivalence of two backends hosting the same services.
-/
namespace SfCore.Deployment
open Translation

structure Slice where
  name : String
  language : Nat
  nodes : List Nat
  outgoing : List Nat
  incoming : List Nat
  deriving DecidableEq

def positions {α : Type} (xs : List α) (p : α → Bool) : List Nat :=
  (xs.zipIdx.filter fun x => p x.1).map Prod.snd

theorem mem_positions {α : Type} {xs : List α} {p : α → Bool} {i : Nat} :
    i ∈ positions xs p ↔ ∃ x, xs[i]? = some x ∧ p x = true := by
  simp [positions, List.mem_zipIdx_iff_getElem?]

theorem positions_unique {α : Type} (xs : List α) (p : α → Bool) :
    (positions xs p).Nodup := by
  apply List.Nodup.sublist (List.filter_sublist.map Prod.snd)
  rw [List.zipIdx_map_snd]
  exact List.nodup_range' _

/-- The contiguous case avoids a quadratic membership scan for monoliths. -/
def cut (g : Graph) (nodes : List Nat) (near far : Link → Nat) : List Nat :=
  if nodes = List.range g.services.length then
    positions g.allLinks fun l => decide (near l < g.services.length ∧ ¬far l < g.services.length)
  else
    positions g.allLinks fun l => decide (near l ∈ nodes ∧ far l ∉ nodes)

theorem mem_cut {g : Graph} {nodes : List Nat} {near far : Link → Nat} {i : Nat}
    {l : Link} (edge : g.allLinks[i]? = some l) :
    i ∈ cut g nodes near far ↔ near l ∈ nodes ∧ far l ∉ nodes := by
  unfold cut
  split <;> simp_all [mem_positions]

theorem cut_unique (g : Graph) (nodes : List Nat) (near far : Link → Nat) :
    (cut g nodes near far).Nodup := by
  unfold cut
  split <;> exact positions_unique _ _

/-- Implicit synchronous calls and ring queues are also process-local.
    A derived asynchronous event may leave its transport unspecified. -/
abbrev Transferable (l : Link) : Prop :=
  3 ≤ l.transport ∧ l.transport ≤ 8 ∨
    l.transport = 0 ∧ l.interaction ≠ 1 ∧ l.pressure ≠ 2 ∧ l.pressure ≠ 3

def portFits (l : Link) (p : Port) (dir : Nat) : Bool :=
  (p.direction == dir || p.direction == 3) &&
  (p.interaction == 0 || p.interaction == l.interaction) &&
  (l.payload.isEmpty || p.payload == l.payload)

/-- Explicit cell ports constrain both ends. RPC destinations named by
    method also constrain the request type. Synthetic events and logical
    adapter labels need not denote explicit ports. -/
def compatible (src dst : Site) (ms : List Method) (l : Link) : Bool :=
  let sends := src.ports.filter (·.name == l.sourcePort)
  let accepts := dst.ports.filter (·.name == l.targetPort)
  sends.all (fun p => portFits l p 2) &&
  accepts.all (fun p => portFits l p 1) &&
  sends.all (fun p => accepts.all (fun q => p.payload == q.payload)) &&
  (l.interaction != 1 || ms.all fun m =>
    let e := m.endpoint
    e.service != l.dst || e.method != l.targetPort ||
      ((l.payload.isEmpty || l.payload == e.input) && sends.all (·.payload == e.input)))

def handoff (c : Catalog) (g : Graph) (ms : List Method) (i : Nat) : Bool :=
  match g.allLinks[i]? with
  | none => false
  | some l =>
    match c.sites[l.src]?, c.sites[l.dst]? with
    | some a, some b => decide (Transferable l) && compatible a b ms l
    | some _, none => l.dst == g.services.length
    | _, _ => false

abbrev Slice.Owns (u : Slice) (target : Nat) (s : Site) : Prop :=
  u.name = s.unit ∧ u.language = (if s.hosted then target else s.remoteLanguage) ∧
  s.hosted = (u.language == target)

abbrev Slice.Exact (u : Slice) (c : Catalog) (g : Graph) : Prop :=
  u.name ≠ "" ∧ 0 < u.language ∧ u.language ≤ 6 ∧ u.nodes ≠ [] ∧
  u.nodes = positions c.sites (·.unit == u.name) ∧
  u.outgoing = cut g u.nodes Link.src Link.dst ∧
  u.incoming = cut g u.nodes Link.dst Link.src

def check (target : Nat) (g : Graph) (c : Catalog) (ms : List Method) (us : List Slice) : Bool :=
  ordered (us.map Slice.name) &&
  c.sites.all (fun s => us.any (fun u => decide (u.Owns target s))) &&
  us.all (fun u => decide (u.Exact c g) && u.outgoing.all (handoff c g ms))

structure Composed (raw : Protobuf.Bytes) (roots : List String) (target : Nat)
    (g : Graph) (c : Catalog) (ms : List Method) (us : List Slice) : Prop where
  source : ∃ schema faults, Protobuf.Verified raw roots target g c ms schema faults
  api : Interface g ms
  unique : (us.map Slice.name).Nodup
  assigned : ∀ s ∈ c.sites, ∃ u ∈ us, u.Owns target s
  exactRows : ∀ u ∈ us, u.Exact c g
  checked : ∀ u ∈ us, ∀ k ∈ u.outgoing, handoff c g ms k = true

variable {raw : Protobuf.Bytes} {roots : List String} {target : Nat}
  {g : Graph} {c : Catalog} {ms : List Method} {us : List Slice}
  {u v : Slice} {i : Nat} {s : Site}

theorem sound {schema : Wire.Schema} {faults : List Faults.Decl}
    (src : Protobuf.Verified raw roots target g c ms schema faults) (api : Interface g ms)
    (h : check target g c ms us = true) : Composed raw roots target g c ms us := by
  simp only [check, Bool.and_eq_true, List.all_eq_true, List.any_eq_true, decide_eq_true_eq] at h
  exact ⟨⟨_, _, src⟩, api, uniqueNames h.1.1, h.1.2,
    fun unit mem => (h.2 unit mem).1, fun unit mem => (h.2 unit mem).2⟩

theorem Composed.member (h : Composed raw roots target g c ms us)
    (hu : u ∈ us) (atSite : c.sites[i]? = some s) :
    i ∈ u.nodes ↔ u.name = s.unit := by
  rw [(h.exactRows u hu).2.2.2.2.1, mem_positions]
  simp [atSite]
  exact eq_comm

theorem Composed.noDuplicates (h : Composed raw roots target g c ms us) (hu : u ∈ us) :
    u.nodes.Nodup ∧ u.outgoing.Nodup ∧ u.incoming.Nodup := by
  obtain ⟨_, _, _, _, nodes, out, inp⟩ := h.exactRows u hu
  rw [out, inp, nodes]
  exact ⟨positions_unique _ _, cut_unique _ _ _ _, cut_unique _ _ _ _⟩

private theorem sameName (names : (us.map Slice.name).Nodup)
    (hu : u ∈ us) (hv : v ∈ us) (eq : u.name = v.name) : u = v := by
  obtain ⟨i, hi⟩ := List.mem_iff_getElem?.mp hu
  obtain ⟨j, hj⟩ := List.mem_iff_getElem?.mp hv
  obtain ⟨lt, _⟩ := List.getElem?_eq_some_iff.mp hi
  have same : i = j := (names.getElem?_inj (by simpa using lt)).mp
    (by simp [List.getElem?_map, hi, hj, eq])
  subst j
  exact Option.some.inj (hi.symm.trans hj)

/-- Every cell, even an import or a remote worker without methods, belongs
    to one and only one slice with the declared backend language. -/
theorem Composed.owner (h : Composed raw roots target g c ms us)
    (atSite : c.sites[i]? = some s) :
    ∃ unit ∈ us, unit.Owns target s ∧ i ∈ unit.nodes ∧
      ∀ other ∈ us, i ∈ other.nodes → other = unit := by
  obtain ⟨unit, mem, placement⟩ := h.assigned s (List.mem_of_getElem? atSite)
  refine ⟨unit, mem, placement, (h.member mem atSite).mpr placement.1, ?_⟩
  intro other present inside
  exact sameName h.unique present mem (((h.member present atSite).mp inside).trans placement.1.symm)

/-- Transfer the existing binding check to a unit. An imported site, or a
    unit in another language, cannot acquire a local binding by this rule. -/
theorem Composed.localBound (h : Composed raw roots target g c ms us)
    {bound : List Nat} (complete : c.gaps bound = []) (hu : u ∈ us)
    (here : u.language = target) (inside : i ∈ u.nodes)
    (atSite : c.sites[i]? = some s) (owned : s.owned = true) : i ∈ bound := by
  obtain ⟨unit, _, placement, _, uniq⟩ := h.owner atSite
  have localLang : unit.language = target := (uniq u hu inside) ▸ here
  exact c.allBound complete atSite owned (by rw [placement.2.2, localLang]; simp)

def Slice.methods (u : Slice) (ms : List Method) : List Method :=
  ms.filter fun m => u.nodes.contains m.endpoint.service

theorem Composed.method (h : Composed raw roots target g c ms us)
    {m : Method} (hm : m ∈ ms) :
    ∃ unit ∈ us, m ∈ unit.methods ms ∧ ∀ other ∈ us, m ∈ other.methods ms → other = unit := by
  obtain ⟨_, _, src⟩ := h.source
  have bound := h.api.known m hm
  rw [← src.names, List.length_map] at bound
  obtain ⟨unit, mem, _, inside, uniq⟩ := h.owner (List.getElem?_eq_getElem bound)
  simp only [Slice.methods, List.mem_filter, List.contains_eq_mem, decide_eq_true_eq]
  exact ⟨unit, mem, ⟨hm, inside⟩, fun other present found => uniq other present found.2⟩

/-- The very same channel index is exported and imported. Its complete
    payload, interaction, queue, delivery and routing row is shared. -/
theorem Composed.cross (h : Composed raw roots target g c ms us)
    {l : Link} {a b : Site} (edge : g.allLinks[i]? = some l)
    (src : c.sites[l.src]? = some a) (dst : c.sites[l.dst]? = some b) (diff : a.unit ≠ b.unit) :
    ∃ x ∈ us, ∃ y ∈ us, x.Owns target a ∧ y.Owns target b ∧
      i ∈ x.outgoing ∧ i ∈ y.incoming ∧ Transferable l ∧ compatible a b ms l = true := by
  obtain ⟨x, hx, ox, sx, _⟩ := h.owner src
  obtain ⟨y, hy, oy, dy, _⟩ := h.owner dst
  have out : i ∈ x.outgoing := by
    rw [(h.exactRows x hx).2.2.2.2.2.1, mem_cut edge, h.member hx dst, ox.1]
    exact ⟨sx, diff⟩
  have inp : i ∈ y.incoming := by
    rw [(h.exactRows y hy).2.2.2.2.2.2, mem_cut edge, h.member hy src, oy.1]
    exact ⟨dy, Ne.symm diff⟩
  refine ⟨x, hx, y, hy, ox, oy, out, inp, ?_⟩
  simpa [handoff, edge, src, dst] using h.checked x hx i out

end SfCore.Deployment
