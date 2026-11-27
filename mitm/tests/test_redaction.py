import unittest

from netscope.security.redaction import REDACTED, redact_headers, redact_mapping, redact_structure


class RedactionTest(unittest.TestCase):
    def test_sensitive_headers_are_redacted_case_insensitively(self):
        result = redact_headers({"Authorization": "Bearer secret", "X-Test": "visible", "cookie": "a=b"})
        self.assertEqual(REDACTED, result["Authorization"])
        self.assertEqual(REDACTED, result["cookie"])
        self.assertEqual("visible", result["X-Test"])

    def test_common_query_secrets_are_redacted(self):
        result = redact_mapping({"api_key": "secret", "page": "2"})
        self.assertEqual(REDACTED, result["api_key"])
        self.assertEqual("2", result["page"])

    def test_nested_json_secrets_are_redacted(self):
        result = redact_structure({"profile": {"password": "secret"}, "items": [{"token": "x"}]})
        self.assertEqual(REDACTED, result["profile"]["password"])
        self.assertEqual(REDACTED, result["items"][0]["token"])


if __name__ == "__main__":
    unittest.main()
