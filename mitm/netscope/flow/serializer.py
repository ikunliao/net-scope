"""Convert mitmproxy HTTPFlow objects into the stable transport envelope."""

import base64
from datetime import datetime, timezone
from http.cookies import SimpleCookie
import json
from typing import Any, Dict, Iterable, Mapping, Optional
from urllib.parse import parse_qs, urlencode, urlsplit, urlunsplit

from netscope.flow.metadata import connection_address, connection_id
from netscope.flow.models import FlowEnvelope
from netscope.security.redaction import redact_headers, redact_mapping, redact_structure


def utc_rfc3339(timestamp: Optional[float]) -> Optional[str]:
    if timestamp is None:
        return None
    return datetime.fromtimestamp(timestamp, timezone.utc).isoformat(timespec="milliseconds").replace(
        "+00:00", "Z"
    )


def _multi_map(items: Iterable) -> Dict[str, Any]:
    result: Dict[str, Any] = {}
    for raw_name, raw_value in items:
        name, value = str(raw_name), str(raw_value)
        if name in result:
            previous = result[name]
            result[name] = previous + [value] if isinstance(previous, list) else [previous, value]
        else:
            result[name] = value
    return result


def _headers(headers: Any, sensitive_headers: Iterable[str] = ()) -> Dict[str, Any]:
    try:
        items = headers.items(multi=True)
    except TypeError:
        items = headers.items()
    return redact_headers(_multi_map(items), sensitive_headers)


def _cookies(header_values: Iterable[str]) -> Dict[str, str]:
    parsed: Dict[str, str] = {}
    for value in header_values:
        cookie = SimpleCookie()
        try:
            cookie.load(value)
        except Exception:
            continue
        for name in cookie:
            parsed[name] = "[REDACTED]"
    return parsed


def _header_values(headers: Any, name: str) -> list:
    try:
        return [str(value) for value in headers.get_all(name)]
    except AttributeError:
        value = headers.get(name) if headers else None
        return [str(value)] if value else []


def _redact_body(content: bytes, content_type: str, sensitive_fields: Iterable[str] = ()) -> bytes:
    media_type = content_type.split(";", 1)[0].strip().lower()
    if media_type == "application/json" or media_type.endswith("+json"):
        try:
            document = json.loads(content.decode("utf-8"))
            return json.dumps(
                redact_structure(document, sensitive_fields),
                ensure_ascii=False,
                separators=(",", ":"),
            ).encode("utf-8")
        except (UnicodeDecodeError, json.JSONDecodeError):
            return content
    if media_type == "application/x-www-form-urlencoded":
        try:
            values = parse_qs(content.decode("utf-8"), keep_blank_values=True)
            redacted = redact_mapping(
                {key: items[0] if len(items) == 1 else items for key, items in values.items()},
                sensitive_fields,
            )
            return urlencode(redacted, doseq=True).encode("utf-8")
        except UnicodeDecodeError:
            return content
    return content


def _body(
    message: Any,
    limit: int,
    include_content: bool,
    sensitive_fields: Iterable[str] = (),
) -> dict:
    content = getattr(message, "raw_content", None)
    size = len(content) if content is not None else 0
    content_type = str(message.headers.get("content-type", ""))
    media_type = content_type.split(";", 1)[0].strip().lower()
    structured = (
        media_type == "application/json"
        or media_type.endswith("+json")
        or media_type == "application/x-www-form-urlencoded"
    )
    omitted_for_safety = bool(include_content and content and structured and size > limit)
    if omitted_for_safety:
        stored_content = b""
    elif include_content and content:
        stored_content = _redact_body(content, content_type, sensitive_fields)
    else:
        stored_content = content
    captured = min(len(stored_content), limit) if include_content and stored_content else 0
    result = {
        "size": size,
        "content_type": content_type,
        "truncated": size > limit or len(stored_content or b"") > limit,
        "captured_size": captured,
        "omitted_for_safety": omitted_for_safety,
    }
    if include_content and stored_content:
        result["content_base64"] = base64.b64encode(stored_content[:limit]).decode("ascii")
    return result


def serialize_flow(
    flow: Any,
    flow_id: str,
    device: Optional[Mapping[str, Any]],
    body_limit: int,
    phase: str,
    sensitive_headers: Iterable[str] = (),
    sensitive_fields: Iterable[str] = (),
) -> FlowEnvelope:
    request = flow.request
    response = getattr(flow, "response", None)
    error = getattr(flow, "error", None)
    client_ip, client_port = connection_address(flow.client_conn, "peername")
    server_ip, server_port = connection_address(flow.server_conn, "peername")
    started = getattr(request, "timestamp_start", None) or getattr(flow.client_conn, "timestamp_start", None)
    completed = getattr(response, "timestamp_end", None) if response is not None else None
    if completed is None and error is not None:
        completed = getattr(error, "timestamp", None)
    parsed = urlsplit(str(request.pretty_url))
    query = {
        key: values[0] if len(values) == 1 else values
        for key, values in parse_qs(parsed.query, keep_blank_values=True).items()
    }
    query = redact_mapping(query, sensitive_fields)
    safe_query = urlencode(query, doseq=True)
    safe_netloc = parsed.netloc.rsplit("@", 1)[-1]
    safe_url = urlunsplit((parsed.scheme, safe_netloc, parsed.path, safe_query, ""))
    safe_path = parsed.path + (f"?{safe_query}" if safe_query else "")
    tls_version = str(getattr(flow.client_conn, "tls_version", "") or "")
    websocket = getattr(flow, "websocket", None) is not None or (
        response is not None and int(getattr(response, "status_code", 0)) == 101
    )
    include_content = phase in ("completed", "error")
    request_document = {
        "method": str(request.method).upper(),
        "url": safe_url,
        "scheme": str(request.scheme),
        "host": str(request.pretty_host),
        "path": safe_path,
        "http_version": str(request.http_version),
        "headers": _headers(request.headers, sensitive_headers),
        "query": query,
        "cookies": _cookies(_header_values(request.headers, "cookie")),
        "body": _body(request, body_limit, include_content, sensitive_fields),
    }
    response_document = None
    if response is not None:
        response_document = {
            "status_code": int(response.status_code),
            "status_message": str(getattr(response, "reason", "") or ""),
            "http_version": str(response.http_version),
            "headers": _headers(response.headers, sensitive_headers),
            "cookies": _cookies(_header_values(response.headers, "set-cookie")),
            "body": _body(response, body_limit, include_content, sensitive_fields),
        }
    duration_ms = None
    if started is not None and completed is not None:
        duration_ms = max(0, round((completed - started) * 1000))
    return {
        "schema_version": 1,
        "phase": phase,
        "id": flow_id,
        "connection_id": connection_id(flow),
        "device": dict(device) if device else None,
        "client_ip": client_ip,
        "client_port": client_port,
        "server_ip": server_ip,
        "server_port": server_port,
        "request": request_document,
        "response": response_document,
        "timing": {
            "started_at": utc_rfc3339(started),
            "completed_at": utc_rfc3339(completed),
            "duration_ms": duration_ms,
        },
        "tls": {"enabled": str(request.scheme).lower() == "https", "version": tls_version or None},
        "is_websocket": websocket,
        "error": str(getattr(error, "msg", error)) if error else None,
    }
