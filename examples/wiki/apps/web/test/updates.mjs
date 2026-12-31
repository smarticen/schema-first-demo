// Rebuild with node apps/web/test/updates.mjs from examples/wiki.
import * as Y from "yjs";
import {writeFileSync} from "node:fs";

const base=new Y.Doc()
const block=new Y.Map()
block.set("id","field-note")
block.set("type","段落")
block.set("text",new Y.Text("月相🌙"))
base.getArray("blocks").push([block])
const bytes=Y.encodeStateAsUpdate(base)
const encode=value=>Buffer.from(value).toString("base64")
function change(edit) {
  const d=new Y.Doc()
  Y.applyUpdate(d,bytes)
  edit(d,d.getArray("blocks").get(0).get("text"))
  return encode(Y.encodeStateAsUpdate(d,Y.encodeStateVector(base)))
}
const data={
  base:encode(bytes),
  left:change((_d,t)=>t.insert(0,"晴天记录")),
  right:change((_d,t)=>t.insert(t.length,"夜晚对照")),
  comment:change(d=>d.getArray("comments").push([{id:"test",author:"Alice",text:"未核实评论",at:1}])),
}
writeFileSync(new URL("../../api/tests/integration/testdata/updates.json",import.meta.url),JSON.stringify(data,null,2)+"\n")
