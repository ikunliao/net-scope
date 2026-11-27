"""Typed transport-facing Flow structures.

The runtime serializer emits ordinary dictionaries so mitmproxy can hand them
to any transport without depending on a validation framework.
"""

from typing import Any, Dict, List, Optional, TypedDict, Union

ScalarOrList = Union[str, List[str]]


class DeviceRef(TypedDict):
    mac: Optional[str]
    ip: str
    name: str


class BodyMetadata(TypedDict, total=False):
    size: int
    content_type: str
    captured_size: int
    truncated: bool
    omitted_for_safety: bool
    content_base64: str


class Timing(TypedDict):
    started_at: Optional[str]
    completed_at: Optional[str]
    duration_ms: Optional[int]


class TlsMetadata(TypedDict):
    enabled: bool
    version: Optional[str]


class FlowEnvelope(TypedDict):
    schema_version: int
    phase: str
    id: str
    connection_id: str
    device: Optional[DeviceRef]
    client_ip: str
    client_port: int
    server_ip: str
    server_port: int
    request: Dict[str, Any]
    response: Optional[Dict[str, Any]]
    timing: Timing
    tls: TlsMetadata
    is_websocket: bool
    error: Optional[str]
