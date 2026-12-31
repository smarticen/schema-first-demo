from collections.abc import Awaitable, Callable

Lookup = Callable[[str], Awaitable[str | None]]


async def label(key: str, lookup: Lookup) -> str:
    value = await lookup(key)
    return (value or "").strip() or key
