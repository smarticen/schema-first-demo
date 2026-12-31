from enum import Enum


class State(Enum):
    QUEUED = "queued"
    RUNNING = "running"
    FINISHED = "finished"


class Event(Enum):
    START = "start"
    COMPLETE = "complete"


_TRANSITIONS = {
    (State.QUEUED, Event.START): State.RUNNING,
    (State.RUNNING, Event.COMPLETE): State.FINISHED,
}


def transition(state: State, event: Event) -> State:
    try:
        return _TRANSITIONS[state, event]
    except KeyError:
        raise ValueError(f"Cannot apply {event} to {state}") from None
