package ingestion

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestValidateAcceptsMitmPhases(t *testing.T) {
	for _, phase := range []Phase{PhaseCreated, PhaseUpdated, PhaseCompleted, PhaseError} {
		t.Run(string(phase), func(t *testing.T) {
			if err := Validate(validEnvelope(phase), 2<<20); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}

func TestValidateBodyBase64AndLimit(t *testing.T) {
	envelope := validEnvelope(PhaseCompleted)
	content := base64.StdEncoding.EncodeToString([]byte{0, 1, 2, 3})
	envelope.Response.Body = &BodyMetadata{Size: 8, CapturedSize: 4, Truncated: true, ContentBase64: &content}
	if err := Validate(envelope, 4); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	envelope.Response.Body.CapturedSize = 3
	if err := Validate(envelope, 4); err == nil {
		t.Fatal("Validate() error = nil")
	}
}

func TestValidateRejectsMissingRequiredObjectsAndUnknownSchema(t *testing.T) {
	envelope := validEnvelope(PhaseCreated)
	envelope.SchemaVersion = 2
	envelope.Request = nil
	envelope.Timing = nil
	envelope.TLS = nil
	err := Validate(envelope, 1024)
	var validationErrors ValidationErrors
	if !errors.As(err, &validationErrors) || len(validationErrors) < 4 {
		t.Fatalf("error = %#v", err)
	}
}

func TestValidateAllowsUnknownDeviceAndMissingServerConnection(t *testing.T) {
	envelope := validEnvelope(PhaseError)
	envelope.Device = nil
	envelope.ServerIP = ""
	envelope.ServerPort = 0
	if err := Validate(envelope, 1024); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}
