import unittest

from netscope.addon.lifecycle import FlowLifecycle
from netscope.utils.config import (
    AppConfig,
    CaptureConfig,
    DeviceConfig,
    SecurityConfig,
    TransportConfig,
)


class Headers:
    def __init__(self, values=()):
        self.values = list(values)

    def items(self, multi=False):
        return list(self.values)

    def get(self, name, default=None):
        for key, value in self.values:
            if key.lower() == name.lower():
                return value
        return default

    def get_all(self, name):
        return [value for key, value in self.values if key.lower() == name.lower()]


class Object:
    def __init__(self, **values):
        self.__dict__.update(values)


class Devices:
    def resolve(self, ip):
        return {"mac": "AA:BB:CC:11:22:33", "ip": ip, "name": "phone"}


class Transport:
    def __init__(self, fail=False):
        self.documents = []
        self.fail = fail
        self.closed = False

    def submit(self, document):
        if self.fail:
            raise OSError("backend unavailable")
        self.documents.append(document)
        return True

    def close(self):
        self.closed = True


def config():
    return AppConfig(
        transport=TransportConfig(False, "http://127.0.0.1", 4, 0.1, 0, 0),
        device=DeviceConfig("http://127.0.0.1:9080/devices", 15, 0.1),
        capture=CaptureConfig(1024),
        security=SecurityConfig((), ()),
    )


def flow():
    request = Object(
        method="GET",
        pretty_url="https://example.com/path",
        scheme="https",
        pretty_host="example.com",
        path="/path",
        http_version="HTTP/2",
        timestamp_start=100.0,
        raw_content=b"",
        headers=Headers(),
    )
    response = Object(
        status_code=200,
        reason="OK",
        http_version="HTTP/2",
        timestamp_end=100.1,
        raw_content=b"ok",
        headers=Headers((("Content-Type", "text/plain"),)),
    )
    return Object(
        id="mitm-flow",
        request=request,
        response=response,
        error=None,
        websocket=None,
        client_conn=Object(id="connection", peername=("192.168.1.20", 50000), tls_version="TLSv1.3"),
        server_conn=Object(peername=("93.184.216.34", 443)),
    )


class AddonLifecycleTest(unittest.TestCase):
    def test_flow_id_is_stable_across_hooks_and_context_is_released(self):
        transport = Transport()
        lifecycle = FlowLifecycle(config(), Devices(), transport)
        item = flow()
        lifecycle.request_headers(item)
        lifecycle.response_headers(item)
        lifecycle.response_complete(item)
        self.assertEqual(["created", "updated", "completed"], [doc["phase"] for doc in transport.documents])
        self.assertEqual(1, len({doc["id"] for doc in transport.documents}))
        self.assertEqual(0, len(lifecycle.contexts))

    def test_transport_failure_never_escapes_hook(self):
        lifecycle = FlowLifecycle(config(), Devices(), Transport(fail=True))
        lifecycle.request_headers(flow())
        self.assertEqual(1, len(lifecycle.contexts))

    def test_error_without_http_request_is_not_reported(self):
        transport = Transport()
        lifecycle = FlowLifecycle(config(), Devices(), transport)
        lifecycle.request_error(Object(id="connection-only", request=None))
        self.assertEqual([], transport.documents)


if __name__ == "__main__":
    unittest.main()
