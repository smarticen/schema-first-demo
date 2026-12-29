import SfCore

/-!
Independent signatures for the replay fixtures. Data parameters denote
concrete definitions from the replayed modules. Each field names a theorem
whose type must match *after substituting those constants*, without unfolding
them. For example, replacing the Node side of a comparison with Go is a failure
even when both applications really are definitionally equal.
-/
namespace SfReplay.Claims
open SfCore
set_option autoImplicit false

structure Model (budget : Nat)
    (units : List Deployment.Slice) (behaviors : List Behavior.Spec)
    (rawInput : Protobuf.Bytes) (roots : List String) (language : Nat)
    (model : Certificate) (descriptor : Translation.Graph) (schema : Wire.Schema)
    (grants : List Roles.Grant) (methods : List Translation.Method) (faults : List Faults.Decl)
    (actors : List Translation.Actor) (operators : List Translation.Operator)
    (catalog : Translation.Catalog) (paths : List (List Translation.Decl)) (unbound : List String)
    (chain0 : FlatPipeline) (route0 : List Nat) (declarations0 : List Translation.Decl) : Prop where
  fromProtobuf : Protobuf.Verified rawInput roots language descriptor catalog methods schema faults
  grantsFromProtobuf :
    Protobuf.roleDeclarations rawInput roots = some (grants.map Roles.Grant.source)
  grantsValid : Roles.Valid grants methods
  grantPermissions {u : Access.Principal} (a : String) :
    a ∈ (Access.expand grants u).permissions ↔ a ∈ u.permissions ∨
      ∃ g ∈ grants, g.source.name ∈ u.roles ∧
        ∃ p ∈ grants, Roles.Reaches grants g p.source.name ∧ a ∈ p.source.permissions
  grantRoles {u : Access.Principal} (r : String) :
    r ∈ (Access.expand grants u).roles ↔ r ∈ u.roles ∨
      ∃ g ∈ grants, g.source.name ∈ u.roles ∧ Roles.Reaches grants g r
  completeInput : Protobuf.Reads rawInput roots
  composed : Deployment.Composed rawInput roots language descriptor catalog methods units
  behaviorsChecked : Behavior.Checked rawInput roots descriptor.services behaviors
  behaviorSafety : Behavior.Safe behaviors
  nonempty : 0 < model.ranks.length
  valid : model.Safe
  corresponds : descriptor.Agrees model
  routed : Translation.Routed descriptor
  actorsValid : Translation.Actors descriptor actors
  declared : Translation.Interface descriptor methods
  schemaValid : schema.Valid
  faultsValid : Faults.Declared schema faults
  referenced : Wire.References schema descriptor methods actors
  operatorsValid : Translation.Operators descriptor actors operators
  operatorTypes : ∀ op ∈ operators, op.ingress.payload ∈ Wire.available schema
  gaps : catalog.gaps (Translation.declaredNodes methods actors operators paths) = unbound
  coverage : Translation.Coverage catalog descriptor schema methods actors operators paths 0
  complete : ∀ l ∈ descriptor.allLinks, catalog.localPipeline l = true →
    ∃ path ∈ paths, (∃ a ∈ path, a.node = l.src) ∧ (∃ b ∈ path, b.node = l.dst)
  chain0Valid : chain0.Safe
  chain0Connected : chain0.SafeIn model route0
  chain0Corresponds : Translation.Path descriptor declarations0 model route0 chain0
  chain0Budget : FlatPipeline.budget chain0.stages = budget
  chain0Bound {x : FlatPipeline.Load} {a b : Nat} (h : FlatPipeline.Run chain0 x a b) :
    FlatPipeline.occupancy chain0.stages x ≤ budget ∧ b ≤ a ∧ a ≤ b + budget
  chain0Drain {x : FlatPipeline.Load} {a b : Nat} (h : FlatPipeline.Run chain0 x a b) :
    ∃ y, FlatPipeline.Advances chain0 x y (FlatPipeline.effort chain0.stages x) ∧
      FlatPipeline.Idle chain0 y ∧ FlatPipeline.Run chain0 y a a
  chain0FirstEntry : FlatPipeline.Run chain0 (FlatPipeline.enqueue FlatPipeline.empty 0) 1 0
  chain0DrainAll {x y : FlatPipeline.Load} {a b n : Nat}
      (run : FlatPipeline.Run chain0 x a b) (path : FlatPipeline.Advances chain0 x y n)
      (done : n = FlatPipeline.effort chain0.stages x ∨ FlatPipeline.Stopped chain0 y) :
    n = FlatPipeline.effort chain0.stages x ∧ FlatPipeline.Idle chain0 y ∧
      FlatPipeline.Run chain0 y a a ∧ ∀ k, FlatPipeline.Run chain0 y a k → k = a

