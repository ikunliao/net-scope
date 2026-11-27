import unittest

from netscope.device.resolver import DeviceResolver


class DeviceResolverTest(unittest.TestCase):
    def test_refresh_builds_ip_cache_and_unknown_does_not_fail(self):
        calls = []
        def loader():
            calls.append(True)
            return {"items": [{"mac": "AA:BB:CC:11:22:33", "ip": "192.168.1.20", "name": "phone"}]}
        resolver = DeviceResolver("unused", loader=loader)
        resolver.refresh_now()
        self.assertEqual("AA:BB:CC:11:22:33", resolver.resolve("192.168.1.20")["mac"])
        self.assertIsNone(resolver.resolve("192.168.1.99"))
        self.assertEqual(1, len(calls))

    def test_refresh_failure_keeps_previous_cache(self):
        documents = [{"items": [{"mac": "AA:BB:CC:11:22:33", "ip": "192.168.1.20"}]}]
        def loader():
            if documents:
                return documents.pop()
            raise OSError("agent unavailable")
        resolver = DeviceResolver("unused", loader=loader)
        resolver.refresh_now(); resolver.refresh_now()
        self.assertIsNotNone(resolver.resolve("192.168.1.20"))


if __name__ == "__main__":
    unittest.main()
