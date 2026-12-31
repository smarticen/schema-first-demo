import asyncio
from collections.abc import Callable, Coroutine
from typing import Any, TypeVar

A = TypeVar("A")
B = TypeVar("B")


async def join(
    left: Callable[[], Coroutine[Any, Any, A]],
    right: Callable[[], Coroutine[Any, Any, B]],
) -> tuple[A, B]:
    async with asyncio.TaskGroup() as group:
        first = group.create_task(left())
        second = group.create_task(right())
    return first.result(), second.result()
