"""Default-safe metadata redaction."""

from typing import Any, Dict, Iterable, Mapping, Union

HeaderValue = Union[str, list]
REDACTED = "[REDACTED]"
DEFAULT_SENSITIVE_HEADERS = {
    "authorization",
    "cookie",
    "proxy-authorization",
    "set-cookie",
    "x-api-key",
    "x-auth-token",
}
DEFAULT_SENSITIVE_FIELDS = {
    "access_token",
    "api_key",
    "apikey",
    "auth",
    "password",
    "refresh_token",
    "secret",
    "token",
}


def redact_headers(
    headers: Mapping[str, HeaderValue], extra_sensitive: Iterable[str] = ()
) -> Dict[str, HeaderValue]:
    sensitive = DEFAULT_SENSITIVE_HEADERS | {item.lower() for item in extra_sensitive}
    return {
        str(name): REDACTED if str(name).lower() in sensitive else value
        for name, value in headers.items()
    }


def redact_mapping(
    values: Mapping[str, HeaderValue], extra_sensitive: Iterable[str] = ()
) -> Dict[str, HeaderValue]:
    sensitive = DEFAULT_SENSITIVE_FIELDS | {item.lower() for item in extra_sensitive}
    return {
        str(name): REDACTED if str(name).lower() in sensitive else value
        for name, value in values.items()
    }


def redact_structure(value: Any, extra_sensitive: Iterable[str] = ()) -> Any:
    sensitive = DEFAULT_SENSITIVE_FIELDS | {item.lower() for item in extra_sensitive}
    if isinstance(value, dict):
        return {
            str(name): REDACTED
            if str(name).lower() in sensitive
            else redact_structure(child, sensitive)
            for name, child in value.items()
        }
    if isinstance(value, list):
        return [redact_structure(child, sensitive) for child in value]
    return value
