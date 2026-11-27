import os
import unittest
from unittest.mock import patch

from netscope.utils.config import AppConfig


class ConfigTest(unittest.TestCase):
    def test_defaults_keep_transport_disabled(self):
        with patch.dict(os.environ, {}, clear=True):
            config = AppConfig.load()
        self.assertFalse(config.transport.enabled)
        self.assertEqual(1024, config.transport.queue_size)
        self.assertEqual(1, config.transport.retry_count)

    def test_environment_overrides_transport_controls(self):
        values = {
            "NETSCOPE_TRANSPORT_ENABLED": "true",
            "NETSCOPE_TRANSPORT_URL": "http://127.0.0.1:9999/flows",
            "NETSCOPE_TRANSPORT_QUEUE_SIZE": "12",
            "NETSCOPE_TRANSPORT_TIMEOUT": "0.2",
            "NETSCOPE_TRANSPORT_RETRIES": "3",
        }
        with patch.dict(os.environ, values, clear=True):
            config = AppConfig.load()
        self.assertTrue(config.transport.enabled)
        self.assertEqual("http://127.0.0.1:9999/flows", config.transport.url)
        self.assertEqual(12, config.transport.queue_size)
        self.assertEqual(0.2, config.transport.timeout_seconds)
        self.assertEqual(3, config.transport.retry_count)


if __name__ == "__main__":
    unittest.main()
