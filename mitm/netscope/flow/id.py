"""Small dependency-free UUIDv7 generator for Python 3.9+."""

import secrets
import time
import uuid


def uuid7() -> str:
    timestamp_ms = time.time_ns() // 1_000_000
    if timestamp_ms >= 1 << 48:
        raise OverflowError("current time does not fit UUIDv7 timestamp")
    random_a = secrets.randbits(12)
    random_b = secrets.randbits(62)
    value = (timestamp_ms << 80) | (0x7 << 76) | (random_a << 64)
    value |= (0b10 << 62) | random_b
    return str(uuid.UUID(int=value))
