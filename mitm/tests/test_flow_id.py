import unittest
import uuid

from netscope.flow.id import uuid7


class FlowIdTest(unittest.TestCase):
    def test_uuid7_is_unique_and_has_expected_version(self):
        values = {uuid7() for _ in range(1000)}
        self.assertEqual(1000, len(values))
        for value in values:
            parsed = uuid.UUID(value)
            self.assertEqual(7, parsed.version)
            self.assertEqual(uuid.RFC_4122, parsed.variant)


if __name__ == "__main__":
    unittest.main()
