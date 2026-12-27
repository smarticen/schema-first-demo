import SfCore.Certificate

/-!
# Observable request traces for a local pipeline

The oracle is a list of independently supplied cases. A log records entry to a
kernel (not admission to its queue), an explicit kernel failure and the receipt
observed by the caller. A cancellation can leave a queued item pending physical
removal. No timestamps, buffer availability or hidden side effects are inferred.
-/
namespace SfCore.Trace

inductive Outcome where
  | ok | failed | rejected | cancelled | invalid
  deriving DecidableEq, Repr

/-- Stage indices are zero-based. Only a successful reply carries a nontrivial
    value. The other outcomes use zero as the canonical sentinel. -/
inductive Event where
  | enter (id stage value : Nat)
  | fail (id stage : Nat)
  | reply (id : Nat) (outcome : Outcome) (value : Nat)
  deriving DecidableEq, Repr

def Event.id : Event → Nat
  | .enter id .. | .fail id .. | .reply id .. => id

def Event.stage? : Event → Option Nat
  | .enter _ i _ => some i
  | _ => none

def Event.input? : Event → Option Nat
  | .enter _ _ v => some v
  | _ => none

def Event.receipt? : Event → Option (Outcome × Nat)
  | .reply _ result v => some (result, v)
  | _ => none

/-- Expected inputs of the invoked kernels, followed by the returned value
    only on success. Failures include the input of the failing kernel.
    Rejected calls have no visits. Cancellation or validation failure can stop
    a trace at the entry or after a specified prefix of kernel invocations. -/
structure Case where
  id : Nat
  values : List Nat
  outcome : Outcome
  deriving DecidableEq, Repr

def Case.inputs (c : Case) : List Nat :=
  if c.outcome = .ok then c.values.dropLast else c.values

def Case.result (c : Case) : Nat :=
  if c.outcome = .ok then c.values.getLast?.getD 0 else 0

abbrev Case.Fits (c : Case) (p : FlatPipeline) : Prop :=
  c.inputs.length ≤ p.stages.length ∧
  (c.outcome = .ok → c.values.length = p.stages.length + 1) ∧
  (c.outcome = .failed → 0 < c.inputs.length) ∧
  (c.outcome = .rejected → c.inputs = [])

def Case.visits (c : Case) : List Event :=
  c.inputs.zipIdx.map fun x => .enter c.id x.2 x.1

def Case.expected (c : Case) : List Event :=
  c.visits ++ (if c.outcome = .failed then [.fail c.id (c.inputs.length-1)] else []) ++
    [.reply c.id c.outcome c.result]

/-- Preserve the order of events within a request. Concurrent requests need
    not be scheduled in the same order by two language backends. -/
def project (id : Nat) (events : List Event) : List Event :=
  events.filter (·.id == id)

/-- Intended for finite conformance runs over an independently checked chain.
    The entire predicate reduces in the kernel on concrete lists. -/
def check (p : FlatPipeline) (cases : List Case) (events : List Event) : Bool :=
  let ids := cases.map Case.id
  decide (cases ≠ []) && decide ids.Nodup &&
  events.all (fun e => ids.contains e.id) &&
  cases.all (fun c => decide (c.Fits p) && decide (project c.id events = c.expected))

structure Valid (p : FlatPipeline) (cases : List Case) (events : List Event) : Prop where
  chain : p.Safe
  nonempty : cases ≠ []
  unique : (cases.map Case.id).Nodup
  known : ∀ e ∈ events, e.id ∈ cases.map Case.id
  fits : ∀ c ∈ cases, c.Fits p
  matched : ∀ c ∈ cases, project c.id events = c.expected

theorem sound (p : FlatPipeline) (cases : List Case) (events : List Event)
    (hp : p.Safe) (ok : check p cases events = true) : Valid p cases events := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true, List.contains_iff_mem] at ok
  obtain ⟨⟨⟨present, unique⟩, known⟩, rows⟩ := ok
  exact ⟨hp, present, unique, known, fun c m => (rows c m).1, fun c m => (rows c m).2⟩

