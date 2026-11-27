"""YAML configuration with environment-variable overrides."""

from dataclasses import dataclass
import os
from pathlib import Path
from typing import Any, Mapping, Tuple


def _positive_int(name: str, value: Any) -> int:
    try:
        parsed = int(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{name} must be an integer") from exc
    if parsed <= 0:
        raise ValueError(f"{name} must be positive")
    return parsed


def _non_negative_int(name: str, value: Any) -> int:
    try:
        parsed = int(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{name} must be an integer") from exc
    if parsed < 0:
        raise ValueError(f"{name} must be non-negative")
    return parsed


def _positive_float(name: str, value: Any) -> float:
    try:
        parsed = float(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{name} must be a number") from exc
    if parsed <= 0:
        raise ValueError(f"{name} must be positive")
    return parsed


def _non_negative_float(name: str, value: Any) -> float:
    try:
        parsed = float(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{name} must be a number") from exc
    if parsed < 0:
        raise ValueError(f"{name} must be non-negative")
    return parsed


def _boolean(name: str, value: Any) -> bool:
    if isinstance(value, bool):
        return value
    normalized = str(value).strip().lower()
    if normalized in ("1", "true", "yes", "on"):
        return True
    if normalized in ("0", "false", "no", "off"):
        return False
    raise ValueError(f"{name} must be a boolean")


def _csv(value: Any) -> Tuple[str, ...]:
    if value is None:
        return ()
    if isinstance(value, (list, tuple)):
        return tuple(str(item).strip().lower() for item in value if str(item).strip())
    return tuple(item.strip().lower() for item in str(value).split(",") if item.strip())


def _section(document: Mapping[str, Any], name: str) -> Mapping[str, Any]:
    value = document.get(name, {})
    if not isinstance(value, Mapping):
        raise ValueError(f"{name} must be a mapping")
    return value


def _env(name: str, fallback: Any) -> Any:
    return os.environ[name] if name in os.environ else fallback


@dataclass(frozen=True)
class TransportConfig:
    enabled: bool
    url: str
    queue_size: int
    timeout_seconds: float
    retry_count: int
    retry_backoff_seconds: float


@dataclass(frozen=True)
class DeviceConfig:
    host_agent_url: str
    cache_ttl_seconds: int
    timeout_seconds: float


@dataclass(frozen=True)
class CaptureConfig:
    body_max_bytes: int


@dataclass(frozen=True)
class SecurityConfig:
    extra_sensitive_headers: Tuple[str, ...]
    extra_sensitive_fields: Tuple[str, ...]


@dataclass(frozen=True)
class AppConfig:
    transport: TransportConfig
    device: DeviceConfig
    capture: CaptureConfig
    security: SecurityConfig

    @classmethod
    def load(cls, path: str = "") -> "AppConfig":
        config_path = path or os.getenv("NETSCOPE_CONFIG_FILE", "")
        document: Mapping[str, Any] = {}
        if config_path:
            candidate = Path(config_path)
            if candidate.is_file():
                try:
                    import yaml
                except ImportError as exc:
                    raise RuntimeError(
                        "PyYAML is required when NETSCOPE_CONFIG_FILE points to a YAML file"
                    ) from exc
                loaded = yaml.safe_load(candidate.read_text(encoding="utf-8")) or {}
                if not isinstance(loaded, Mapping):
                    raise ValueError("configuration root must be a mapping")
                document = loaded
        transport = _section(document, "transport")
        device = _section(document, "device")
        capture = _section(document, "capture")
        security = _section(document, "security")
        return cls(
            transport=TransportConfig(
                enabled=_boolean(
                    "NETSCOPE_TRANSPORT_ENABLED",
                    _env("NETSCOPE_TRANSPORT_ENABLED", transport.get("enabled", False)),
                ),
                url=str(_env("NETSCOPE_TRANSPORT_URL", transport.get("url", "http://127.0.0.1:9000/internal/v1/flows"))),
                queue_size=_positive_int(
                    "NETSCOPE_TRANSPORT_QUEUE_SIZE",
                    _env("NETSCOPE_TRANSPORT_QUEUE_SIZE", transport.get("queue_size", 1024)),
                ),
                timeout_seconds=_positive_float(
                    "NETSCOPE_TRANSPORT_TIMEOUT",
                    _env("NETSCOPE_TRANSPORT_TIMEOUT", transport.get("timeout_seconds", 0.5)),
                ),
                retry_count=_non_negative_int(
                    "NETSCOPE_TRANSPORT_RETRIES",
                    _env("NETSCOPE_TRANSPORT_RETRIES", transport.get("retry_count", 1)),
                ),
                retry_backoff_seconds=_non_negative_float(
                    "NETSCOPE_TRANSPORT_RETRY_BACKOFF",
                    _env("NETSCOPE_TRANSPORT_RETRY_BACKOFF", transport.get("retry_backoff_seconds", 0.05)),
                ),
            ),
            device=DeviceConfig(
                host_agent_url=str(_env("NETSCOPE_HOST_AGENT_URL", device.get("host_agent_url", "http://127.0.0.1:9080/devices"))),
                cache_ttl_seconds=_positive_int(
                    "NETSCOPE_DEVICE_CACHE_TTL",
                    _env("NETSCOPE_DEVICE_CACHE_TTL", device.get("cache_ttl_seconds", 15)),
                ),
                timeout_seconds=_positive_float(
                    "NETSCOPE_DEVICE_TIMEOUT",
                    _env("NETSCOPE_DEVICE_TIMEOUT", device.get("timeout_seconds", 0.5)),
                ),
            ),
            capture=CaptureConfig(
                body_max_bytes=_positive_int(
                    "NETSCOPE_BODY_MAX_BYTES",
                    _env("NETSCOPE_BODY_MAX_BYTES", capture.get("body_max_bytes", 2 * 1024 * 1024)),
                )
            ),
            security=SecurityConfig(
                extra_sensitive_headers=_csv(
                    _env("NETSCOPE_SENSITIVE_HEADERS", security.get("extra_sensitive_headers", ()))
                ),
                extra_sensitive_fields=_csv(
                    _env("NETSCOPE_SENSITIVE_FIELDS", security.get("extra_sensitive_fields", ()))
                ),
            ),
        )
