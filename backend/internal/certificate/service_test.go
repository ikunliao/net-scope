package certificate

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServiceReturnsPublicCAMetadataAndDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mitmproxy-ca-cert.pem")
	writeTestCA(t, path, false)
	service := NewService(path)
	service.now = func() time.Time { return time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC) }

	items, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "NetScope Test CA" || items[0].Status != "valid" {
		t.Fatalf("items = %#v", items)
	}
	if len(items[0].FingerprintSHA256) != 95 {
		t.Fatalf("fingerprint = %q", items[0].FingerprintSHA256)
	}
	document, err := service.Download(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if document.ContentType != "application/x-pem-file" || document.Extension != "pem" {
		t.Fatalf("document = %#v", document)
	}
}

func TestServiceRejectsCertificateFileContainingPrivateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unsafe.pem")
	writeTestCA(t, path, true)
	_, err := NewService(path).Download(context.Background())
	if err == nil {
		t.Fatal("Download() error = nil")
	}
}

func TestServiceReportsMissingCertificate(t *testing.T) {
	_, err := NewService(filepath.Join(t.TempDir(), "missing.pem")).Download(context.Background())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v", err)
	}
}

func writeTestCA(t *testing.T, path string, includePrivateKey bool) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	notBefore := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: "NetScope Test CA"},
		NotBefore:             notBefore,
		NotAfter:              notBefore.AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if includePrivateKey {
		data = append(data, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})...)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
