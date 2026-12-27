import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";
import { create, equals, fromBinary, isFieldSet, toBinary } from "@bufbuild/protobuf";
import { BinaryReader, BinaryWriter, WireType } from "@bufbuild/protobuf/wire";
import { Colour, FrameSchema, PacketSchema } from "./.build/src/gen/wire/v1/wire_pb.js";

const bytes = (...values) => Uint8Array.from(values);
const low = -(1n << 63n);
const high = (1n << 63n) - 1n;
function packet(sender) {
  return create(PacketSchema, {
    sender,
    frames: [
      {},
      { revision: 0, content: { case: "blob", value: bytes() } },
      {
        revision: 7, content: { case: "title", value: "汉字🚀e\u0301\0" },
        low, high, unsigned: (1n << 64n) - 1n,
        signedLow: -(2 ** 31), unsignedHigh: 2 ** 32 - 1, colour: 123456,
        entries: {
          a: { tags: { x: bytes(1) } },
          雪: { tags: { empty: bytes(), bin: bytes(0, 128, 255) } },
        },
        raw: bytes(255, 0, 128), samples: [low, -1n, 0n, high],
      },
      { content: { case: "delta", value: 0n }, colour: Colour.BLUE },
    ],
  });
}

function receive(file, sender, observation) {
  const p = fromBinary(PacketSchema, readFileSync(file));
  assert.ok(equals(PacketSchema, p, packet(sender)), file + ": unexpected packet");
  assert.equal(p.$unknown?.length, 1);
  const [u] = p.$unknown;
  assert.equal(u.no, 500);
  assert.equal(u.wireType, WireType.Varint);
  const reader = new BinaryReader(u.data);
  const value = reader.uint64();
  assert.equal(value, 300n);
  assert.equal(reader.pos, reader.len);

  const utf8 = new TextEncoder();
  const row = [...utf8.encode(p.sender)];
  for (const f of p.frames) {
    const tag = f.content.case ? FrameSchema.field[f.content.case].number : 0;
    row.push(Number(isFieldSet(f, FrameSchema.field.revision)), f.revision ?? 0, tag);
  }
  const f = p.frames[2];
  row.push(f.low, f.high, f.unsigned, f.signedLow, f.unsignedHigh, f.colour, u.no, value,
    ...utf8.encode(f.content.value), ...f.entries.雪.tags.bin, ...f.raw, ...f.samples);
  writeFileSync(observation, row.join(","));
  return p;
}

switch (process.argv[2]) {
  case "exchange": {
    assert.ok(equals(PacketSchema, fromBinary(PacketSchema, bytes()), create(PacketSchema)));
    for (const b of [[0], [10, 2, 8], [10, 2, 8, 128], [18, 1, 255], [31]]) {
      assert.throws(() => fromBinary(PacketSchema, bytes(...b)), "accepted malformed wire " + b);
    }
    receive("expanded.bin", "go", "esExpanded");
    writeFileSync("go.echo", toBinary(PacketSchema, receive("go.bin", "go", "esRead")));
    const p = packet("es");
    p.$unknown = [{ no: 500, wireType: WireType.Varint, data: new BinaryWriter().uint32(300).finish() }];
    writeFileSync("es.bin", toBinary(PacketSchema, p));
    break;
  }
  case "check":
    receive("es.echo", "es", "esEcho");
    break;
  default:
    throw new Error("unknown step");
}
