import Lake
open Lake DSL

package SfCore where
  leanOptions := #[
    ⟨`autoImplicit, false⟩
  ]

@[default_target]
lean_lib SfCore where
