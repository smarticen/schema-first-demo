import SfCore.ProtoMethods
import SfCore.ProtoSchema
import SfCore.ProtoExtensions

/-!
# Derivation of the software model from binary descriptor fields

The compiler's graph, selected services and method tables are *outputs* of
this specification. In particular they are not used to pick services or
to recover missing values from a runtime. This also checks the implicit
dependency and event links which have no channel declaration.
-/
namespace SfCore.Protobuf
open Translation

structure Manifest where
  name : String
  units : List UnitDecl
  channels : List Fields

def manifest (f : File) : Option (List Manifest) := do
  if !f.input then return []
  let fileOptions ← f.fields.child 8
  let some a ← (← fileOptions.child 51003).child? 1 | return []
  let topo ← a.child 4
  let units ← (← topo.children 4).mapM fun u => do
    return (⟨← u.str 1,← u.num 2,← u.strings 5⟩ : UnitDecl)
  return [⟨← a.str 1,units,← topo.children 3⟩]

def endpoints (ch : Fields) : Option (String × String) := do
  return (← (← ch.child 2).str 1, ← (← ch.child 3).str 1)

/-- Cache a positional comparison key. Its order is only a search hint:
    a successful result still requires exact equality of source names.
    Protobuf service identifiers are ASCII and cannot contain NUL. -/
def orderKey (s : String) : Nat × Nat :=
  s.toList.foldl (fun (x,n) c => (128*x + c.toNat, n+7)) (0,0)

def earlier (a b : Nat × Nat) : Bool :=
  decide (a.1 <<< b.2 < b.1 <<< a.2)

private def serviceOrder (a b : Service) : Bool :=
  !earlier (orderKey b.site.name) (orderKey a.site.name)

def Service.references (c : Service) : List String :=
  if c.parent.isEmpty then c.depends else c.parent :: c.depends

/-- Fixed point of file roots, explicit topology membership, dependencies
    and supervisors. The bound is the number of service declarations. -/
def reach (all : List Service) : Nat → List String → Option (List Service)
  | 0, _ => none
  | n+1, needed => do
    let chosen := all.filter fun c => c.site.owned || needed.contains c.site.name
    let names := chosen.map (·.site.name)
    guard (needed.all (names.contains ·))
    let next := (chosen.flatMap Service.references).filter (!names.contains ·)
    if next.isEmpty then return chosen
    reach all n (names ++ next)

def select (services : List Service) (units : List UnitDecl)
    (cs : List Fields) : Option (List Service) := do
  let all := orderBy services serviceOrder
  let pairs ← cs.mapM endpoints
  let needed := units.flatMap UnitDecl.members ++
    (pairs.flatMap (fun p => [p.1,p.2])).filter (· != "external")
  if all.all (·.site.owned) then
    guard (needed.all ((all.map (·.site.name)).contains ·))
    return all
  reach all (all.length+1) needed

/-- A balanced index avoids rechecking all preceding identifiers for every
    edge in a long service chain. It can only return an original position. -/
inductive NameIndex
  | leaf
  | branch (name : String) (index : Nat) (left right : NameIndex)

def NameIndex.build : Nat → List (String × Nat) → NameIndex
  | 0, _ => .leaf
  | n+1, items =>
    let mid := items.length / 2
    match items.drop mid with
    | [] => .leaf
    | (name,i) :: rest => .branch name i (build n (items.take mid)) (build n rest)

def NameIndex.get (key : String) : NameIndex → Option Nat
  | .leaf => none
  | .branch name i left right =>
    let a := orderKey key
    let b := orderKey name
    if earlier a b then get key left
    else if earlier b a then get key right
    else if key == name then some i else none

theorem NameIndex.mem {items : List (String × Nat)} {name : String} {i n : Nat}
    (h : (build n items).get name = some i) : (name,i) ∈ items := by
  induction n generalizing items with
  | zero => simp [build, get] at h
  | succ n ih =>
    simp only [build] at h
    split at h
    · simp [get] at h
    · rename_i a j xs eq
      simp only [get] at h
      split at h
      · exact List.mem_of_mem_take (ih h)
      · split at h
        · exact List.mem_of_mem_drop (i := items.length / 2)
            (by rw [eq]; exact List.mem_cons_of_mem _ (ih h))
        · split at h
          · obtain rfl := eq_of_beq (by assumption : name == a)
            obtain rfl := Option.some.inj h
            exact List.mem_of_mem_drop (i := items.length / 2) (by rw [eq]; exact List.mem_cons_self)
          · contradiction

def namesIndex (names : List String) : NameIndex :=
  .build (names.length+1) names.zipIdx

