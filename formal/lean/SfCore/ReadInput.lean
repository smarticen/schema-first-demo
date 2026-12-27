import SfCore.ProtoModel
import SfCore.Partition
import SfCore.ReadOptions
import SfCore.ReadGo
import SfCore.ReadTS

/-!
# Independent file and observation audit

The application theorems use only transparent definitions and kernel
reduction. This additional executable check binds the literal wire fields
to the exact input, and the certified observations to the unprojected
probe output. It does not construct proofs or invoke the Go reader.
-/
namespace SfCore.ReadInput
open Protobuf

private abbrev Check := Except String

private def expect (p : Bool) (why : String) : Check Unit := do
  unless p do throw s!"binary evidence mismatch: {why}"

private def need {α : Type} (x : Option α) (name : String) : Except String α :=
  match x with
  | some v => pure v
  | none => throw s!"malformed Protobuf input: {name}"

-- Offset scanning is only a proposal. Partition.check reassembles the
-- original bytes and decodes every proposed field before selection.
private def number (b : ByteArray) (start : Nat) : Check (Nat × Nat) := do
  let mut n := 0
  for i in [:10] do
    let off := start+i
    if h : off < b.size then
      let byte := b[off].toNat
      n := n + ((byte % 128) <<< (7*i))
      if byte < 128 then
        expect (n < 18446744073709551616) "varint overflow"
        return (n,off+1)
    else throw "truncated varint"
  throw "unterminated varint"

private def scan (b : ByteArray) : Check (List Partition.Row) := do
  let mut acc := []
  let mut pos := 0
  for _ in [:b.size] do
    if pos == b.size then break
    let (key, body) ← number b pos
    let kind := key % 8
    let tag := key / 8
    expect (0 < tag && tag < 536870912) "field number"
    let (payload,stop) ← match kind with
      | 0 => do pure (body,(← number b body).2)
      | 1 => pure (body,body+8)
      | 2 => do
        let (len,first) ← number b body
        pure (first,first+len)
      | 5 => pure (body,body+4)
      | _ => throw s!"unsupported descriptor wire type {kind} at byte {pos} of {b.size}"
    expect (stop ≤ b.size) "truncated field"
    acc := Partition.Cut.mk (b.extract pos stop).toList (b.extract payload stop).toList :: acc
    pos := stop
  expect (pos == b.size) "trailing bytes"
  need (Partition.check b.toList acc.reverse) "field partition"

private def body (r : Partition.Row) : Check ByteArray := do
  let .block _ _ := r.field | throw "expected a length-delimited field"
  return ⟨r.payload.toArray⟩

private def commentFields (b : ByteArray) : Check (List Bytes) := do
  let mut acc := []
  for entry in ← scan b do
    if entry.field.tag != 1 then continue
    let .block _ loc := entry.field | throw "invalid source location"
    let fields ← need loc.fields "location fields"
    if !fields.any (·.tag == 3) then continue
    let (path, _) ← need (location fields) "enum location"
    if let [5,_,2,_] := path then acc := entry.raw :: acc
  return acc.reverse

private def scanFile (b : ByteArray) (roots keep : List String)
    (complete : Bool) : Check (String × FileBlock) := do
  let fields ← scan b
  let [id] := fields.filter (·.field.tag == 1) | throw "missing or duplicate file name"
  let name ← need (String.fromUTF8? (← body id)) "file name"
  let owned := roots.contains name
  let selected := Partition.select fields fun f =>
    if complete then f.tag != 9 else
      [1,2,3,6,7,10,12,14,15].contains f.tag || (owned && f.tag == 8) ||
        ((owned || keep.contains name) && (f.tag == 4 || f.tag == 5))
  let mut comments := []
  if owned && complete then
    for r in fields do
      if r.field.tag == 9 then comments := comments ++ (← commentFields (← body r))
  return (name, ⟨selected, comments⟩)

def readImage (b : ByteArray) (roots : List String) : Check Image := do
  (← scan b).mapM fun field => do
    expect (field.field.tag == 1) "unexpected FileDescriptorSet field"
    return (← scanFile (← body field) roots [] true).2

/-- First check an independent offset scan, then require exact equality
    with the full byte sequence used in the kernel. Return only this
    checked view to the readers of observed services and descriptors. -/
