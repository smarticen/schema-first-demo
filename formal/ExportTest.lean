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
  expectRefusal "missing declaration Application." (targets (← getEnv) .observed)
  expectRefusal "missing declaration Go.Application." (targets (← getEnv) .paired)
  expectRefusal "missing declaration Application.nonempty" (requireEntry (← getEnv) `Application.nonempty true)

-- Correct namespace, wrong module. Do not accidentally accept this theorem.
theorem Application.nonempty : True := True.intro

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
