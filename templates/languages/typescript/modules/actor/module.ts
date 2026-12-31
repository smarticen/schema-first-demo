// Each iterator owns its state. Advancing it accepts exactly one message.
export async function* snapshots(inbox: AsyncIterable<number>) {
  let total = 0;
  for await (const delta of inbox) {
    total += delta;
    yield total;
  }
}