structure JobTraces (app_behaviors : List Behavior.Spec) (samples : List BehaviorTrace.Trace) : Prop where
  checked : BehaviorTrace.Checked app_behaviors samples
  safe : BehaviorTrace.Safe app_behaviors samples

structure Job (app_behaviors : List Behavior.Spec)
    (jobFound : (app_behaviors.find? (fun b => b.service == "behavior.v1.JobService")).isSome)
    (cell0 : Behavior.Implementation (Behavior.named app_behaviors "behavior.v1.JobService" jobFound))
    (traces_samples : List BehaviorTrace.Trace) : Prop where
  coverage : app_behaviors.map Behavior.Spec.service = ["behavior.v1.JobService"]
  conforms0 : cell0.Conforms
  replayed0 : BehaviorTrace.Replayed cell0 traces_samples

structure Backend (model : Certificate) (descriptor : Translation.Graph)
    (schema backendSchema : Wire.Schema) (faults : List Faults.Decl) (backendFaults : List Faults.Fault)
    (grants : List Roles.Grant) (methods : List Translation.Method) (server : List Translation.Endpoint) (access : List Access.Trial)
    (catalog : Translation.Catalog) (actors : List Translation.Actor)
    (operators : List Translation.Operator) (mailboxes workers : List Translation.Mailbox)
    (paths : List (List Translation.Decl)) (emittedPaths : List (List Translation.Binding)) (unbound : List String)
    (chain0 : FlatPipeline) (route0 : List Nat) (declarations0 : List Translation.Decl)
    (bindings0 : List Translation.Binding) : Prop where
  backendMatches : Wire.Matches schema backendSchema
  backendErrors : Faults.Matches schema faults backendFaults
  errorTransport {f : Faults.Fault} (h : f ∈ backendFaults) :
    400 ≤ f.status ∧ f.status ≤ 599 ∧ f.rpc = Faults.rpcCode f.status ∧ 1 ≤ f.rpc ∧ f.rpc ≤ 16
  serverMatches : Translation.Matches descriptor methods .server server
  serverTyped {e : Translation.Endpoint} (h : e ∈ server) :
    e.input ∈ Wire.available backendSchema ∧ e.output ∈ Wire.available backendSchema
  accessChecked : Access.expected grants server = access
  accessMatches : Access.expected grants (Translation.expose .server methods) = access
  validationReached {e : Translation.Endpoint} (h : e ∈ server) :
    ∃ u, (⟨e.service, e.method, u, Access.invalid⟩ : Access.Trial) ∈ access
  authBeforeValidation {e : Translation.Endpoint} (h : e ∈ server)
      (closed : e.policy.publicAccess = false) :
    ⟨e.service, e.method, Access.guest, Access.unauthenticated⟩ ∈ access
  substitutedDenied {e : Translation.Endpoint} (h : e ∈ server)
      (closed : e.policy.publicAccess = false) {a : String} (required : a ∈ e.policy.permissions) :
    ⟨e.service, e.method, Access.substituted grants e.policy a, Access.permissionDenied⟩ ∈ access
  foreignRoleDenied {e : Translation.Endpoint} (h : e ∈ server)
      (closed : e.policy.publicAccess = false) (roles : e.policy.roles ≠ []) :
    ⟨e.service, e.method, Access.withRole e.policy (Access.foreignGrant grants e.policy), Access.roleDenied⟩ ∈ access
  roleChecked {e : Translation.Endpoint} (h : e ∈ server)
    (closed : e.policy.publicAccess = false) {g : Roles.Grant} (mem : g ∈ grants) :
    Access.trial grants e (Access.roleOnly g) ∈ access
  mailboxesMatch : Translation.Mailboxes descriptor actors mailboxes
  workersMatch : Translation.Workers descriptor actors operators workers
  constructors : (catalog.actors descriptor schema).map Translation.Actor.lower = mailboxes ∧
    (catalog.operators descriptor).map Translation.Operator.lower = workers
  chain0Emitted : Translation.Emitted declarations0 model route0 chain0 bindings0
  observedGaps : catalog.gaps (Translation.observedNodes server mailboxes workers emittedPaths) = unbound
  wiring : Translation.Wiring descriptor model paths emittedPaths
  realized : Translation.Realized catalog descriptor model paths emittedPaths

structure Web (descriptor : Translation.Graph) (methods : List Translation.Method)
    (server sdk browser : List Translation.Endpoint) (backendFaults : List Faults.Fault)
    (backendResponses : List Faults.Response) : Prop where
  sdkMatches : Translation.Matches descriptor methods .sdk sdk
  browserMatches : Translation.Matches descriptor methods .browser browser
  callable {e : Translation.Endpoint} (h : e ∈ server) (upload : e.clientStream = false) : e ∈ browser
  connectMatches : backendFaults.map Faults.Fault.response = backendResponses
  redacted {f : Faults.Fault} (h : f ∈ backendFaults) (hidden : f.rpc = 13 ∨ f.rpc = 2) :
    f.response ∈ backendResponses ∧ f.response.code = f.rpc ∧ f.response.message = "internal server error"

