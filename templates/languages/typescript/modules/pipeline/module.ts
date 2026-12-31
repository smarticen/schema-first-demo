type Batches = AsyncIterable<Float64Array>;

async function* stage(input: Batches, transform: (n: number) => number) {
  for await (const batch of input) {
    for (let i = 0; i < batch.length; i++) {
      batch[i] = transform(batch[i]!);
    }
    yield batch;
  }
}

// Pulling one batch drives both stages. No background queue or prefetch.
export function processBatches(input: Batches): Batches {
  const positive = stage(input, (n) => Math.max(0, n));
  return stage(positive, (n) => n * 2);
}
