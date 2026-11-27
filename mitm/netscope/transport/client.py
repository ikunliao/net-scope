"""Best-effort HTTP transport to the future Go Backend ingestion endpoint."""

import json
import threading
from typing import Callable, Optional
from urllib.request import Request, urlopen

from netscope.transport.queue import BoundedFlowQueue
from netscope.transport.retry import run_with_retry
from netscope.utils.config import TransportConfig
from netscope.utils.logging import get_logger


Sender = Callable[[str, bytes, float], None]


class FlowTransport:
    def __init__(self, config: TransportConfig, sender: Optional[Sender] = None) -> None:
        self.config = config
        self.queue = BoundedFlowQueue(config.queue_size)
        self.submitted = 0
        self.failed = 0
        self.last_error: Optional[str] = None
        self._sender = sender or self._send_http
        self._stopped = threading.Event()
        self._logger = get_logger("transport")
        self._worker = None
        if config.enabled:
            self._worker = threading.Thread(target=self._run, daemon=True, name="netscope-transport")
            self._worker.start()

    def submit(self, document: dict) -> bool:
        if not self.config.enabled:
            return True
        accepted = self.queue.put(document)
        if not accepted:
            self.last_error = "transport queue is full"
        return accepted

    def close(self, timeout: float = 1.0) -> None:
        self._stopped.set()
        if self._worker is not None:
            self._worker.join(timeout)

    def _run(self) -> None:
        while not self._stopped.is_set():
            document = self.queue.get(timeout=0.2)
            if document is None:
                continue
            try:
                self._deliver(document)
            finally:
                self.queue.done()

    def _deliver(self, document: dict) -> None:
        encoded = json.dumps(document, separators=(",", ":")).encode("utf-8")
        try:
            run_with_retry(
                lambda: self._sender(self.config.url, encoded, self.config.timeout_seconds),
                self.config.retry_count,
                self.config.retry_backoff_seconds,
            )
            self.submitted += 1
            self.last_error = None
        except Exception as exc:
            self.failed += 1
            self.last_error = str(exc)
            self._logger.warning("flow delivery failed: %s", exc)

    @staticmethod
    def _send_http(url: str, payload: bytes, timeout_seconds: float) -> None:
        request = Request(
            url,
            data=payload,
            method="POST",
            headers={"Content-Type": "application/json"},
        )
        with urlopen(request, timeout=timeout_seconds) as response:
            if response.status not in (200, 202, 204):
                raise RuntimeError(f"backend returned HTTP {response.status}")
