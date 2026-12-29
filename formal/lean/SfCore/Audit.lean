import Lean.Elab.Command
import Lean.Util.CollectAxioms

/-!
Audit the entire imported SfCore library, the optional application
modules and the calling module. Module
ownership also catches private declarations and declarations outside the
usual namespace. Transitive dependencies are resolved by Lean itself.
-/
open Lean Elab Command

elab "#audit_sfcore" : command => do
  let env ← getEnv
  let mut audited : Nat := 0
  let mut proofs : Nat := 0
  for (name, info) in env.constants do
    let owned := match env.getModuleIdxFor? name with
      | none => true
      | some i =>
        let owner := env.header.moduleNames[i]!
        (`SfCore).isPrefixOf owner || owner == `Implementation || owner == `Rules ||
          owner == `Decisions || owner == `Code || owner == `RuleCheck
    if !owned then continue
    audited := audited + 1
    if info.isTheorem then proofs := proofs + 1
    let bad := (← collectAxioms name).filter fun a =>
      ![``propext, ``Classical.choice, ``Quot.sound].contains a
    unless bad.isEmpty do
      throwError "unexpected axiom dependencies in {name}: {bad}"
  if proofs == 0 then throwError "SfCore audit found no theorems"
  logInfo m!"SfCore checked {audited} declarations ({proofs} theorem declarations)"
