import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import { base64Encode } from "@bufbuild/protobuf/wire";
import {
  block,
  commentAnchor,
  locateComment,
  liveEndpoint,
  observedSnapshot,
  position,
  patchText,
  readComments,
  remoteCarets,
} from "../src/data/collaboration";
import {
  localDraft,
  mergeDraft,
  mayResume,
  Drafts,
  type DraftBuffer,
  mayDiscard,
  outstanding,
} from "../src/data/drafts";
import {
  blockKinds,
  codeIndent,
  joinBlocks,
  pasteLines,
  slashChoices,
  typedShortcut,
  trackSelection,
  localDraftText,
  readBlock,
  replaceSelection,
  type Block,
} from "../src/data/blockEditing";

test("only the exact workspace and document room may extend a same-origin endpoint", () => {
  const spaceId = crypto.randomUUID(),
    id = crypto.randomUUID();
  const room = spaceId + "." + id;
  const url = (room: string, serverPath = "/live") =>
    liveEndpoint("https://wiki.test", spaceId, id, { room, serverPath });
  assert.equal(url(room), "wss://wiki.test/live");
  for (const invalid of [
    room + "?other",
    room + "/extra",
    room + "#part",
    room + "%2fextra",
    id + "." + spaceId,
    spaceId + "." + crypto.randomUUID(),
  ])
    assert.throws(() => url(invalid));
  for (const path of [
    "//other.test",
    "/live?user=x",
    "/live#x",
    "https://other.test",
  ]) {
    assert.throws(() => url(room, path));
  }
});

test("only remote edits to the focused Y.Text preserve its current selection", () => {
  const local = new Y.Doc(),
    remote = new Y.Doc();
  const body = local.getText("body");
  body.insert(0, "甲乙丙丁");
  Y.applyUpdate(remote, Y.encodeStateAsUpdate(local));
  const send = () => Y.applyUpdate(local, Y.encodeStateAsUpdate(remote));
  const tracker = trackSelection(body, () => ({
    start: 1,
    end: 3,
    direction: "backward",
  }));
  remote.getArray("comments").push(["补充"]);
  send();
  assert.equal(tracker.consume(), undefined);
  remote.getText("second").insert(0, "旁注");
  send();
  body.insert(4, "戊");
  assert.equal(tracker.consume(), undefined);
  remote.getText("body").insert(0, "一");
  send();
  remote.getText("body").insert(0, "二");
  send();
  // An insertion exactly after the selection is not part of that selection.
  remote.getText("body").insert(5, "另");
  send();
  const selection = tracker.consume();
  assert.deepEqual(selection, { start: 3, end: 5, direction: "backward" });
  assert.equal(body.toString().slice(selection!.start, selection!.end), "乙丙");
  assert.equal(tracker.consume(), undefined);
  tracker.destroy();
  remote.getText("body").insert(0, "三");
  send();
  assert.equal(tracker.consume(), undefined);
});

test("manual recovery keeps unsynchronized text, task state and private comments", () => {
  const doc = new Y.Doc();
  const task = block("待办", "核实原稿");
  task.set("done", true);
  const blocks = doc.getArray<Block>("blocks");
  blocks.push([block("段落", "交接🌙"), task, block("代码", "一\n  二")]);
  const before = Y.encodeStateAsUpdate(doc);
  const text = localDraftText(
    blocks.toArray().map(readBlock),
    [{ author: "甲", text: "刚在现场确认" }],
    "待复查",
  );
  assert.equal(
    text,
    "交接🌙\n[x] 核实原稿\n一\n  二\n\n评论\n甲 · 刚在现场确认\n\n尚未发送的评论\n待复查",
  );
  assert.deepEqual(Y.encodeStateAsUpdate(doc), before);
});

test("reloading after rejection cannot erase another tab's unsent delete", () => {
  const local = new Uint8Array([10, 20, 30]);
  assert(mayDiscard(local.slice(), local));
  assert(mayDiscard(undefined, local));
  assert(!mayDiscard(local, undefined));
  assert(!mayDiscard(new Uint8Array([10, 20, 31]), local));
  assert(!mayDiscard(new Uint8Array([10, 20, 30, 40]), local));
});

