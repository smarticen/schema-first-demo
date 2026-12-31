from collections.abc import Callable, Iterable, Iterator

Batch = list[int]


def _stage(batches: Iterable[Batch], transform: Callable[[int], int]) -> Iterator[Batch]:
    for batch in batches:
        for index, value in enumerate(batch):
            batch[index] = transform(value)
        yield batch


def process(batches: Iterable[Batch]) -> Iterator[Batch]:
    """One pull advances one batch through both stages without prefetching."""
    positive = _stage(batches, lambda value: max(0, value))
    return _stage(positive, lambda value: value * 2)
