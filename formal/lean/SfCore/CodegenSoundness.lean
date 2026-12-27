import SfCore.Semantics
import SfCore.Paradigms

/-!
# Codec envelopes and replacement of a single cell kernel

The abstract wrapper decodes a present input, executes the specified kernel
and encodes the port-tagged outputs. Invalid bytes cannot turn into a tick.
The bisimulation compares logical queues after cross-decoding the wire output.
Actual wire formats and target runtimes require separate conformance tests.
-/

namespace SfCore

/-! ## Protobuf Wire Codec & Polyglot Compilation -/

/-- A Protobuf codec between logical messages `M` and wire bytes `Wire` satisfying
    the lossless roundtrip law (`decode (encode m) = some m`). -/
structure ProtoCodec (M Wire : Type) where
  encode    : M → Wire
  decode    : Wire → Option M
  roundtrip : ∀ m, decode (encode m) = some m

/-- Distinguish no input (a tick) from an undecodable input (failure). -/
def ProtoCodec.input {M Wire : Type} (c : ProtoCodec M Wire) :
    Option Wire → Option (Option M)
  | none => some none
  | some bytes => (c.decode bytes).map some

def ProtoCodec.encodeOutputs {M Wire : Type} (c : ProtoCodec M Wire)
    (xs : List (PortId × M)) : List (PortId × Wire) :=
  xs.map fun (p, m) => (p, c.encode m)

def ProtoCodec.decodeOutputs {M Wire : Type} (c : ProtoCodec M Wire) :
    List (PortId × Wire) → Option (List (PortId × M))
  | [] => some []
  | (p, w) :: rest => do
    let m ← c.decode w
    let next ← c.decodeOutputs rest
    return (p, m) :: next

/-- Both directions are required. Senders may choose different valid encodings. -/
def ProtoCodec.Reads {M Wire : Type} (reader writer : ProtoCodec M Wire) : Prop :=
  ∀ m, reader.decode (writer.encode m) = some m

structure ProtoCodec.Compatible {M Wire : Type} (server client : ProtoCodec M Wire) : Prop where
  request : server.Reads client
  reply : client.Reads server

theorem ProtoCodec.compatible_self {M Wire : Type} (c : ProtoCodec M Wire) :
    c.Compatible c := ⟨c.roundtrip, c.roundtrip⟩

theorem ProtoCodec.Reads.input {M Wire : Type} {reader writer : ProtoCodec M Wire}
    (h : reader.Reads writer) (x : Option M) :
    reader.input (x.map writer.encode) = some x := by
  cases x <;> simp [ProtoCodec.input, h _]

theorem ProtoCodec.Reads.outputs {M Wire : Type} {reader writer : ProtoCodec M Wire}
    (h : reader.Reads writer) (xs : List (PortId × M)) :
    reader.decodeOutputs (writer.encodeOutputs xs) = some xs := by
  induction xs with
  | nil => rfl
  | cons pm rest ih =>
    rcases pm with ⟨p, m⟩
    change reader.decodeOutputs ((p, writer.encode m) :: writer.encodeOutputs rest) = _
    simp [decodeOutputs, h m, ih]

theorem ProtoCodec.input_roundtrip {M Wire : Type} (c : ProtoCodec M Wire) (x : Option M) :
    c.input (x.map c.encode) = some x := by
  exact c.compatible_self.request.input x

theorem ProtoCodec.outputs_roundtrip {M Wire : Type} (c : ProtoCodec M Wire)
    (xs : List (PortId × M)) : c.decodeOutputs (c.encodeOutputs xs) = some xs := by
  exact c.compatible_self.reply.outputs xs

/-- The backend supplies a codec. The envelope and its preservation proof
    are constructed here, rather than postulated as fields of the backend. -/
structure LangBackend (M Wire : Type) (lang : TargetLang) where
  codec : ProtoCodec M Wire

