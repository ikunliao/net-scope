package dto

import "time"

type Certificate struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	FingerprintSHA256 string    `json:"fingerprintSha256"`
	SerialNumber      string    `json:"serialNumber,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	ValidFrom         time.Time `json:"validFrom"`
	ValidUntil        time.Time `json:"validUntil"`
	Status            string    `json:"status"`
}

type CertificateList struct {
	Items []Certificate `json:"items"`
}
