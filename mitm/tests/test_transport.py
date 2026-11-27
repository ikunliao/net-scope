import time
import unittest

from netscope.transport.client import FlowTransport
from netscope.transport.queue import BoundedFlowQueue
from netscope.transport.retry import run_with_retry
from netscope.utils.config import TransportConfig


def transport_config(enabled=True, queue_size=4, retry_count=1):
    return TransportConfig(
        enabled=enabled,
        url="http://127.0.0.1:1/internal/v1/flows",
        queue_size=queue_size,
        timeout_seconds=0.01,
        retry_count=retry_count,
        retry_backoff_seconds=0,
    )


class TransportTest(unittest.TestCase):
    def test_queue_is_bounded_and_counts_drops(self):
        queue = BoundedFlowQueue(1)
        self.assertTrue(queue.put({"id": "one"}))
        self.assertFalse(queue.put({"id": "two"}))
        self.assertEqual(1, queue.dropped)

    def test_retry_is_finite(self):
        calls = []

        def fail():
            calls.append(True)
            raise OSError("backend unavailable")

        with self.assertRaises(OSError):
            run_with_retry(fail, retry_count=2, backoff_seconds=0)
        self.assertEqual(3, len(calls))

    def test_disabled_transport_has_no_worker_or_network_call(self):
        calls = []
        transport = FlowTransport(
            transport_config(enabled=False),
            sender=lambda *_: calls.append(True),
        )
        try:
            self.assertTrue(transport.submit({"id": "flow"}))
            self.assertEqual([], calls)
            self.assertIsNone(transport._worker)
        finally:
            transport.close()

    def test_backend_failure_is_recorded_not_raised_to_submitter(self):
        calls = []

        def fail(*_):
            calls.append(True)
            raise OSError("backend unavailable")

        transport = FlowTransport(transport_config(retry_count=1), sender=fail)
        try:
            self.assertTrue(transport.submit({"id": "flow"}))
            deadline = time.monotonic() + 1
            while transport.failed == 0 and time.monotonic() < deadline:
                time.sleep(0.01)
            self.assertEqual(1, transport.failed)
            self.assertEqual(2, len(calls))
            self.assertIn("backend unavailable", transport.last_error)
        finally:
            transport.close()


if __name__ == "__main__":
    unittest.main()
