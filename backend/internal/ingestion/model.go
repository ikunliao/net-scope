package ingestion

import (
	"encoding/json"
	"time"
)

type Phase string

const (
	PhaseCreated   Phase = "created"
	PhaseUpdated   Phase = "updated"
	PhaseCompleted Phase = "completed"
	PhaseError     Phase = "error"
)

type Envelope struct {
	SchemaVersion int          `json:"schema_version"`
	Phase         Phase        `json:"phase"`
	ID            string       `json:"id"`
	ConnectionID  string       `json:"connection_id"`
	Device        *DeviceRef   `json:"device"`
	ClientIP      string       `json:"client_ip"`
	ClientPort    int          `json:"client_port"`
	ServerIP      string       `json:"server_ip"`
	ServerPort    int          `json:"server_port"`
	Request       *Request     `json:"request"`
	Response      *Response    `json:"response"`
	Timing        *Timing      `json:"timing"`
	TLS           *TLSMetadata `json:"tls"`
	IsWebSocket   bool         `json:"is_websocket"`
	Error         *string      `json:"error"`
}

type DeviceRef struct {
	MAC  *string `json:"mac"`
	IP   string  `json:"ip"`
	Name string  `json:"name"`
}

type Request struct {
	Method      string                     `json:"method"`
	URL         string                     `json:"url"`
	Scheme      string                     `json:"scheme"`
	Host        string                     `json:"host"`
	Path        string                     `json:"path"`
	HTTPVersion string                     `json:"http_version"`
	Headers     map[string]json.RawMessage `json:"headers"`
	Query       map[string]json.RawMessage `json:"query"`
	Cookies     map[string]string          `json:"cookies"`
	Body        *BodyMetadata              `json:"body"`
}

type Response struct {
	StatusCode    int                        `json:"status_code"`
	StatusMessage string                     `json:"status_message"`
	HTTPVersion   string                     `json:"http_version"`
	Headers       map[string]json.RawMessage `json:"headers"`
	Cookies       map[string]string          `json:"cookies"`
	Body          *BodyMetadata              `json:"body"`
}

type BodyMetadata struct {
	Size             int64   `json:"size"`
	ContentType      string  `json:"content_type"`
	CapturedSize     int64   `json:"captured_size"`
	Truncated        bool    `json:"truncated"`
	OmittedForSafety bool    `json:"omitted_for_safety"`
	ContentBase64    *string `json:"content_base64,omitempty"`
}

type Timing struct {
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	DurationMS  *int64     `json:"duration_ms"`
}

type TLSMetadata struct {
	Enabled bool    `json:"enabled"`
	Version *string `json:"version"`
}