structure Client (schema backendSchema clientSchema : Wire.Schema) (faults : List Faults.Decl)
    (backendFaults clientFaults : List Faults.Fault)
    (backendResponses clientResponses : List Faults.Response) : Prop where
  clientMatches : Wire.Matches schema clientSchema
  interoperable (name : String) (tag : Nat) :
    Wire.fieldAt backendSchema name tag = Wire.fieldAt clientSchema name tag
  clientErrors : Faults.Matches schema faults clientFaults
  errorsAgree : backendFaults = clientFaults
  sdkResponses : clientFaults.map Faults.Fault.response = clientResponses
  connectAgree : backendResponses = clientResponses

structure Comparison
    (go_rawInput node_rawInput : Protobuf.Bytes) (go_roots node_roots : List String)
    (go_language node_language : Nat)
    (go_descriptor node_descriptor : Translation.Graph)
    (go_schema node_schema go_backendSchema node_backendSchema go_clientSchema : Wire.Schema)
    (go_methods node_methods : List Translation.Method) (go_faults node_faults : List Faults.Decl)
    (go_model node_model : Certificate) (go_catalog node_catalog : Translation.Catalog)
    (go_paths node_paths : List (List Translation.Decl))
    (go_emittedPaths node_emittedPaths : List (List Translation.Binding))
    (go_mailboxes node_mailboxes go_workers node_workers : List Translation.Mailbox)
    (go_server node_server go_browser node_browser go_sdk node_sdk : List Translation.Endpoint)
    (go_access node_access : List Access.Trial) (go_backendFaults node_backendFaults : List Faults.Fault)
    (go_backendResponses node_backendResponses go_clientResponses : List Faults.Response) : Prop where
  input : go_rawInput = node_rawInput ∧ go_roots = node_roots ∧ go_language = 1 ∧ node_language = 4
  occupied : 0 < go_server.length + go_mailboxes.length + go_workers.length + go_emittedPaths.length
  source : go_descriptor = node_descriptor ∧ go_schema = node_schema ∧
    go_methods = node_methods ∧ go_faults = node_faults
  execution : go_model = node_model ∧ go_catalog = node_catalog ∧ go_paths = node_paths ∧
    go_emittedPaths = node_emittedPaths ∧ go_mailboxes = node_mailboxes ∧ go_workers = node_workers
  services : go_server = node_server
  admission : go_access = node_access
  wire : go_backendSchema = node_backendSchema
  field (name : String) (tag : Nat) :
    Wire.fieldAt go_backendSchema name tag = Wire.fieldAt node_backendSchema name tag
  errors : go_backendFaults = node_backendFaults
  replies : go_backendResponses = node_backendResponses
  browserErrors : go_clientResponses = node_backendResponses
  client : go_clientSchema = node_backendSchema
  clients : go_sdk = node_sdk ∧ go_browser = node_browser
  callable {e : Translation.Endpoint} (h : e ∈ go_server) (fetch : e.clientStream = false) : e ∈ node_browser

open ActorTrace


