package ingestion

import (
	"encoding/json"
	"time"
)

func validEnvelope(phase Phase) Envelope {
	started := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	request := &Request{
		Method: "GET", URL: "https://example.com/path?q=1", Scheme: "https", Host: "example.com", Path: "/path?q=1", HTTPVersion: "HTTP/2",
		Headers: map[string]json.RawMessage{"Accept": json.RawMessage("\"application/json\"")},
		Query:   map[string]json.RawMessage{"q": json.RawMessage("\"1\"")},
		Cookies: map[string]string{},
		Body:    &BodyMetadata{ContentType: ""},
	}
	envelope := Envelope{
		SchemaVersion: 1,
		Phase:         phase,
		ID:            "018f5f0e-7b2e-7000-8000-000000000001",
		ConnectionID:  "connection-1",
		ClientIP:      "192.168.100.105",
		ClientPort:    51822,
		ServerIP:      "93.184.216.34",
		ServerPort:    443,
		Request:       request,
		Timing:        &Timing{StartedAt: &started},
		TLS:           &TLSMetadata{Enabled: true},
	}
	if phase == PhaseUpdated || phase == PhaseCompleted {
		envelope.Response = &Response{
			StatusCode: 200, HTTPVersion: "HTTP/2", Headers: map[string]json.RawMessage{}, Cookies: map[string]string{}, Body: &BodyMetadata{},
		}
	}
	if phase == PhaseError {
		message := "upstream connection failed"
		envelope.Error = &message
	}
	return envelope
}
