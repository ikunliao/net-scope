"""HTTP lifecycle coordination independent from transport protocol."""

from typing import Any

from netscope.addon.flow_context import FlowContextStore
from netscope.device.resolver import DeviceResolver
from netscope.flow.serializer import serialize_flow
from netscope.transport.client import FlowTransport
from netscope.utils.config import AppConfig
from netscope.utils.logging import get_logger


class FlowLifecycle:
    def __init__(
        self,
        config: AppConfig,
        devices: DeviceResolver,
        transport: FlowTransport,
    ) -> None:
        self.config = config
        self.devices = devices
        self.transport = transport
        self.contexts = FlowContextStore()
        self.logger = get_logger("addon")

    def request_headers(self, flow: Any) -> None:
        self._emit(flow, "created")

    def response_headers(self, flow: Any) -> None:
        self._emit(flow, "updated")

    def response_complete(self, flow: Any) -> None:
        try:
            self._emit(flow, "completed")
        finally:
            self.contexts.pop(flow.id)

    def request_error(self, flow: Any) -> None:
        if getattr(flow, "request", None) is None:
            return
        try:
            self._emit(flow, "error")
        finally:
            self.contexts.pop(flow.id)

    def http_connect(self, flow: Any) -> None:
        if getattr(flow, "request", None) is not None:
            self.contexts.get_or_create(flow.id)

    def tls_failure(self, side: str, data: Any) -> None:
        connection = getattr(data, "conn", None)
        peer = getattr(connection, "peername", None)
        error = getattr(data, "error", None) or getattr(connection, "error", None)
        self.logger.warning("TLS handshake failed side=%s peer=%s error=%s", side, peer, error)

    def close(self) -> None:
        self.transport.close()

    def _emit(self, flow: Any, phase: str) -> None:
        try:
            client = getattr(flow.client_conn, "peername", None)
            client_ip = str(client[0]) if client else ""
            device = self.devices.resolve(client_ip)
            if device is None:
                if phase in ("completed", "error"):
                    self.contexts.pop(flow.id)
                return
            context = self.contexts.get_or_create(flow.id)
            document = serialize_flow(
                flow,
                context.flow_id,
                device,
                self.config.capture.body_max_bytes,
                phase,
                self.config.security.extra_sensitive_headers,
                self.config.security.extra_sensitive_fields,
            )
            self.transport.submit(document)
        except Exception as exc:
            # Observability must never become a forwarding dependency.
            self.logger.warning("flow collection failed phase=%s error=%s", phase, exc)