structure Observations (app_backendFaults : List Faults.Fault)
    (app_route0 : List Nat) (app_chain0 : FlatPipeline) (app_bindings0 : List Translation.Binding)
    (app_actors : List Translation.Actor) (app_mailboxes : List Translation.Mailbox)
    (app_operators : List Translation.Operator) (app_workers : List Translation.Mailbox)
    (expected : List Trace.Case) (goLog tsLog : List Trace.Event)
    (success : Nat → Nat → Trace.Case)
    (zone vault : Translation.Mailbox) (ocean snow : List Nat)
    (vaultCheck zoneCheck : List (Nat × Nat × List Nat) → Bool) (goVault tsVault goZone tsZone : List (Nat × Nat × List Nat)) : Prop where
  actual_errors :
    app_backendFaults = [⟨"invoice.v1.ErrorReason", "INVOICE_THROTTLED", "INVOICE_THROTTLED",
      1, 429, 8, "invoice busy", "invoice.busy", true, 2⟩]
  actual_chain :
    app_route0 = [2,1,0] ∧ app_chain0.stages = [⟨1,0,2,1⟩, ⟨0,2,2,3⟩, ⟨2,3,1,2⟩] ∧
    FlatPipeline.budget app_chain0.stages = 11
  actual_mailboxes :
    app_actors = [
      ⟨3, "invoice.v1.VaultCommand", "invoice.v1.VaultState", "", false, 0, 0, 0⟩,
      ⟨4, "invoice.v1.VaultCommand", "invoice.v1.VaultState", "account_key", true, 0, 6, 1⟩] ∧
    app_mailboxes = [
      ⟨3, "invoice.v1.VaultCommand", "invoice.v1.VaultState", "", 256, 1, 1, true⟩,
      ⟨4, "invoice.v1.VaultCommand", "invoice.v1.VaultState", "account_key", 1, 1, 4, false⟩]
  actual_operators :
    app_operators = [⟨5, ⟨"in", "invoice.v1.ZscoreCommand", 1, 2, 0, 0, 0, 6, 1⟩, 2⟩] ∧
    app_workers = [⟨5, "invoice.v1.ZscoreCommand", "", "", 1, 2, 1, false⟩]
  go_valid : Trace.Valid app_chain0 expected goLog
  ts_valid : Trace.Valid app_chain0 expected tsLog
  go_emitted : Trace.Valid (Translation.observed app_bindings0) expected goLog
  ts_emitted : Trace.Valid (Translation.observed app_bindings0) expected tsLog
  different_schedules : goLog ≠ tsLog
  agree (id : Nat) : Trace.project id goLog = Trace.project id tsLog
  retagged : Trace.check app_chain0 expected (goLog.set 0 (.enter 12 0 5)) = false
  repeated :
    Trace.check app_chain0 expected (tsLog ++ [.reply 11 .ok 15]) = false ∧
    Trace.check app_chain0 (success 12 12 :: expected) tsLog = false
  observed_shards :
    slot zone ocean = 2 ∧ slot zone [99] = 2 ∧ slot zone snow = 1 ∧
    slot vault ocean = 0 ∧ slot vault snow = 0
  go_commits : vaultCheck goVault = true ∧ zoneCheck goZone = true
  ts_commits : vaultCheck tsVault = true ∧ zoneCheck tsZone = true
  same_snapshots : goVault = tsVault ∧ goZone = tsZone
  committed_failure :
    vaultCheck (goVault.set 6 (0,16,[2,3,4,7])) = false ∧
    zoneCheck (tsZone.set 6 (0,16,[2,3,11])) = false

end SfReplay.Claims

/- These are the immutable test inputs, never the observed schedules, replies
   or snapshots. A checker hard-coded to accept the supplied observations must
   not become the specification merely by retaining its name and type. -/
namespace SfReplay.Invoice
open SfCore ActorTrace

def success (id n : Nat) : Trace.Case := ⟨id, [n,n+1,(n+1)*2,(n+1)*2+3], .ok⟩
def expected : List Trace.Case := [
  success 11 5, success 12 12, ⟨13,[3,4],.failed⟩, ⟨14,[4,5],.cancelled⟩,
  ⟨15,[],.invalid⟩, ⟨16,[6],.invalid⟩, ⟨17,[7,8],.invalid⟩, ⟨18,[8,9,18],.invalid⟩,
  ⟨19,[],.cancelled⟩, success 20 10, ⟨21,[],.rejected⟩]

abbrev Command := List Nat × Nat × Bool
def ocean := [233,155,170,240,159,140,138]
def snow := [233,155,170]
def vaultRules : Rules (Nat × List Nat) Command where
  initial := (0,[])
  key := Prod.fst
  accept cmd := !cmd.1.isEmpty && decide (0 < cmd.2.1)
  update s cmd := if cmd.2.2 then none else some (s.1 + cmd.2.1, s.2 ++ [cmd.2.1])
  validate s := decide (s.1 < 1000)

def common : List (Attempt Command) :=
  [.deliver (ocean,2,false), .deliver (ocean,3,false), .deliver (ocean,0,false),
   .deliver (ocean,4,true), .deliver (ocean,1000,false)]
def vaultCalls : List (Attempt Command) := common ++ [
  .cancel (ocean,16,false), .deliver ([99],7,false), .deliver (snow,11,false),
  .deliver (ocean,1,false), .closed]
def zoneCalls : List (Attempt Command) := common ++ [
  .full, .deliver (snow,11,false), .cancel (ocean,16,false), .deliver ([99],7,false),
  .deliver (ocean,1,false), .closed]
def vault : Translation.Mailbox := ⟨3,"invoice.v1.VaultCommand","invoice.v1.VaultState","",256,1,1,true⟩
def zone : Translation.Mailbox := ⟨4,"invoice.v1.VaultCommand","invoice.v1.VaultState","account_key",1,1,4,false⟩
def vaultCheck := ActorTrace.check vaultRules vault id (0,[]) vaultCalls
def zoneCheck := ActorTrace.check vaultRules zone id (0,[]) zoneCalls

end SfReplay.Invoice
