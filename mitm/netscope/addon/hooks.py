"""mitmproxy hook adapter."""

from typing import Any, Optional

from netscope.addon.lifecycle import FlowLifecycle
from netscope.device.resolver import DeviceResolver
from netscope.transport.client import FlowTransport
from netscope.utils.config import AppConfig


class NetScopeAddon:
    def __init__(self, config: Optional[AppConfig] = None) -> None:
        self.config = config or AppConfig.load()
        devices = DeviceResolver(
            self.config.device.host_agent_url,
            self.config.device.cache_ttl_seconds,
            self.config.device.timeout_seconds,
        )
        transport = FlowTransport(self.config.transport)
        self.lifecycle = FlowLifecycle(self.config, devices, transport)
        devices.refresh_background()

    def requestheaders(self, flow: Any) -> None:
        self.lifecycle.request_headers(flow)

    def responseheaders(self, flow: Any) -> None:
        self.lifecycle.response_headers(flow)

    def response(self, flow: Any) -> None:
        self.lifecycle.response_complete(flow)

    def error(self, flow: Any) -> None:
        self.lifecycle.request_error(flow)

    def http_connect(self, flow: Any) -> None:
        self.lifecycle.http_connect(flow)

    def tls_failed_client(self, data: Any) -> None:
        self.lifecycle.tls_failure("client", data)

    def tls_failed_server(self, data: Any) -> None:
        self.lifecycle.tls_failure("server", data)

    def done(self) -> None:
        self.lifecycle.close()
