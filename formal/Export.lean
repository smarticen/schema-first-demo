import ReplayClaims
import LeanExport.Basic
import LeanExport.Parse

/-!
Replay a local pipeline, job refinement, observed traces or the two inventory applications. Verify declarations in the compiled module
and in the file the external checkers will actually read. An export containing
only the library is valid Lean, but is not a replay of the application.
-/
open Lean

namespace SfReplay

private def owner (env : Environment) (name : Name) : Option Name := do
  let i ← env.getModuleIdxFor? name
  return env.header.moduleNames[i]!

def requireEntry (env : Environment) (name : Name) (proof : Bool) : IO ConstantInfo := do
  let some info := env.find? name | throw <| IO.userError s!"missing declaration {name}"
  let expected := if (`Observed).isPrefixOf name then `Observed
    else if (`RefinementCheck).isPrefixOf name then `RefinementCheck
    else if (`Refinements).isPrefixOf name then `Implementation
    else `Application
  unless owner env name == some expected do
    throw <| IO.userError s!"{name} was not declared in the {expected} module"
  unless (if proof then info.isTheorem else info.isDefinition) do
    throw <| IO.userError s!"unexpected declaration kind for {name}"
  return info

-- LeanExport's default encoding drops elaborator metadata and resets the
-- nonDep optimization bit of let expressions. Neither is kernel content.
private partial def exportedExpr (e : Expr) : Expr :=
  e.replace fun
    | .mdata _ body => some (exportedExpr body)
    | .letE n t v b true => some (.letE n (exportedExpr t) (exportedExpr v) (exportedExpr b) false)
    | _ => none

inductive Scope where
  | pipeline | job | observed | paired
  deriving BEq

private def contracts : Scope → List (Name × Name)
  | .pipeline => [(`Application, ``Claims.Model.mk)]
  | .job => [(`Application, ``Claims.Model.mk), (`BusinessTraces, ``Claims.JobTraces.mk),
      (`RefinementCheck, ``Claims.Job.mk)]
  | .observed => [(`Application, ``Claims.Model.mk), (`Application, ``Claims.Backend.mk),
      (`Observed, ``Claims.Observations.mk)]
  | .paired =>
    [`Go.Application, `Node.Application].flatMap (fun ns =>
      [``Claims.Model.mk, ``Claims.Backend.mk, ``Claims.Web.mk].map (ns, ·)) ++
      [(`Go.Application, ``Claims.Client.mk), (`Comparison, ``Claims.Comparison.mk)]

private def Scope.budget : Scope → Nat
  | .pipeline | .job => 119
  | .observed => 11
  | .paired => 103

private def inputName (ns binder : Name) : Name :=
  let s := binder.toString
  if s.startsWith "app_" then `Application ++ Name.mkSimple (s.drop 4).toString
  else if s.startsWith "traces_" then `BusinessTraces ++ Name.mkSimple (s.drop 7).toString
  else if s.startsWith "go_" then `Go.Application ++ Name.mkSimple (s.drop 3).toString
  else if s.startsWith "node_" then `Node.Application ++ Name.mkSimple (s.drop 5).toString
  else ns ++ binder

structure Required where
  proofs : List Name := []
  inputs : List Name := []

def checkClaimType (name : Name) (actual expected : Expr) : IO Unit := do
  unless exportedExpr actual == exportedExpr expected do
    throw <| IO.userError s!"unexpected theorem type for {name}"

-- The generated lookup carries an anonymous proof of presence. Reuse only
-- this argument. The trusted signature fixes the table, service and cell.
private def jobLookup (env : Environment) : IO Expr := do
  let impl ← requireEntry env `Refinements.«behavior.v1.JobService» false
  let cell ← requireEntry env `RefinementCheck.cell0 false
  unless (cell.value? true).map exportedExpr == some (mkConst impl.name) do
    throw <| IO.userError "RefinementCheck.cell0 must reference the job implementation"
  let .app (.const ``SfCore.Behavior.Implementation _) (.app _ found) := exportedExpr cell.type
    | throw <| IO.userError "missing named contract for RefinementCheck.cell0"
  return found

-- Each observation comes from a separate probe. The emitted value may use
-- library constructors but must not be a reference to the source or a peer.
private def observation (name : Name) : Bool :=
  let fields := if (`Observed).isPrefixOf name then
      ["goLog", "tsLog", "goVault", "tsVault", "goZone", "tsZone"]
    else
      ["backendSchema", "clientSchema", "backendFaults", "clientFaults", "backendResponses",
       "clientResponses", "server", "sdk", "browser", "access", "mailboxes", "workers", "bindings0"]
  name == `BusinessTraces.samples || fields.contains name.getString!

def checkObservation (env : Environment) (info : ConstantInfo) : IO Unit := do
  let some value := info.value? true | throw <| IO.userError s!"missing observation {info.name}"
  for ref in value.getUsedConstants do
    let mod := owner env ref
    if mod == owner env info.name || mod == some `Application then
      throw <| IO.userError s!"observation {info.name} depends on application declaration {ref}"

-- Read the telescope of a trusted Lean constructor. Instantiate its data
-- parameters with exactly the application constants. No application value is
-- unfolded when checking a theorem type: two equal logs are still two inputs.
def required (env : Environment) (scope : Scope) : IO Required := do
  let mut result : Required := {}
  for (ns, ctor) in contracts scope do
    let some (.ctorInfo info) := env.find? ctor | throw <| IO.userError s!"missing signature {ctor}"
    unless owner env ctor == some `ReplayClaims do
      throw <| IO.userError s!"unexpected signature owner for {ctor}"
    let mut t := info.type
    for i in [:info.numParams + info.numFields] do
      let .forallE binder ty body _ := t | throw <| IO.userError s!"malformed signature {ctor}"
      if i < info.numParams && binder == `budget then
        t := body.instantiate1 (mkNatLit scope.budget)
        continue
      if ctor == ``Claims.Job.mk && binder == `jobFound then
        t := body.instantiate1 (← jobLookup env)
        continue
      let proof := i >= info.numParams
      let name := if proof then ns ++ binder else inputName ns binder
      let entry ← requireEntry env name proof
      if proof then
        checkClaimType name entry.type ty
        result := { result with proofs := name :: result.proofs }
      else
        unless (if ctor == ``Claims.Job.mk then exportedExpr entry.type == exportedExpr ty
                else Kernel.isDefEqGuarded env {} entry.type ty) do
          throw <| IO.userError s!"unexpected input type for {name}"
        if observation name then checkObservation env entry
        result := { result with inputs := name :: result.inputs }
      t := body.instantiate1 (mkConst name)
  if scope == .observed then
    for n in [`success, `expected, `ocean, `snow, `vaultRules, `vaultCalls, `zoneCalls,
        `vault, `zone, `vaultCheck, `zoneCheck] do
      let name := `Observed ++ n
      let _ ← requireEntry env name false
      unless Kernel.isDefEqGuarded env {} (mkConst name) (mkConst (`SfReplay.Invoice ++ n)) do
        throw <| IO.userError s!"unexpected observation rule for {name}"
      result := { result with inputs := name :: result.inputs }
  return { result with inputs := result.inputs.eraseDups }

def targets (env : Environment) (scope : Scope := .pipeline) : IO (List Name × Required) := do
  let claims ← required env scope
  let mut localTheorems := []
  for (name, info) in env.constants do
    if !info.isTheorem then continue
    let some mod := owner env name | continue
    if mod == `Application || (scope == .observed && mod == `Observed) ||
        (scope == .job && (mod == `Implementation || mod == `RefinementCheck)) ||
        (`SfCore).isPrefixOf mod then
      localTheorems := name :: localTheorems
  unless localTheorems.contains `SfCore.Certificate.sound do
    throw <| IO.userError "missing SfCore.Certificate.sound"
  return (localTheorems, claims)

def checkEntry (data : LeanExport.ExportedEnv) (original : ConstantInfo) : IO Unit := do
  let name := original.name
  let some actual := data.constMap[name]? | throw <| IO.userError s!"export missing {name}"
  unless original.ctorIdx == actual.ctorIdx && original.isUnsafe == actual.isUnsafe &&
         original.levelParams == actual.levelParams && exportedExpr original.type == actual.type do
    throw <| IO.userError s!"exported declaration mismatch for {name}"
  if (original.value? true).map exportedExpr != actual.value? true then
    throw <| IO.userError s!"exported body mismatch for {name}"

-- Check every serialized dependency too. Otherwise a changed definition
-- underneath an unchanged statement could alter its mathematical meaning.
def checkEntries (env : Environment) (data : LeanExport.ExportedEnv) (requiredNames : List Name) : IO Unit := do
  for name in requiredNames do
    unless data.constMap.contains name do throw <| IO.userError s!"export missing {name}"
  for (name, actual) in data.constMap do
    if actual.isAxiom && ![``propext, ``Classical.choice, ``Quot.sound].contains name then
      throw <| IO.userError s!"unexpected exported axiom {name}"
    let some original := env.find? name | throw <| IO.userError s!"unknown exported declaration {name}"
    checkEntry data original

def checkExport (env : Environment) (names : List Name) (path : System.FilePath) (scope : Scope) (claims : Required) : IO Unit := do
  let data ← IO.FS.withFile path .read fun f => LeanExport.parseStream (.ofHandle f)
  checkEntries env data (names ++ claims.inputs ++ claims.proofs)
  let kind := match scope with
    | .pipeline => "pipeline"
    | .job => "pipeline, job refinement and trace replay"
    | .observed => "observed pipeline"
    | .paired => "paired application"
  IO.eprintln s!"Verified {names.length} exported local theorems including {claims.proofs.length} {kind} obligations"

end SfReplay

def main (args : List String) : IO Unit := do
  let dir :: flags := args | throw <| IO.userError "expected the replay directory"
  let scope : SfReplay.Scope ← match flags with
    | [] => pure .pipeline
    | ["--job"] => pure .job
    | ["--observed"] => pure .observed
    | ["--paired"] => pure .paired
    | _ => throw <| IO.userError "expected --job, --observed, --paired or no flag"
  let work := System.FilePath.mk dir
  initSearchPath (← findSysroot) [work]
  let modules := `ReplayClaims :: `Application :: match scope with
    | .job => [`Implementation, `RefinementCheck]
    | .observed => [`Observed]
    | _ => []
  for mod in modules do
    unless (← IO.FS.realPath (← findOLean mod)) == (← IO.FS.realPath (work / s!"{mod}.olean")) do
      throw <| IO.userError s!"unexpected {mod} module path"
  let env ← importModules ((`SfCore :: modules).toArray.map fun mod => {module := mod}) {}
  let (names, claims) ← SfReplay.targets env scope
  let path := work / "proofs.ndjson"
  IO.FS.withFile path .write fun file => do
    IO.withStdout (.ofHandle file) (LeanExport.dumpEnv env (some names))
    file.flush
  SfReplay.checkExport env names path scope claims