test("delete-only recovery needs no stored copy of the server document", () => {
  const tab = new Y.Doc(),
    server = new Y.Doc(),
    reopened = new Y.Doc();
  tab.getText("body").insert(0, "保留删除");
  Y.applyUpdate(server, Y.encodeStateAsUpdate(tab));
  let pending: Uint8Array | undefined;
  tab.once("update", (bytes) => (pending = bytes));
  tab.getText("body").delete(2, 2);
  server.getText("body").insert(0, "合作");
  const recovered = outstanding(Y.encodeSnapshot(Y.snapshot(server)), pending);
  assert(recovered);
  Y.applyUpdate(reopened, recovered);
  assert.equal(reopened.getText("body").toString(), "");
  // y-protocols Step 2 can reply before the browser sees the server's text.
  Y.applyUpdate(
    server,
    Y.encodeStateAsUpdate(reopened, Y.encodeStateVector(server)),
  );
  Y.applyUpdate(
    reopened,
    Y.encodeStateAsUpdate(server, Y.encodeStateVector(reopened)),
  );
  assert.equal(server.getText("body").toString(), "合作保留");
  assert.equal(reopened.getText("body").toString(), "合作保留");
  assert.equal(
    outstanding(Y.encodeSnapshot(Y.snapshot(server)), pending),
    undefined,
  );
});

test("a multiline paste keeps both ends and undo skips remote edits", () => {
  const doc = new Y.Doc(),
    remote = new Y.Doc();
  const blocks = doc.getArray<Block>("blocks");
  const source = block("标题", "前🌙后");
  blocks.push([source]);
  const undo = new Y.UndoManager(blocks);
  const edit = { blocks, undo };
  const texts = () =>
    blocks.toArray().map((node) => readBlock(node)?.text.toString());
  const caret = pasteLines(edit, source, 1, 3, ["甲", "乙", "丙"]);
  assert.deepEqual(texts(), ["前甲", "乙", "丙后"]);
  assert.equal(caret?.position, 1);
  assert.equal(caret?.id, readBlock(blocks.get(2))?.id);
  assert.equal(readBlock(blocks.get(1))?.kind, "段落");
  Y.applyUpdate(remote, Y.encodeStateAsUpdate(doc));
  readBlock(remote.getArray<Block>("blocks").get(0))!.text.insert(0, "协作");
  Y.applyUpdate(doc, Y.encodeStateAsUpdate(remote), remote);
  undo.undo();
  assert.deepEqual(texts(), ["协作前🌙后"]);
  undo.redo();
  assert.deepEqual(texts(), ["协作前甲", "乙", "丙后"]);
  assert.equal(joinBlocks(edit, 1)?.position, 4);
  assert.deepEqual(texts(), ["协作前甲乙", "丙后"]);
  undo.undo();
  assert.deepEqual(texts(), ["协作前甲", "乙", "丙后"]);
});

test("a multi-block edit never removes a collaborator's intervening block", () => {
  const doc = new Y.Doc();
  const blocks = doc.getArray<Block>("blocks");
  const original = [block("段落", "甲"), block("段落", "乙")];
  blocks.push(original);
  blocks.insert(1, [block("段落", "中间")]);
  const undo = new Y.UndoManager(blocks);
  const edit = { blocks, undo };
  assert.equal(replaceSelection(edit, original, []), undefined);
  assert.equal(readBlock(blocks.get(1))?.text.toString(), "中间");
  replaceSelection(edit, blocks.toArray(), []);
  assert.equal(blocks.length, 1);
  assert.equal(readBlock(blocks.get(0))?.text.length, 0);
  undo.undo();
  assert.equal(blocks.length, 3);
});

test("slash search and code indentation preserve literal text and selection boundaries", () => {
  assert.deepEqual(slashChoices("/"), blockKinds);
  assert.deepEqual(slashChoices("/todo"), ["待办"]);
  assert.deepEqual(slashChoices("/提示框"), ["提示"]);
  assert.deepEqual(slashChoices("/CODE"), ["代码"]);
  assert.deepEqual(slashChoices("/usr/bin"), []);
  assert.deepEqual(slashChoices("A/标题"), []);
  assert.equal(typedShortcut("# ", " "), "标题");
  assert.equal(typedShortcut("[] ", " "), "待办");
  assert.equal(typedShortcut("- ", null), undefined);
  assert.equal(typedShortcut("不是标题# ", " "), undefined);
  assert.deepEqual(codeIndent("甲乙", 1, 1, false), {
    value: "甲  乙",
    start: 3,
    end: 3,
  });
  const indented = codeIndent("甲\n乙\n丙", 0, 4, false);
  assert.deepEqual(indented, { value: "  甲\n  乙\n丙", start: 2, end: 8 });
  assert.deepEqual(codeIndent(indented!.value, 2, 8, true), {
    value: "甲\n乙\n丙",
    start: 0,
    end: 4,
  });
  assert.equal(codeIndent("无缩进", 0, 0, true), undefined);
});