theorem namesIndex_sound {names : List String} {name : String} {i : Nat}
    (h : (namesIndex names).get name = some i) : names[i]? = some name :=
  List.mem_zipIdx_iff_getElem?.mp (NameIndex.mem h)

def endIndex (names : List String) (name : String) : Option Nat :=
  if name == "external" then some names.length else (namesIndex names).get name

def channel (names : List String) (r : Fields) : Option Link := do
  let src ← r.child 2
  let dst ← r.child 3
  let bp ← r.child 7
  return ⟨← endIndex names (← src.str 1), ← endIndex names (← dst.str 1),
    ← r.num 5, ← bp.num 1, ← bp.num 2, ← r.num 6, ← r.num 9, ← r.num 10,
    ← r.num 8, ← src.str 2, ← dst.str 2, ← r.str 4, ← r.str 11⟩

def implied (declared : List Link) (i j : Nat) (payload : String) : List Link :=
  let present := declared.any fun l =>
    l.src == i && l.dst == j &&
      (if l.interaction == 1 then payload.isEmpty else !l.payload.isEmpty && payload == l.payload)
  if present then []
  else [⟨i,j,if payload.isEmpty then 1 else 5,0,0,2,0,0,1,"","",payload,""⟩]

def dependencies (names : List String) (cs : List Service) (declared : List Link) :
    Option (List Link) := do
  let calls ← cs.zipIdx.mapM fun (c,i) => do
    let edges ← c.depends.mapM fun name => do
      let dst ← (namesIndex names).get name
      return implied declared i dst ""
    return edges.flatten
  let events := cs.zipIdx.flatMap fun (consumer,j) =>
    consumer.consumes.flatMap fun msg =>
      cs.zipIdx.flatMap fun (producer,i) =>
        if producer.ops.any (·.emits.contains msg) then implied declared i j msg else []
  return calls.flatten ++ events

def serviceMethods (p : Service × Nat) : List Method :=
  let (c,i) := p
  let cache := c.ops.any fun m => 0 < m.policy.ttlSeconds
  c.ops.map (Operation.expose i c.site cache)

structure Plan where
  catalog : Catalog
  links : List Link
  boundary : List Link
  methods : List Method
  errors : List Faults.Decl
  deriving DecidableEq

def manifestsOf (fs : List File) : Option (List Manifest) := do
  let ordered := orderBy fs (fun a b => decide (a.name ≤ b.name))
  return orderBy (← ordered.mapM manifest).flatten (fun a b => decide (a.name ≤ b.name))

/-- Keep service payloads in their original order, even when the final
    catalog is sorted by qualified name. No service is selected yet. -/
def packetsIn (fs : List File) : Option (List UnitDecl × List Packet) := do
  let manifests ← manifestsOf fs
  let groups ← fs.mapM fun f => do
    return (← f.fields.blobs 6).map fun b => (⟨f.packageName, f.input, b⟩ : Packet)
  return (manifests.flatMap Manifest.units, groups.flatten)

def packets (raw : Bytes) (roots : List String) : Option (List UnitDecl × List Packet) := do
  packetsIn (← originalFiles raw roots)

def readServices (us : List UnitDecl) (lang : Nat) (ps : List Packet) : Option (List Service) :=
  ps.mapM (service us lang)

/-- Each chunk is a separate proof checked by the kernel. The append
    theorem consumes the complete input and output of each, in order. -/
theorem read_append {us : List UnitDecl} {lang : Nat} {ps qs : List Packet}
    {xs ys : List Service} (left : readServices us lang ps = some xs)
    (right : readServices us lang qs = some ys) :
    readServices us lang (ps ++ qs) = some (xs ++ ys) := by
  unfold readServices at *
  simp [List.mapM_append, left, right]

def resolveIn (fs : List File) (language : Nat)
    (services : List Service) : Option Plan := do
  guard (0 < language && language ≤ 6)
  let manifests ← manifestsOf fs
  let channels := manifests.flatMap Manifest.channels
  let nodes ← select services (manifests.flatMap Manifest.units) channels
  let sites := nodes.map Service.site
  let names := sites.map Site.name
  let declared ← channels.mapM (channel names)
  let derived ← dependencies names nodes declared
  let localEdge := fun (l : Link) => l.src < names.length && l.dst < names.length
  let internal := declared.filter localEdge
  return ⟨⟨sites, internal.length⟩, internal ++ derived, declared.filter (!localEdge ·),
    nodes.zipIdx.flatMap serviceMethods, ← errorsOf fs⟩