def source (b reference : ByteArray) (snapshot : Bytes) (roots : List String) (allInputs : Bool)
    (g : Translation.Graph) (c : Translation.Catalog) (ms : List Translation.Method)
    (schema : Wire.Schema) : Check Image := do
  let observed ← readImage b roots
  let dense ← need (files observed roots) "complete descriptor set"
  if allInputs then expect (dense.all File.input) "incomplete all-descriptor input list"
  let spec ← (← scan reference).mapM fun field => do
    expect (field.field.tag == 1) "reference file"
    let data ← body field
    let name := (← scanFile data [] [] false).1
    let block := (← scanFile data [] [name] false).2
    need (block.decode []) "reference declarations"
  ReadOptions.check dense spec
  expect (decide (Bytes.pack 24 b.toList = snapshot)) "original FileDescriptorSet differs from rawInput"
  let direct ← need (originalFiles snapshot roots) "direct descriptor read"
  -- SourceCodeInfo was reduced to the enum locations by each reader
  -- independently. All other file fields must survive unchanged.
  let plain := direct.map fun f => {f with fields := f.fields.filter (·.tag != 9)}
  expect (decide (dense = plain)) "offset scanner and direct decode disagree"
  let actual ← need (schemaOf dense g c ms) "complete wire closure"
  expect (decide (actual = schema)) "import selection changes the wire schema"
  return observed

def payload (data : String) : Check ByteArray := ReadWire.payload data

private def selectedFiles (raw : List (String × String)) (ts : Bool) (roots keep : List String) :
    Check Image := do
  let mut found : List (String × FileBlock) := []
  for (symbol, encoded) in raw do
    let (name,block) ← scanFile (← payload encoded) roots keep false
    -- The Go import registry and the local file registry can describe
    -- the same vendored DTO. Require both original views to agree.
    if ts || symbol.endsWith ".proto" then expect (name == symbol) s!"descriptor key {symbol}"
    if let some previous := found.lookup name then
      expect (!ts && decide (previous = block)) s!"conflicting descriptor {name}"
    else found := (name,block) :: found
  for path in roots ++ keep do
    expect (found.any (·.1 == path)) s!"missing reflected file {path}"
  return found.map Prod.snd

private def declarations (source : File) (catalog : Translation.Catalog) (ts : Bool) :
    Check (List Bytes) := do
  let mut rows := []
  for b in ← need (source.fields.blobs 6) "service declaration" do
    let svc ← need b.fields "service fields"
    let key := qualify source.packageName (← need (svc.str 1) "service name")
    let some site := catalog.sites.find? (·.name == key)
      | throw s!"unknown owned service {key}"
    -- Buf excludes internal service descriptors from web output.
    if !(ts && site.hidden) then rows := b :: rows
  return rows.reverse

/-- Compare live descriptor *payloads*, including uninterpreted
    annotations. Managed language-specific file settings can change.
    No semantic information from either reader is used to fill a gap. -/
private def ownedFile (source actual : File) (catalog : Translation.Catalog) (ts : Bool) :
    Check Unit := do
  let file := source.name
  let a := actual.fields
  let s := source.fields
  expect (source.packageName == actual.packageName) s!"package in {file}"
  for tag in [4,5] do
    let left ← need (s.blobs tag) "source declarations"
    let right ← need (a.blobs tag) "reflected declarations"
    expect (decide (left = right)) s!"message/enum or option bytes in {file} (field {tag})"
  let sourceOptions ← need (s.child 8) "source file options"
  let options ← need (a.child 8) "reflected file options"
  expect (decide (sourceOptions.many 51003 = options.many 51003)) s!"file_arch in {file}"
  let wanted ← declarations source catalog ts
  let actualServices ← need (a.blobs 6) "observed service rows"
  expect (decide (wanted = actualServices)) s!"service/method or option bytes in {file}"

/-- Core message shapes are rederived from the compiled reflection
    bytes. Registration information comes independently from a probe. -/
def reflection (raw : List (String × String)) (ts : Bool)
    (input : Image) (roots : List String) (g : Translation.Graph) (c : Translation.Catalog)
    (ms : List Translation.Method) (schema : Wire.Schema) : Check Unit := do
  let image ← selectedFiles raw ts roots (schema.files.map Prod.fst)
  let generated ← need (files image roots) "observed descriptor blocks"
  let originals ← need (files input roots) "source file blocks"
  for f in originals do
    if !f.input then continue
    let some got := generated.find? (·.name == f.name)
      | throw s!"compiled descriptor missing {f.name}"
    ownedFile f got c ts
  let live ← need (schemaOf generated g c ms) "reflected wire schema"
  expect (decide (live = schema)) "reflected fields or imported types"

end SfCore.ReadInput
