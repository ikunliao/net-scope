"""Finite retry policy; no unbounded waits or backoff."""

import time
from typing import Callable


def run_with_retry(operation: Callable[[], None], retry_count: int, backoff_seconds: float) -> None:
    last_error = None
    for attempt in range(retry_count + 1):
        try:
            operation()
            return
        except Exception as exc:
            last_error = exc
            if attempt < retry_count and backoff_seconds > 0:
                time.sleep(backoff_seconds)
    assert last_error is not None
    raise last_error
