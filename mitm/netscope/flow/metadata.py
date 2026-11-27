"""Connection metadata extraction kept separate from HTTP serialization."""

from typing import Any, Tuple


def connection_address(connection: Any, name: str) -> Tuple[str, int]:
    value = getattr(connection, name, None)
    if isinstance(value, (tuple, list)) and len(value) >= 2:
        return str(value[0]), int(value[1])
    return "", 0


def connection_id(flow: Any) -> str:
    client = getattr(flow, "client_conn", None)
    return str(getattr(client, "id", "") or getattr(flow, "id", ""))