variable {p : FlatPipeline} {cases : List Case} {events other : List Event} {c : Case}

theorem Valid.checked (h : Valid p cases events) : check p cases events = true := by
  simp only [check, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true, List.contains_iff_mem]
  exact ⟨⟨⟨h.nonempty, h.unique⟩, h.known⟩, fun c m => ⟨h.fits c m, h.matched c m⟩⟩

/-- No missing, repeated or out-of-order stage in the observed prefix. -/
theorem Valid.stages (h : Valid p cases events) (hc : c ∈ cases) :
    (project c.id events).filterMap Event.stage? = List.range c.inputs.length := by
  rw [h.matched c hc, Case.expected]
  have visits : c.visits.filterMap Event.stage? = List.range c.inputs.length := by
    rw [Case.visits, List.filterMap_map, List.range_eq_range']
    change List.filterMap (some ∘ Prod.snd) _ = _
    rw [List.filterMap_eq_map, List.zipIdx_map_snd]
  split <;> simp [visits, Event.stage?]

theorem Valid.success (h : Valid p cases events) (hc : c ∈ cases) (ok : c.outcome = .ok) :
    (project c.id events).filterMap Event.stage? = List.range p.stages.length := by
  rw [h.stages hc]
  simp [Case.inputs, ok, (h.fits c hc).2.1 ok]

theorem Valid.inputs (h : Valid p cases events) (hc : c ∈ cases) :
    (project c.id events).filterMap Event.input? = c.inputs := by
  rw [h.matched c hc, Case.expected]
  have visits : c.visits.filterMap Event.input? = c.inputs := by
    rw [Case.visits, List.filterMap_map]
    change List.filterMap (some ∘ Prod.fst) _ = _
    rw [List.filterMap_eq_map, List.zipIdx_map_fst]
  split <;> simp [visits, Event.input?]

/-- No admitted or rejected case can be absent or have multiple receipts. -/
theorem Valid.receipts (h : Valid p cases events) (hc : c ∈ cases) :
    (project c.id events).filterMap Event.receipt? = [(c.outcome, c.result)] := by
  rw [h.matched c hc, Case.expected]
  have visits : c.visits.filterMap Event.receipt? = [] := by
    simp [Case.visits, List.filterMap_eq_nil_iff, Event.receipt?]
  simp only [List.filterMap_append, visits, List.nil_append]
  split <;> rfl

/-- Locate a marker by excluding it from both sides of an expected slot. -/
private theorem locate {pre post before after : List Event} {x y : Event}
    (eq : pre ++ x :: post = before ++ y :: after) (left : x ∉ before) (right : x ∉ after) :
    x = y ∧ post = after := by
  rcases List.append_eq_append_iff.mp eq with ⟨rest, h, split⟩ | ⟨rest, _, split⟩
  · cases rest with
    | nil => exact List.cons.inj split
    | cons head rest =>
      have headEq := (List.cons.inj split).1
      exact False.elim (left (by rw [h, headEq]; simp))
  · cases rest with
    | nil => exact List.cons.inj split.symm
    | cons head rest =>
      exact False.elim (right (by rw [(List.cons.inj split).2]; simp))

/-- Even a cancelled caller must never observe another visit after its reply. -/
theorem Valid.reply_last (h : Valid p cases events) (hc : c ∈ cases)
    {pre post : List Event} {result : Outcome} {value : Nat}
    (atReply : project c.id events = pre ++ .reply c.id result value :: post) :
    result = c.outcome ∧ value = c.result ∧ post = [] := by
  have eq := atReply.symm.trans (h.matched c hc)
  unfold Case.expected at eq
  obtain ⟨same, last⟩ := locate eq (by split <;> simp [Case.visits]) (by simp)
  simpa [and_assoc] using And.intro same last

/-- A failure at i is immediately followed by its failure receipt in this
    request's projection. Other requests may continue independently. -/
theorem Valid.failure_last (h : Valid p cases events) (hc : c ∈ cases)
    {pre post : List Event} {i : Nat}
    (atFail : project c.id events = pre ++ .fail c.id i :: post) :
    c.outcome = .failed ∧ i + 1 = c.inputs.length ∧ post = [.reply c.id .failed 0] := by
  have eq := atFail.symm.trans (h.matched c hc)
  have bad : c.outcome = .failed := by
    apply Decidable.byContradiction
    intro ok
    have mem : Event.fail c.id i ∈ c.expected := by rw [← eq]; simp
    simp [Case.expected, ok, Case.visits] at mem
  simp only [Case.expected, bad, ite_true, List.append_assoc, List.cons_append, List.nil_append] at eq
  obtain ⟨same, last⟩ := locate eq (by simp [Case.visits]) (by simp)
  have pos := (h.fits c hc).2.2.1 bad
  have ix := (Event.fail.inj same).2
  exact ⟨bad, by omega, by simpa [Case.result, bad] using last⟩

theorem Valid.no_repeat (h : Valid p cases events) (hc : c ∈ cases) :
    ((project c.id events).filterMap Event.stage?).Nodup := by
  rw [h.stages hc]
  exact List.nodup_range

theorem Valid.rejected (h : Valid p cases events) (hc : c ∈ cases) (rej : c.outcome = .rejected) :
    project c.id events = [.reply c.id .rejected 0] := by
  rw [h.matched c hc]
  simp [Case.expected, Case.visits, (h.fits c hc).2.2.2 rej, Case.result, rej]

/-- Comparison includes every ID, even one absent from the case list. -/
theorem Valid.agree (a : Valid p cases events) (b : Valid p cases other) (id : Nat) :
    project id events = project id other := by
  by_cases mem : id ∈ cases.map Case.id
  · obtain ⟨c, hc, rfl⟩ := List.mem_map.mp mem
    exact (a.matched c hc).trans (b.matched c hc).symm
  · have absent {log : List Event} (h : Valid p cases log) : project id log = [] := by
      apply List.filter_eq_nil_iff.mpr
      intro e he hit
      exact mem ((beq_iff_eq.mp hit) ▸ h.known e he)
    rw [absent a, absent b]

variable {xs ys : List Event} {old new : Event}

/-- Reassigning any single event to a different ID must be detected, even
    if that ID belongs to another legitimate request. -/
theorem Valid.reject_retag (h : Valid p cases (xs ++ old :: ys)) (hne : old.id ≠ new.id) :
    check p cases (xs ++ new :: ys) = false := by
  cases result : check p cases (xs ++ new :: ys) with
  | false => rfl
  | true =>
    have diff := congrArg List.length (h.agree (sound _ _ _ h.chain result) old.id)
    simp [project, Ne.symm hne] at diff

/-- Neither deleting an event nor replacing it can preserve a valid trace. -/
theorem Valid.reject_missing (h : Valid p cases (xs ++ old :: ys)) :
    check p cases (xs ++ ys) = false := by
  cases result : check p cases (xs ++ ys) with
  | false => rfl
  | true =>
    have diff := congrArg List.length (h.agree (sound _ _ _ h.chain result) old.id)
    simp [project] at diff

theorem Valid.reject_change (h : Valid p cases (xs ++ old :: ys)) (hne : old ≠ new) :
    check p cases (xs ++ new :: ys) = false := by
  by_cases same : old.id = new.id
  · cases result : check p cases (xs ++ new :: ys) with
    | false => rfl
    | true =>
      have diff := h.agree (sound _ _ _ h.chain result) old.id
      simp [project, same, hne] at diff
  · exact h.reject_retag same

end SfCore.Trace