test("comments resolve only the current surviving selection across peers and reload", () => {
  const a = new Y.Doc(),
    b = new Y.Doc();
  const source = block("段落", "核实雨量读数日期");
  a.getArray<Block>("blocks").push([source]);
  const row = readBlock(source)!;
  const anchor = commentAnchor(row.id, row.text, 2, 6);
  const note = {
    id: "annotation",
    author: "记录员",
    text: "已核实",
    at: 10,
    anchor,
  };
  a.getArray("comments").push([note]);
  assert(!JSON.stringify(note).includes("雨量读数"));
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  const entry = readBlock(b.getArray<Block>("blocks").get(0))!;
  entry.text.insert(2, "最新");
  entry.text.insert(8, "的");
  const saved = readComments(b.getArray("comments"))[0]!;
  assert.deepEqual(saved, note);
  assert.deepEqual(locateComment(b, entry.text, saved.anchor!), {
    start: 4,
    end: 8,
  });
  Y.applyUpdate(a, Y.encodeStateAsUpdate(b));
  assert.deepEqual(locateComment(a, row.text, anchor), { start: 4, end: 8 });
  row.text.delete(4, 4);
  assert.equal(locateComment(a, row.text, anchor), undefined);
  const replacement = block("段落", "替换后的内容");
  replacement.set("id", row.id);
  a.getArray<Block>("blocks").delete(0);
  a.getArray<Block>("blocks").push([replacement]);
  const fresh = readBlock(replacement)!;
  assert.equal(locateComment(a, fresh.text, anchor), undefined);
  assert.equal(
    locateComment(a, fresh.text, { ...anchor, end: "!" }),
    undefined,
  );
  assert.deepEqual(
    locateComment(a, fresh.text, commentAnchor(row.id, fresh.text, 0, 0)),
    { start: 0, end: 0 },
  );
});

test("comments survive a Yjs checkpoint and malformed rows stay out of the UI", () => {
  const author = new Y.Doc();
  const first = { id: "a", author: "余桐", text: "核实一下", at: 1 };
  const second = { ...first, id: "b", text: "已核实", at: Date.now() };
  author
    .getArray("comments")
    .push([
      first,
      null,
      { ...first, text: "重复" },
      { ...second, author: {} },
      { ...second, at: 1e20 },
      second,
    ]);
  const reader = new Y.Doc();
  Y.applyUpdate(reader, Y.encodeStateAsUpdate(author));
  assert.deepEqual(readComments(reader.getArray("comments")), [first, second]);
  assert.equal(reader.getArray("blocks").length, 0);
});

test("a successful sync or matching state vector cannot acknowledge a lost delete", () => {
  const alice = new Y.Doc(),
    server = new Y.Doc();
  const text = alice.getText("hello");
  text.insert(0, "会议纪要");
  Y.applyUpdate(server, Y.encodeStateAsUpdate(alice));
  const changes: Uint8Array[] = [];
  alice.on("update", (bytes) => changes.push(bytes));
  text.delete(0, 2);
  const delta = Y.mergeUpdates(changes);
  assert.deepEqual(Y.encodeStateVector(server), Y.encodeStateVector(alice));
  assert.deepEqual(
    outstanding(Y.encodeSnapshot(Y.snapshot(server)), delta),
    delta,
  );
  Y.applyUpdate(server, delta);
  assert.equal(
    outstanding(Y.encodeSnapshot(Y.snapshot(server)), delta),
    undefined,
  );
  assert.equal(server.getText("hello").toString(), "纪要");
});
test("relative cursors survive concurrent edits and non-BMP replacements", () => {
  const a = new Y.Doc(),
    b = new Y.Doc();
  const text = a.getText("article");
  text.insert(0, "a🌙b");
  const rel = base64Encode(
    Y.encodeRelativePosition(Y.createRelativePositionFromTypeIndex(text, 3)),
  );
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  b.getText("article").insert(0, "开头");
  patchText(a, text, "a🌟b");
  Y.applyUpdate(a, Y.encodeStateAsUpdate(b));
  assert.equal(text.toString(), "开头a🌟b");
  assert.equal(position(a, text, rel), 5);
  assert.equal(position(a, a.getText("other"), rel), null);
});
test("a multi-tab local update remains pending until the whole update was stored", () => {
  const d = new Y.Doc(),
    changes: Uint8Array[] = [];
  d.on("update", (u) => changes.push(u));
  d.getText("doc").insert(0, "A");
  const prior = Y.encodeSnapshot(Y.snapshot(d));
  d.getText("doc").insert(1, "B");
  const both = Y.mergeUpdates(changes);
  assert(outstanding(prior, both));
  assert(!outstanding(Y.encodeSnapshot(Y.snapshot(d)), both));
});

