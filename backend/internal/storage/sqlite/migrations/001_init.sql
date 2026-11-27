CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS flows (
    id TEXT PRIMARY KEY,
    schema_version INTEGER NOT NULL,
    current_phase TEXT NOT NULL,
    phase_rank INTEGER NOT NULL,
    terminal_phase TEXT,
    connection_id TEXT NOT NULL,
    device_mac TEXT,
    device_ip TEXT,
    client_ip TEXT NOT NULL,
    client_port INTEGER NOT NULL,
    server_ip TEXT,
    server_port INTEGER,
    method TEXT NOT NULL,
    url TEXT NOT NULL,
    host TEXT NOT NULL,
    path TEXT NOT NULL,
    protocol TEXT NOT NULL,
    status_code INTEGER,
    content_type TEXT,
    request_headers_json TEXT NOT NULL,
    request_query_json TEXT NOT NULL,
    response_headers_json TEXT,
    request_size INTEGER NOT NULL,
    response_size INTEGER,
    duration_ms INTEGER,
    started_at TEXT,
    completed_at TEXT,
    sort_time TEXT NOT NULL,
    error TEXT,
    received_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS flow_events (
    flow_id TEXT NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
    phase TEXT NOT NULL,
    digest BLOB NOT NULL,
    received_at TEXT NOT NULL,
    PRIMARY KEY (flow_id, phase)
);

CREATE TABLE IF NOT EXISTS flow_bodies (
    flow_id TEXT NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
    direction TEXT NOT NULL CHECK (direction IN ('request', 'response')),
    size INTEGER NOT NULL,
    captured_size INTEGER NOT NULL,
    content_type TEXT NOT NULL,
    truncated INTEGER NOT NULL,
    omitted_for_safety INTEGER NOT NULL,
    storage_key TEXT,
    PRIMARY KEY (flow_id, direction)
);

CREATE INDEX IF NOT EXISTS idx_flows_sort ON flows(sort_time DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_flows_device_mac ON flows(device_mac, sort_time DESC);
CREATE INDEX IF NOT EXISTS idx_flows_method ON flows(method, sort_time DESC);
CREATE INDEX IF NOT EXISTS idx_flows_host ON flows(host, sort_time DESC);
CREATE INDEX IF NOT EXISTS idx_flows_status ON flows(status_code, sort_time DESC);
CREATE INDEX IF NOT EXISTS idx_flows_started_at ON flows(started_at);
