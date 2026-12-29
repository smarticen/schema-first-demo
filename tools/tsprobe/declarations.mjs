// Compare both the public types and the runtime exports to protoc-gen-es.
// A wrong messageDesc() index leaves the file descriptor and typings intact.
// Emit both sides with an identical virtual filename and without comments.
import { readFileSync } from "node:fs";
import { fromBinary } from "@bufbuild/protobuf";
import { CodeGeneratorResponseSchema } from "@bufbuild/protobuf/wkt";
import { API } from "typescript/sync";

const { file } = fromBinary(CodeGeneratorResponseSchema, readFileSync(0));
const api = new API({ runExternalCode: false });
try {
  for (const { name, content } of file) {
    const fileName = process.argv[1] === "sdk" ? name : "src/gen/" + name;
    const source = readFileSync(fileName, "utf8");
    const options = { fileName, reportDiagnostics: true, compilerOptions: { removeComments: true } };
    function emit(text, types) {
      const result = types ? api.transpileDeclaration(text, options) : api.transpileModule(text, options);
      const error = result.diagnostics?.[0];
      if (error) throw new Error(fileName + " TS" + error.code + ": " + error.text);
      // CompareFile already verified the decoded descriptor. Protobuf
      // extension ordering can change during a Go/ES round trip.
      return types ? result.outputText : result.outputText.replace(
        /\bfileDesc\(["'][A-Za-z0-9+/]+=*["']/, 'fileDesc(""',
      );
    }
    for (const types of [true, false]) {
      const want = emit(content, types);
      const got = emit(source, types);
      if (want === got) continue;
      const lines = got.split("\n");
      const expected = want.split("\n");
      const i = expected.findIndex((s, n) => s !== lines[n]);
      const hint = i < 0 ? "unexpected export" : "expected " + expected[i].trim().slice(0, 160);
      const what = types ? "public type declaration" : "runtime binding";
      throw new Error(fileName + ": " + what + " changed, " + hint);
    }
  }
} finally {
  api.close();
}
