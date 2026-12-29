import Export
import SfCore

/-! Negative controls for replay. A library-only environment, look-alike names
    in the wrong module and exports missing or changing a proof must fail. -/
open Lean SfReplay

private def expectRefusal {α : Type} (message : String) (action : IO α) : IO Unit := do
  let .error err ← action.toBaseIO | throw <| IO.userError s!"expected refusal: {message}"
  unless err.toString.contains message do throw err

run_cmd do
  expectRefusal "missing declaration Application." (targets (← getEnv))
  expectRefusal "missing declaration Application." (targets (← getEnv) .job)
  expectRefusal "missing declaration Application." (targets (← getEnv) .observed)
  expectRefusal "missing declaration Go.Application." (targets (← getEnv) .paired)
  expectRefusal "missing declaration Application.nonempty" (requireEntry (← getEnv) `Application.nonempty true)
  for name in [`RefinementCheck.conforms0, `BusinessTraces.checked, `BusinessTraces.safe,
      `RefinementCheck.replayed0] do
    expectRefusal s!"missing declaration {name}" (requireEntry (← getEnv) name true)

-- Correct names, wrong modules and weakened types.
theorem Application.nonempty : True := True.intro
theorem RefinementCheck.conforms0 : True := True.intro
theorem BusinessTraces.checked : True := True.intro
theorem BusinessTraces.safe : True := True.intro
theorem RefinementCheck.replayed0 : True := True.intro

run_cmd do
  let env ← getEnv
  for (name, ctor, index, head) in [
      (`RefinementCheck.conforms0, ``Claims.Job.mk, 1, ``SfCore.Behavior.Implementation.Conforms),
      (`BusinessTraces.checked, ``Claims.JobTraces.mk, 0, ``SfCore.BehaviorTrace.Checked),
      (`BusinessTraces.safe, ``Claims.JobTraces.mk, 1, ``SfCore.BehaviorTrace.Safe),
      (`RefinementCheck.replayed0, ``Claims.Job.mk, 2, ``SfCore.BehaviorTrace.Replayed)] do
    let ownerName := if (`BusinessTraces).isPrefixOf name then `Application else `RefinementCheck
    expectRefusal s!"not declared in the {ownerName} module" (requireEntry env name true)
    let some weak := env.find? name | throwError "missing weakened claim {name}"
    let some (.ctorInfo signature) := env.find? ctor | throwError "missing signature {ctor}"
    let mut ty := signature.type
    for _ in [:signature.numParams + index] do ty := ty.bindingBody!
    let .forallE binder claim _ _ := ty | throwError "missing obligation {name}"
    unless binder.getString! == name.getString! && claim.isAppOf head do
      throwError "unexpected signature for {name}"
    expectRefusal s!"unexpected theorem type for {name}" (checkClaimType name weak.type claim)

run_cmd do
  let env ← getEnv
  expectRefusal "not declared in the Application module" (requireEntry env `Application.nonempty true)
  let some (.thmInfo thm) := env.find? `Application.nonempty | throwError "missing test fixture"
  let original := ConstantInfo.thmInfo thm
  let empty : LeanExport.ExportedEnv := default
  let exported (entry : ConstantInfo) := { empty with constMap := empty.constMap.insert thm.name entry }
  checkEntry (exported original) original
  expectRefusal "export missing" (checkEntry empty original)
  let wrongType := ConstantInfo.thmInfo { thm with type := mkConst ``False }
  expectRefusal "declaration mismatch" (checkEntry (exported wrongType) original)
  let wrongProof := ConstantInfo.thmInfo { thm with value := mkConst ``False }
  expectRefusal "body mismatch" (checkEntry (exported wrongProof) original)

-- A self-comparison can typecheck by reflexivity even for real observations.
-- Keep the literal references to each independent input in the statement.
private def leftInput : List Nat := [2,3]
private def rightInput : List Nat := [2,3]
private def copiedInput : List Nat := leftInput
private theorem agreement : leftInput = rightInput := rfl
private theorem selfComparison : leftInput = leftInput := rfl

run_cmd do
  let env ← getEnv
  let some wanted := env.find? ``agreement | throwError "missing comparison"
  let some same := env.find? ``selfComparison | throwError "missing self comparison"
  unless Kernel.isDefEqGuarded env {} wanted.type same.type do
    throwError "negative control should be definitionally equal"
  checkClaimType wanted.name wanted.type wanted.type
  expectRefusal "unexpected theorem type" (checkClaimType wanted.name same.type wanted.type)
  expectRefusal "unexpected theorem type" (checkClaimType wanted.name (mkConst ``True) wanted.type)
  let some measured := env.find? ``rightInput | throwError "missing test input"
  let some copied := env.find? ``copiedInput | throwError "missing input alias"
  checkObservation env measured
  expectRefusal "depends on application declaration" (checkObservation env copied)
  let empty : LeanExport.ExportedEnv := default
  let entry (info : ConstantInfo) := { empty with constMap := empty.constMap.insert info.name info }
  let some (.defnInfo original) := env.find? ``leftInput | throwError "missing dependency"
  let changed := ConstantInfo.defnInfo { original with value := mkConst ``rightInput }
  expectRefusal "body mismatch" (checkEntries env (entry changed) [])
  let some forbidden := env.find? ``sorryAx | throwError "missing negative control"
  expectRefusal "unexpected exported axiom" (checkEntries env (entry forbidden) [])
