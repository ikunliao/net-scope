"""Non-blocking IP-to-device cache backed by the local Host Agent."""

import json
import threading
import time
from typing import Callable, Dict, Optional
from urllib.request import Request, urlopen

from netscope.utils.logging import get_logger


class DeviceResolver:
    def __init__(
        self,
        url: str,
        ttl_seconds: int = 15,
        timeout_seconds: float = 0.5,
        loader: Optional[Callable[[], dict]] = None,
    ) -> None:
        self.url = url
        self.ttl_seconds = ttl_seconds
        self.timeout_seconds = timeout_seconds
        self._loader = loader or self._load_http
        self._devices: Dict[str, dict] = {}
        self._expires_at = 0.0
        self._refreshing = False
        self._lock = threading.Lock()
        self._logger = get_logger("device_resolver")

    def resolve(self, client_ip: str) -> Optional[dict]:
        now = time.monotonic()
        with self._lock:
            result = self._devices.get(client_ip)
            stale = now >= self._expires_at
            if stale and not self._refreshing:
                self._refreshing = True
                threading.Thread(target=self._refresh, daemon=True).start()
            return dict(result) if result else None

    def refresh_now(self) -> None:
        with self._lock:
            if self._refreshing:
                return
            self._refreshing = True
        self._refresh()

    def refresh_background(self) -> None:
        """Start a refresh without delaying mitmproxy addon loading."""
        with self._lock:
            if self._refreshing:
                return
            self._refreshing = True
        threading.Thread(target=self._refresh, daemon=True).start()

    def _refresh(self) -> None:
        try:
            document = self._loader()
            items = document.get("items", []) if isinstance(document, dict) else []
            devices = {}
            for item in items:
                if not isinstance(item, dict) or not item.get("ip"):
                    continue
                capture = item.get("capture") or {}
                if capture.get("status") != "active":
                    continue
                devices[str(item["ip"])] = {
                    "mac": item.get("mac"),
                    "ip": str(item["ip"]),
                    "name": item.get("name") or "Unknown device",
                }
            with self._lock:
                self._devices = devices
                self._expires_at = time.monotonic() + self.ttl_seconds
        except Exception as exc:
            self._logger.warning("device cache refresh failed: %s", exc)
            with self._lock:
                self._expires_at = time.monotonic() + min(self.ttl_seconds, 5)
        finally:
            with self._lock:
                self._refreshing = False

    def _load_http(self) -> dict:
        request = Request(self.url, headers={"Accept": "application/json"})
        with urlopen(request, timeout=self.timeout_seconds) as response:
            return json.load(response)
