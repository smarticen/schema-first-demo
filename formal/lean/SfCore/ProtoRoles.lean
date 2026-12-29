import SfCore.ProtoSource
import SfCore.Roles

namespace SfCore.Protobuf

/-- Read file_arch.roles only from FileToGenerate. Imported roles do not
    join the application's hierarchy. Preserve the original declaration
    order and reject a second owner, even when its role names are disjoint. -/
def roleDeclarations (raw : Bytes) (roots : List String) : Option (List Roles.Decl) := do
  let groups ← (← originalFiles raw roots).mapM fun f => do
    if !f.input then return []
    let opt ← (← f.fields.child 8).child 51003
    (← opt.children 2).mapM fun r => do
      return (⟨← r.str 1, ← r.strings 2, ← r.strings 3⟩ : Roles.Decl)
  guard ((groups.filter (!·.isEmpty)).length ≤ 1)
  return groups.flatten

end SfCore.Protobuf