test("final save captures the local delete set and rejects an unobserved change", () => {
  const local = new Y.Doc();
  const remote = new Y.Doc();
  local.getText("title").insert(0, "半句话");
  Y.applyUpdate(remote, Y.encodeStateAsUpdate(local));
  const before = Y.encodeSnapshot(Y.snapshot(remote));
  const captured = observedSnapshot(local, before);
  assert(captured);
  local.getText("title").delete(0, 1);
  assert.deepEqual(Y.encodeStateVector(local), Y.encodeStateVector(remote));
  assert.equal(observedSnapshot(local, before), undefined);
  assert(Y.equalSnapshots(Y.decodeSnapshot(captured), Y.snapshot(remote)));
  Y.applyUpdate(remote, Y.encodeStateAsUpdate(local));
  assert(observedSnapshot(local, Y.encodeSnapshot(Y.snapshot(remote))));
  remote.getText("title").insert(0, "新");
  assert.equal(
    observedSnapshot(local, Y.encodeSnapshot(Y.snapshot(remote))),
    undefined,
  );
});

test("only the same known personal grant may replay local bytes automatically", () => {
  const d = new Y.Doc();
  const updates: Uint8Array[] = [];
  d.on("update", (u) => updates.push(u));
  d.getText("a").insert(0, "旧记录");
  d.getText("a").delete(0, 1);
  const old = localDraft(updates[0]!)!;
  assert(!mayResume(old, ""));
  assert(!mayResume(old, "new"));
  const same = { grant: "old", bytes: updates[0]! };
  assert(mayResume(same, "old"));
  assert(!mayResume(same, "new"));
  const mixed = mergeDraft(same, { grant: "new", bytes: updates[1]! });
  assert(!mayResume(mixed, "new"));
  const peer = new Y.Doc();
  Y.applyUpdate(peer, mixed.bytes);
  assert.equal(peer.getText("a").toString(), "记录");
});
test("a fresh reader cannot auto-apply the held delta even without IndexedDB", async () => {
  const kept: DraftBuffer = {};
  const saved = Y.encodeSnapshot(Y.snapshot(new Y.Doc()));
  const d = new Y.Doc();
  d.getText("a").insert(0, "留在设备");
  const delta = Y.encodeStateAsUpdate(d);
  const writer = new Drafts("room", kept);
  writer.add(delta, "old");
  const next = new Drafts("room", kept);
  assert(!next.dirty);
  assert(next.retained);
  const held = await next.recover(saved);
  assert(held && !mayResume(held, "new"));
  next.hold(held);
  assert.deepEqual(next.approve("new"), delta);
  next.confirm(Y.encodeSnapshot(Y.snapshot(d)));
  assert(!kept.value);
});

test("光标仅投影同一共享文本的其他成员，跟随远端位移", () => {
  const doc = new Y.Doc(),
    text = doc.getText("body");
  text.insert(0, "甲乙");
  const point = {
    client: "2",
    author: "访客",
    focus: "r",
    cursor: commentAnchor("r", text, 1, 1).start,
  };
  const self = { ...point, client: "1" };
  const carets = remoteCarets([point, self, { ...point, cursor: "!" }], self);
  text.insert(0, "🌙");
  assert.deepEqual(carets({ id: "r", text }), [
    { client: "2", author: "访客", offset: 3 },
  ]);
  assert.deepEqual(carets({ id: "r", text: doc.getText("other") }), []);
  assert.deepEqual(carets({ id: "other", text }), []);
});
