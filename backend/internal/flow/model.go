package flow

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("Flow not found")
	ErrInvalidCursor = errors.New("invalid Flow cursor")
)

type Summary struct {
	ID           string     `json:"id"`
	DeviceMAC    *string    `json:"deviceMac"`
	DeviceIP     string     `json:"deviceIp"`
	ClientIP     string     `json:"clientIp"`
	Method       string     `json:"method"`
	URL          string     `json:"url"`
	Host         string     `json:"host"`
	Path         string     `json:"path"`
	StatusCode   *int       `json:"statusCode"`
	ContentType  *string    `json:"contentType"`
	RequestSize  int64      `json:"requestSize"`
	ResponseSize *int64     `json:"responseSize"`
	DurationMS   *int64     `json:"durationMs"`
	StartedAt    *time.Time `json:"startedAt"`
	CompletedAt  *time.Time `json:"completedAt"`
	Protocol     string     `json:"protocol"`
	Phase        string     `json:"phase"`
	Error        *string    `json:"error"`
}

type Detail struct {
	Summary
	Request  RequestMessage   `json:"request"`
	Response *ResponseMessage `json:"response"`
}

type RequestMessage struct {
	Headers map[string]json.RawMessage `json:"headers"`
	Query   map[string]json.RawMessage `json:"query"`
	Body    *Body                      `json:"body,omitempty"`
}

type ResponseMessage struct {
	Headers    map[string]json.RawMessage `json:"headers"`
	Body       *Body                      `json:"body,omitempty"`
	DurationMS *int64                     `json:"durationMs,omitempty"`
}

type Body struct {
	Encoding  string  `json:"encoding"`
	Value     *string `json:"value,omitempty"`
	Truncated bool    `json:"truncated"`
	Size      int64   `json:"size"`
}

type Filter struct {
	Cursor      string
	Limit       int
	DeviceMAC   string
	Method      string
	StatusClass int
	Host        string
	From        *time.Time
	To          *time.Time
}

type Page struct {
	Items      []Summary
	NextCursor *string
	HasMore    bool
}

type Repository interface {
	List(context.Context, Filter) (Page, error)
	Get(context.Context, string) (Detail, error)
	Delete(context.Context, string) error
}
