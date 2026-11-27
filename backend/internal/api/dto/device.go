package dto

import "time"

type Device struct {
	MAC        string       `json:"mac"`
	IP         string       `json:"ip"`
	Name       string       `json:"name"`
	Online     bool         `json:"online"`
	Type       string       `json:"type"`
	LastSeenAt *time.Time   `json:"lastSeenAt,omitempty"`
	Capture    CaptureState `json:"capture"`
}

type DeviceList struct {
	Items []Device   `json:"items"`
	Page  CursorPage `json:"page"`
}

type CursorPage struct {
	NextCursor *string `json:"nextCursor,omitempty"`
	HasMore    bool    `json:"hasMore"`
}

type CaptureState struct {
	MAC                 string    `json:"mac"`
	IP                  string    `json:"ip"`
	Enabled             bool      `json:"enabled"`
	Status              string    `json:"status"`
	FirewallRuleApplied bool      `json:"firewallRuleApplied"`
	ProxyReady          bool      `json:"proxyReady"`
	PolicyID            *string   `json:"policyId"`
	UpdatedAt           time.Time `json:"updatedAt"`
	Error               *string   `json:"error,omitempty"`
}
