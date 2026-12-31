from asyncio import Queue
from collections.abc import Awaitable, Callable


async def run(inbox: Queue[int | None], publish: Callable[[int], Awaitable[None]]) -> None:
    """Run a single consumer per inbox. Send None to finish after earlier items."""
    total = 0
    while True:
        delta = await inbox.get()
        try:
            if delta is None:
                return
            total += delta
            await publish(total)
        finally:
            inbox.task_done()
