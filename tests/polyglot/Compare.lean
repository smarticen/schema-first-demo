import GoApp
import NodeApp

/-! Compare two separately checked applications. The descriptor digests and
    compilation targets need not coincide. Every observation on the shared
    contract, including actual error replies, must be definitionally equal. -/
open SfCore
namespace Polyglot

theorem source :
    GoApp.schema = NodeApp.schema ∧ GoApp.faults = NodeApp.faults ∧
    GoApp.descriptor = NodeApp.descriptor ∧ GoApp.methods = NodeApp.methods :=
  ⟨rfl, rfl, rfl, rfl⟩

theorem contracts :
    GoApp.grants = NodeApp.grants ∧ GoApp.behaviors = NodeApp.behaviors := ⟨rfl,rfl⟩

theorem execution :
    GoApp.model = NodeApp.model ∧ GoApp.catalog = NodeApp.catalog ∧
    GoApp.paths = NodeApp.paths ∧ GoApp.emittedPaths = NodeApp.emittedPaths ∧
    GoApp.mailboxes = NodeApp.mailboxes ∧ GoApp.workers = NodeApp.workers :=
  ⟨rfl, rfl, rfl, rfl, rfl, rfl⟩

theorem endpoints :
    GoApp.server = NodeApp.server ∧ GoApp.sdk = NodeApp.sdk ∧ GoApp.browser = NodeApp.browser :=
  ⟨rfl, rfl, rfl⟩

-- The matrix is collected separately in the two runtimes. Derive its
-- equality from the shared method contracts, without assuming equal logs.
theorem admission : GoApp.access = NodeApp.access := by
  rw [← GoApp.accessMatches, ← NodeApp.accessMatches, source.2.2.2, contracts.1]

theorem wire :
    GoApp.backendSchema = NodeApp.backendSchema ∧ GoApp.clientSchema = NodeApp.backendSchema :=
  ⟨rfl, rfl⟩

theorem faults : GoApp.backendFaults = NodeApp.backendFaults := rfl
theorem replies : GoApp.backendResponses = NodeApp.backendResponses := rfl

theorem browserErrors : GoApp.clientResponses = NodeApp.backendResponses :=
  GoApp.connectAgree.symm.trans replies

theorem field (message : String) (tag : Nat) :
    Wire.fieldAt GoApp.clientSchema message tag = Wire.fieldAt NodeApp.backendSchema message tag :=
  congrArg (fun s => Wire.fieldAt s message tag) wire.2

theorem callable {e : Translation.Endpoint} (registered : e ∈ NodeApp.server)
    (fetch : e.clientStream = false) : e ∈ GoApp.browser :=
  GoApp.callable (endpoints.1.symm ▸ registered) fetch

-- Pin a nonempty test case. Silent omission on all three surfaces must fail.
theorem inventory :
    GoApp.server.length = 5 ∧ GoApp.access.length = 20 ∧ GoApp.backendResponses.length = 2 ∧
    GoApp.emittedPaths.length = 1 ∧ GoApp.bindings0.length = 3 ∧
    FlatPipeline.budget (Translation.observed NodeApp.bindings0).stages = 103 := by
  decide +kernel

end Polyglot
#audit_sfcore
