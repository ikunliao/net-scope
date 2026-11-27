package certificate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ikunliao/net-scope/backend/internal/api/dto"
)

const maxCertificateBytes int64 = 1 << 20

var ErrNotFound = errors.New("CA certificate not found")

type Document struct {
	Bytes       []byte
	ContentType string
	Extension   string
}

type Service struct {
	path string
	now  func() time.Time
}

func NewService(path string) *Service {
	return &Service{path: path, now: time.Now}
}

func (service *Service) List(ctx context.Context) ([]dto.Certificate, error) {
	metadata, _, err := service.load(ctx)
	if errors.Is(err, ErrNotFound) {
		return []dto.Certificate{}, nil
	}
	if err != nil {
		return nil, err
	}
	return []dto.Certificate{metadata}, nil
}

func (service *Service) Download(ctx context.Context) (Document, error) {
	_, document, err := service.load(ctx)
	return document, err
}

func (service *Service) load(ctx context.Context) (dto.Certificate, Document, error) {
	if err := ctx.Err(); err != nil {
		return dto.Certificate{}, Document{}, err
	}
	file, err := os.Open(service.path)
	if errors.Is(err, os.ErrNotExist) {
		return dto.Certificate{}, Document{}, ErrNotFound
	}
	if err != nil {
		return dto.Certificate{}, Document{}, fmt.Errorf("open CA certificate: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxCertificateBytes+1))
	if err != nil {
		return dto.Certificate{}, Document{}, fmt.Errorf("read CA certificate: %w", err)
	}
	if int64(len(data)) > maxCertificateBytes {
		return dto.Certificate{}, Document{}, fmt.Errorf("CA certificate exceeds %d bytes", maxCertificateBytes)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return dto.Certificate{}, Document{}, errors.New("CA certificate is empty")
	}

	der, contentType, extension, err := publicCertificateDER(data)
	if err != nil {
		return dto.Certificate{}, Document{}, err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return dto.Certificate{}, Document{}, fmt.Errorf("parse CA certificate: %w", err)
	}
	if !parsed.IsCA || !parsed.BasicConstraintsValid {
		return dto.Certificate{}, Document{}, errors.New("configured certificate is not a valid CA certificate")
	}

	fingerprintBytes := sha256.Sum256(parsed.Raw)
	fingerprint := strings.ToUpper(hex.EncodeToString(fingerprintBytes[:]))
	name := strings.TrimSpace(parsed.Subject.CommonName)
	if name == "" {
		name = strings.TrimSpace(parsed.Subject.String())
	}
	if name == "" {
		name = "NetScope CA"
	}
	status := "valid"
	now := service.now().UTC()
	if now.After(parsed.NotAfter) {
		status = "expired"
	} else if now.Add(30 * 24 * time.Hour).After(parsed.NotAfter) {
		status = "expiring"
	}
	metadata := dto.Certificate{
		ID:                strings.ToLower(hex.EncodeToString(fingerprintBytes[:])),
		Name:              name,
		FingerprintSHA256: colonFingerprint(fingerprint),
		SerialNumber:      strings.ToUpper(parsed.SerialNumber.Text(16)),
		CreatedAt:         parsed.NotBefore.UTC(),
		ValidFrom:         parsed.NotBefore.UTC(),
		ValidUntil:        parsed.NotAfter.UTC(),
		Status:            status,
	}
	return metadata, Document{Bytes: data, ContentType: contentType, Extension: extension}, nil
}

func publicCertificateDER(data []byte) ([]byte, string, string, error) {
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("-----BEGIN")) {
		block, rest := pem.Decode(trimmed)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil, "", "", errors.New("CA file must contain a public CERTIFICATE PEM block")
		}
		if len(bytes.TrimSpace(rest)) != 0 {
			return nil, "", "", errors.New("CA file must contain exactly one public certificate and no private key")
		}
		return block.Bytes, "application/x-pem-file", "pem", nil
	}
	if _, err := x509.ParseCertificate(trimmed); err != nil {
		return nil, "", "", fmt.Errorf("CA file is neither a public PEM nor DER certificate: %w", err)
	}
	return trimmed, "application/x-x509-ca-cert", "cer", nil
}

func colonFingerprint(value string) string {
	parts := make([]string, 0, len(value)/2)
	for index := 0; index < len(value); index += 2 {
		parts = append(parts, value[index:index+2])
	}
	return strings.Join(parts, ":")
}
