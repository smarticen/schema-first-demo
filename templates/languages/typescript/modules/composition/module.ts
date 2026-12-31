// Both reads start concurrently. A rejection does not cancel the other read.
export function join<A, B>(left: () => Promise<A>, right: () => Promise<B>) {
  return Promise.all([left(), right()] as const);
}
