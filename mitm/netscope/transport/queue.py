"""Bounded queue and explicit drop accounting."""

import queue
from typing import Optional


class BoundedFlowQueue:
    def __init__(self, max_size: int) -> None:
        self._queue: "queue.Queue[dict]" = queue.Queue(maxsize=max_size)
        self.dropped = 0

    def put(self, document: dict) -> bool:
        try:
            self._queue.put_nowait(document)
            return True
        except queue.Full:
            self.dropped += 1
            return False

    def get(self, timeout: float) -> Optional[dict]:
        try:
            return self._queue.get(timeout=timeout)
        except queue.Empty:
            return None

    def done(self) -> None:
        self._queue.task_done()

    @property
    def size(self) -> int:
        return self._queue.qsize()

    @property
    def capacity(self) -> int:
        return self._queue.maxsize