def LangBackend.wrapStep {M Wire S : Type} {lang : TargetLang}
    (b : LangBackend M Wire lang) (spec : CellSpec S M) (s : S) (input : Option Wire)
    (s' : S) (out : List (PortId × Wire)) : Prop :=
  ∃ i os, b.codec.input input = some i ∧ spec.step s i s' os ∧ b.codec.encodeOutputs os = out

theorem LangBackend.reject_invalid {M Wire S : Type} {lang : TargetLang}
    (b : LangBackend M Wire lang) (spec : CellSpec S M) (s s' : S)
    (w : Wire) (out : List (PortId × Wire)) (bad : b.codec.decode w = none) :
    ¬b.wrapStep spec s (some w) s' out := by
  rintro ⟨i, _, hi, _⟩
  simp [ProtoCodec.input, bad] at hi

theorem LangBackend.wrap_sound_and_complete {M Wire S : Type} {lang : TargetLang}
    (b : LangBackend M Wire lang) (spec : CellSpec S M) (s : S)
    (input : Option M) (s' : S) (out : List (PortId × M)) :
    b.wrapStep spec s (input.map b.codec.encode) s' (b.codec.encodeOutputs out) ↔
      spec.step s input s' out := by
  constructor
  · rintro ⟨i, os, hi, hs, ho⟩
    rw [b.codec.input_roundtrip] at hi
    have hi' := Option.some.inj hi
    have ho' := congrArg b.codec.decodeOutputs ho
    rw [b.codec.outputs_roundtrip, b.codec.outputs_roundtrip] at ho'
    have eq := Option.some.inj ho'
    subst i os
    exact hs
  · intro hs
    exact ⟨input, out, b.codec.input_roundtrip input, hs, rfl⟩

/-- The caller writes requests, the callee writes replies. The enclosing
    logical channel compares decoded messages, retaining their ports and order. -/
def LangBackend.exchange {M Wire S : Type} {lang : TargetLang}
    (b : LangBackend M Wire lang) (peer : ProtoCodec M Wire)
    (spec : CellSpec S M) (s : S) (input : Option M) (s' : S) (out : List (PortId × M)) : Prop :=
  ∃ wire, b.wrapStep spec s (input.map peer.encode) s' wire ∧ peer.decodeOutputs wire = some out

theorem LangBackend.exchange_iff {M Wire S : Type} {lang : TargetLang}
    (b : LangBackend M Wire lang) (peer : ProtoCodec M Wire)
    (compat : b.codec.Compatible peer) (spec : CellSpec S M)
    (s : S) (input : Option M) (s' : S) (out : List (PortId × M)) :
    b.exchange peer spec s input s' out ↔ spec.step s input s' out := by
  constructor
  · rintro ⟨_, ⟨i, os, hi, hs, rfl⟩, ho⟩
    rw [compat.request.input] at hi
    rw [compat.reply.outputs] at ho
    obtain rfl := Option.some.inj hi
    obtain rfl := Option.some.inj ho
    exact hs
  · intro hs
    exact ⟨_, ⟨input, out, compat.request.input input, hs, rfl⟩, compat.reply.outputs out⟩

/-- Given an `SF-Core` architecture and a per-cell target-language assignment `langOf`,
    build the lowered heterogeneous polyglot architecture (each cell tagged with its
    target language and compiled through its language backend). -/
def compilePolyglot {N : Type} {S : N → Type} {M Wire : Type}
    (arch : Arch N S M)
    (langOf : N → TargetLang)
    (codec : ProtoCodec M Wire)
    (backendOf : ∀ l : TargetLang, LangBackend M Wire l) :
    Arch N S M :=
  { cells := fun n =>
      let orig := arch.cells n
      let b := backendOf (langOf n)
      { init := orig.init
        step := fun s optIn s' outs =>
          b.exchange codec orig s optIn s' outs
        concurrency := orig.concurrency
        deployment := { orig.deployment with lang := langOf n } }
    channels := arch.channels }

private theorem polyglot_cell_step_iff {N : Type} {S : N → Type} {M Wire : Type}
    (arch : Arch N S M)
    (langOf : N → TargetLang)
    (codec : ProtoCodec M Wire)
    (backendOf : ∀ l : TargetLang, LangBackend M Wire l)
    (hcodec : ∀ n : N, (backendOf (langOf n)).codec.Compatible codec)
    (n : N) (s : S n) (optIn : Option M) (s' : S n) (outs : List (PortId × M)) :
    ((compilePolyglot arch langOf codec backendOf).cells n).step s optIn s' outs ↔
    (arch.cells n).step s optIn s' outs := by
  exact (backendOf (langOf n)).exchange_iff codec (hcodec n) (arch.cells n) s optIn s' outs

/-- Convert any `SF-Core` architecture into a labelled transition system (LTS). -/
def archLTS {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    (arch : Arch N S M) : LTS (Config S M) (ObsEvent M) :=
  { init := initConfig arch
    step := Step arch }

private theorem routeOutputs_cast_channels {N : Type} {S : N → Type} {M : Type}
    {a₁ a₂ : Arch N S M} (hchEq : a₁.channels = a₂.channels)
    {src : N} {outs : List (PortId × M)} {bufs bufs' : Nat → List M}
    (hr : RouteOutputs a₁ src outs bufs bufs') :
    RouteOutputs a₂ src outs bufs bufs' := by
  induction hr with
  | nil b => exact .nil b
  | cons hch hsrc hcap _ ih =>
    rw [hchEq] at hch
    exact .cons hch hsrc hcap ih

/-- **Theorem (`polyglot_semantic_preservation`)**:
    At a logical message boundary the abstract compiled system is strongly
    bisimilar to the source when each deployed backend and the peer can read
    each other's messages. Equality of encoders is unnecessary. -/
theorem polyglot_semantic_preservation {N : Type} [DecidableEq N] {S : N → Type} {M Wire : Type}
    (arch : Arch N S M)
    (langOf : N → TargetLang)
    (codec : ProtoCodec M Wire)
    (backendOf : ∀ l : TargetLang, LangBackend M Wire l)
    (hcodec : ∀ n : N, (backendOf (langOf n)).codec.Compatible codec) :
    Bisimilar
      (archLTS arch)
      (archLTS (compilePolyglot arch langOf codec backendOf)) := by
  let poly := compilePolyglot arch langOf codec backendOf
  refine ⟨Eq, ?_, ?_⟩
  · refine ⟨rfl, ?_⟩
    intro c1 c2 ev c1' heq hstep
    subst heq
    refine ⟨c1', ?_, rfl⟩
    cases hstep with
    | extInput hch hsrc hcap => exact Step.extInput hch hsrc hcap
    | extOutput hch hdst hbuf => exact Step.extOutput hch hdst hbuf
    | cellStepMsg hch hdst hbuf hst hroute =>
      have hst' := (polyglot_cell_step_iff arch langOf codec backendOf hcodec _ _ _ _ _).mpr hst
      exact Step.cellStepMsg hch hdst hbuf hst' (routeOutputs_cast_channels (a₁ := arch) (a₂ := poly) rfl hroute)
    | cellStepTick hst hroute =>
      have hst' := (polyglot_cell_step_iff arch langOf codec backendOf hcodec _ _ _ _ _).mpr hst
      exact Step.cellStepTick hst' (routeOutputs_cast_channels (a₁ := arch) (a₂ := poly) rfl hroute)
  · refine ⟨rfl, ?_⟩
    intro c2 c1 ev c2' heq hstep
    subst heq
    refine ⟨c2', ?_, rfl⟩
    cases hstep with
    | extInput hch hsrc hcap => exact Step.extInput hch hsrc hcap
    | extOutput hch hdst hbuf => exact Step.extOutput hch hdst hbuf
    | cellStepMsg hch hdst hbuf hst hroute =>
      have hst' := (polyglot_cell_step_iff arch langOf codec backendOf hcodec _ _ _ _ _).mp hst
      exact Step.cellStepMsg hch hdst hbuf hst' (routeOutputs_cast_channels (a₁ := poly) (a₂ := arch) rfl hroute)
    | cellStepTick hst hroute =>
      have hst' := (polyglot_cell_step_iff arch langOf codec backendOf hcodec _ _ _ _ _).mp hst
      exact Step.cellStepTick hst' (routeOutputs_cast_channels (a₁ := poly) (a₂ := arch) rfl hroute)

/-! ## Vibecoding Business-Kernel Isolation -/

/-- Substitute a transition relation at a single cell. -/
def swapKernel {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    (arch : Arch N S M) (n₀ : N)
    (newStep : S n₀ → Option M → S n₀ → List (PortId × M) → Prop) : Arch N S M :=
  { cells := fun n =>
      if h : n = n₀ then
        { arch.cells n with step := h ▸ newStep }
      else
        arch.cells n
    channels := arch.channels }

/-- **Theorem (`vibecoding_kernel_isolation`)**:
    Replacing a kernel preserves three structural properties in the model.
    Reachable states and messages of other cells may still change.
    1. Every other cell `n ≠ n₀` keeps its exact original specification untouched;
    2. Every bounded ring-buffer channel still satisfies `(cfg.buffers cid).length ≤ cap`
       on ALL reachable executions;
    3. The cross-zone shuffle channel count is strictly invariant. -/
theorem vibecoding_kernel_isolation {N : Type} [DecidableEq N] {S : N → Type} {M : Type}
    (arch : Arch N S M) (n₀ : N)
    (newStep : S n₀ → Option M → S n₀ → List (PortId × M) → Prop) :
    let arch' := swapKernel arch n₀ newStep
    (∀ n, n ≠ n₀ → arch'.cells n = arch.cells n) ∧
    (∀ {cfg' : Config S M} {tr : List (ObsEvent M)} {cid cap : Nat} {ch : Channel N},
      Steps arch' (initConfig arch') tr cfg' →
      arch'.channels[cid]? = some ch →
      ch.backpressure = .boundedRingBuffer cap →
      (cfg'.buffers cid).length ≤ cap) ∧
    (crossZoneChannelCount arch' = crossZoneChannelCount arch) := by
  refine ⟨?_, ?_, ?_⟩
  · intro n hne
    simp [swapKernel, hne]
  · intro cfg' tr cid cap ch hsteps hch hbp
    exact ring_buffer_capacity_safe hsteps hch hbp
  · unfold crossZoneChannelCount
    have hzone : ∀ n : N,
        ((swapKernel arch n₀ newStep).cells n).deployment.zone =
        (arch.cells n).deployment.zone := by
      intro n
      by_cases h : n = n₀
      · subst h; simp [swapKernel]
      · simp [swapKernel, h]
    have hpred :
        Channel.isCrossZone (swapKernel arch n₀ newStep) =
        Channel.isCrossZone arch := by
      funext ch
      cases hsrc : ch.src <;> cases hdst : ch.dst <;>
        simp [Channel.isCrossZone, hsrc, hdst, hzone]
    rw [hpred]
    rfl

end SfCore
