export type State = "queued" | "running" | "finished";
export type Event = "start" | "complete";

const transitions: Record<State, Partial<Record<Event, State>>> = {
  queued: { start: "running" },
  running: { complete: "finished" },
  finished: {},
};

export function next(state: State, event: Event): State {
  const target = transitions[state][event];
  if (target === undefined) {
    throw new RangeError(`Cannot apply ${event} to ${state}`);
  }
  return target;
}