def resolve (raw : Bytes) (roots : List String) (language : Nat)
    (services : List Service) : Option Plan := do
  resolveIn (← originalFiles raw roots) language services

def planOf (fs : List File) (language : Nat) : Option Plan := do
  let (units, rows) ← packetsIn fs
  resolveIn fs language (← readServices units language rows)

def decode (raw : Bytes) (roots : List String) (language : Nat) : Option Plan :=
  (originalFiles raw roots).bind (planOf · language)

theorem decode_from_chunks {raw : Bytes} {roots : List String} {lang : Nat}
    {us : List UnitDecl} {ps : List Packet} {xs : List Service} {plan : Plan}
    (all : packets raw roots = some (us, ps))
    (parsed : readServices us lang ps = some xs)
    (linked : resolve raw roots lang xs = some plan) :
    decode raw roots lang = some plan := by
  cases e : originalFiles raw roots with
  | none => simp [packets,e] at all
  | some fs =>
    have hp : packetsIn fs = some (us,ps) := by simpa [packets,e] using all
    simpa [decode,planOf,e,hp,parsed] using (show resolveIn fs lang xs = some plan by
      simpa [resolve,e] using linked)

def wire (raw : Bytes) (roots : List String) (g : Graph) (c : Catalog)
    (ms : List Method) : Option Wire.Schema := do
  schemaOf (← originalFiles raw roots) g c ms

structure Verified (raw : Bytes) (roots : List String) (language : Nat)
    (g : Graph) (sites : Catalog) (ms : List Method) (s : Wire.Schema) (ds : List Faults.Decl) : Prop where
  plan : decode raw roots language = some ⟨sites,g.links,g.boundary,ms,ds⟩
  names : sites.sites.map Site.name = g.services
  fields : wire raw roots g sites ms = some s
  slotsChecked : declarationsChecked raw roots = true

variable {input : Bytes} {roots : List String} {lang : Nat} {g : Graph} {c : Catalog}
  {ms : List Method} {s : Wire.Schema} {ds : List Faults.Decl}

theorem Verified.reads (h : Verified input roots lang g c ms s ds) : Reads input roots := by
  cases e : originalFiles input roots with
  | none => have q := h.plan; simp [decode,e] at q
  | some fs => exact Protobuf.reads e

/-- Even if two consumers are changed together, the same binary input,
    entry list and deployment target admit only one operational plan. -/
theorem Verified.unique {g' : Graph} {c' : Catalog} {ms' : List Method} {s' : Wire.Schema}
    {ds' : List Faults.Decl} (h : Verified input roots lang g c ms s ds)
    (k : Verified input roots lang g' c' ms' s' ds') :
    c = c' ∧ g.services = g'.services ∧ g.links = g'.links ∧ g.boundary = g'.boundary ∧
    ms = ms' ∧ ds = ds' := by
  have eq := h.plan.symm.trans k.plan
  simp only [Option.some.injEq, Plan.mk.injEq] at eq
  exact ⟨eq.1, h.names.symm.trans ((congrArg (fun a : Catalog => a.sites.map Site.name) eq.1).trans k.names),
    eq.2⟩

/-- With the same graph of type indices, no alternative schema
    (including a different import closure) can pass by self-selection. -/
theorem Verified.uniqueSchema {s' : Wire.Schema} {c' : Catalog} {ms' : List Method}
    {ds' : List Faults.Decl} (h : Verified input roots lang g c ms s ds)
    (k : Verified input roots lang g c' ms' s' ds') : s = s' := by
  obtain ⟨rfl, _, _, _, rfl, _⟩ := h.unique k
  exact Option.some.inj (h.fields.symm.trans k.fields)

/-- No registration can be justified solely by the agreement of two
    readers: the endpoint set must follow from decoding the original fields. -/
theorem Verified.registered {surface : Surface} {es : List Translation.Endpoint}
    (h : Verified input roots lang g c ms s ds) (obs : Matches g ms surface es) :
    (decode input roots lang).map (fun m => expose surface m.methods) = some es := by
  rw [h.plan, ← obs.exactRows]
  rfl

theorem Verified.reflects {actual : Wire.Schema} (h : Verified input roots lang g c ms s ds)
    (obs : Wire.Matches s actual) : wire input roots g c ms = some actual :=
  h.fields.trans (congrArg some obs.exactRows)

theorem Verified.emittedErrors {actual : List Faults.Fault}
    (h : Verified input roots lang g c ms s ds) (obs : Faults.Matches s ds actual) :
    (decode input roots lang).map (fun m => m.errors.map (·.lower s)) = some actual := by
  rw [h.plan, ← obs.exactRows]
  rfl

end SfCore.Protobuf
