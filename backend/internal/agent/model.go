package agent

import "time"

type CaptureStatus string

const (
	CaptureInactive  CaptureStatus = "inactive"
	CaptureApplying  CaptureStatus = "applying"
	CaptureActive    CaptureStatus = "active"
	CaptureDisabling CaptureStatus = "disabling"
	CaptureFailed    CaptureStatus = "failed"
)

type Device struct {
	MAC        string       `json:"mac"`
	IP         string       `json:"ip"`
	Name       string       `json:"name"`
	Online     bool         `json:"online"`
	LastSeenAt time.Time    `json:"lastSeenAt"`
	Capture    CaptureState `json:"capture"`
}

type CaptureState struct {
	MAC                 string        `json:"mac"`
	IP                  string        `json:"ip"`
	Enabled             bool          `json:"enabled"`
	Status              CaptureStatus `json:"status"`
	FirewallRuleApplied bool          `json:"firewallRuleApplied"`
	ProxyReady          bool          `json:"proxyReady"`
	PolicyID            *string       `json:"policyId"`
	UpdatedAt           time.Time     `json:"updatedAt"`
	Error               *string       `json:"error"`
}

type ServiceHealth struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

type Health struct {
	Status    string        `json:"status"`
	MITM      ServiceHealth `json:"mitm"`
	Firewall  ServiceHealth `json:"firewall"`
	CheckedAt time.Time     `json:"checkedAt"`
}

type Problem struct {
	Type         string        `json:"type"`
	Title        string        `json:"title"`
	Status       int           `json:"status"`
	Detail       string        `json:"detail"`
	RequestID    string        `json:"requestId"`
	CaptureState *CaptureState `json:"captureState,omitempty"`
}
