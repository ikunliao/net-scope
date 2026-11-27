import unittest

from netscope.flow.serializer import serialize_flow


class Headers:
    def __init__(self, values):
        self.values = values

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


class FlowSerializerTest(unittest.TestCase):
    def make_flow(self):
        request = Object(
            method="POST",
            pretty_url="https://example.com/api?token=secret&page=2",
            scheme="https",
            pretty_host="example.com",
            path="/api?token=secret&page=2",
            http_version="HTTP/2",
            timestamp_start=100.0,
            raw_content=b'{"password":"secret","visible":true}',
            headers=Headers([
                ("Authorization", "Bearer secret"),
                ("Cookie", "session=secret"),
                ("Content-Type", "application/json"),
            ]),
        )
        response = Object(
            status_code=200,
            reason="OK",
            http_version="HTTP/2",
            timestamp_end=100.125,
            raw_content=b"response-body",
            headers=Headers([
                ("Set-Cookie", "session=new-secret"),
                ("Content-Type", "text/plain"),
            ]),
        )
        return Object(
            id="mitm-flow",
            request=request,
            response=response,
            error=None,
            websocket=None,
            client_conn=Object(
                id="connection-1",
                peername=("192.168.1.20", 50000),
                timestamp_start=99.0,
                tls_version="TLSv1.3",
            ),
            server_conn=Object(peername=("93.184.216.34", 443)),
        )

    def test_completed_flow_contains_body_timing_and_redacted_secrets(self):
        result = serialize_flow(
            self.make_flow(),
            "018f5f0e-7b2e-7000-8000-000000000001",
            None,
            1024,
            "completed",
        )
        self.assertEqual(125, result["timing"]["duration_ms"])
        self.assertFalse(result["request"]["body"]["truncated"])
        self.assertEqual("[REDACTED]", result["request"]["headers"]["Authorization"])
        self.assertEqual("[REDACTED]", result["request"]["query"]["token"])
        self.assertNotIn("secret", result["request"]["url"])
        self.assertNotIn("secret", result["request"]["path"])
        self.assertEqual({"session": "[REDACTED]"}, result["response"]["cookies"])
        import base64
        stored = base64.b64decode(result["request"]["body"]["content_base64"])
        self.assertNotIn(b"secret", stored)

    def test_created_phase_does_not_copy_body_bytes(self):
        result = serialize_flow(
            self.make_flow(),
            "018f5f0e-7b2e-7000-8000-000000000001",
            None,
            1024,
            "created",
        )
        self.assertNotIn("content_base64", result["request"]["body"])

    def test_oversized_json_is_omitted_instead_of_parsed_or_leaked(self):
        flow = self.make_flow()
        flow.request.raw_content = b'{"password":"' + (b"secret" * 100) + b'"}'
        result = serialize_flow(
            flow,
            "018f5f0e-7b2e-7000-8000-000000000001",
            None,
            32,
            "completed",
        )
        body = result["request"]["body"]
        self.assertTrue(body["truncated"])
        self.assertTrue(body["omitted_for_safety"])
        self.assertNotIn("content_base64", body)

    def test_binary_body_is_base64_encoded_and_limited(self):
        flow = self.make_flow()
        flow.response.raw_content = bytes(range(16))
        flow.response.headers = Headers([("Content-Type", "application/octet-stream")])
        result = serialize_flow(
            flow,
            "018f5f0e-7b2e-7000-8000-000000000001",
            None,
            8,
            "completed",
        )
        body = result["response"]["body"]
        import base64
        self.assertEqual(bytes(range(8)), base64.b64decode(body["content_base64"]))
        self.assertEqual(16, body["size"])
        self.assertEqual(8, body["captured_size"])
        self.assertTrue(body["truncated"])


if __name__ == "__main__":
    unittest.main()
