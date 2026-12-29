import SfCore.Behavior

/-!
# Deterministic decisions inside application code

A source adapter supplies a total function on the supported input type.
Applications own its intended semantics and the interpretation of a result
in context. An unobserved result has no claimed effect. Agreement itself is
required for *every* input, including those with no modeled transition.
-/
namespace SfCore.Decision
open Behavior

variable {b : Spec} {impl : Implementation b} {I O : Type}

structure Model (impl : Implementation b) (I O : Type) where
  expected : I → O
  Context : Type
  input : Context → I
  effect : Context → O → Option (impl.State × impl.Action × impl.State)
  step : ∀ c s a t, effect c (expected (input c)) = some (s,a,t) → impl.program.step s a t
  nonempty : ∃ c s a t, effect c (expected (input c)) = some (s,a,t)

namespace Model
variable (m : Model impl I O) (code : I → O)

/-- One modeled effect of the extracted function. -/
def executed (s : impl.State) (a : impl.Action) (t : impl.State) :=
  ∃ c, m.effect c (code (m.input c)) = some (s,a,t)

def machine : LTS impl.State impl.Action :=
  ⟨impl.program.init, m.executed code⟩

structure Consistent : Prop where
  agrees : ∀ x, code x = m.expected x
  witnessed : ∃ s a t, m.executed code s a t
  steps : ∀ s a t, m.executed code s a t → impl.program.step s a t
  projects : ∀ s a t, m.executed code s a t →
    Behavior.Edge.mk (impl.projection.state s) (impl.projection.label a) (impl.projection.state t) ∈ b.edges
  runs : ∀ s es t, Software.Run (m.machine code) s es t →
    Software.Run b.machine (impl.projection.state s) (es.map impl.projection.label) (impl.projection.state t)

theorem sound (agree : ∀ x, code x = m.expected x) : m.Consistent code := by
  have step : ∀ s a t, m.executed code s a t → impl.program.step s a t := by
    rintro s a t ⟨c,h⟩
    rw [agree] at h
    exact m.step c s a t h
  refine ⟨agree, ?_, step, fun _ _ _ h => impl.projection.preserves (step _ _ _ h), ?_⟩
  · obtain ⟨c,s,a,t,h⟩ := m.nonempty
    exact ⟨s,a,t,c,by rw [agree, h]⟩
  · intro s es t path
    apply impl.projection.project
    induction path with
    | done => exact .done _
    | next h _ ih => exact .next (step _ _ _ h) ih

end Model
end SfCore.Decision
