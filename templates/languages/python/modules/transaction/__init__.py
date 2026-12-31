from collections.abc import Callable
from contextlib import AbstractContextManager
from typing import TypeVar

Tx = TypeVar("Tx")
T = TypeVar("T")


def save_with_audit(
    transaction: Callable[[], AbstractContextManager[Tx]],
    save: Callable[[Tx], T],
    audit: Callable[[Tx, T], None],
) -> T:
    with transaction() as tx:
        value = save(tx)
        audit(tx, value)
        return value
    raise RuntimeError("Transaction suppressed an exception")
