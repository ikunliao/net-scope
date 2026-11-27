package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/api/dto"
	"github.com/ikunliao/net-scope/backend/internal/certificate"
)

type fakeCertificateService struct {
	items    []dto.Certificate
	document certificate.Document
	err      error
}

func (service *fakeCertificateService) List(context.Context) ([]dto.Certificate, error) {
	return service.items, service.err
}

func (service *fakeCertificateService) Download(context.Context) (certificate.Document, error) {
	return service.document, service.err
}

func TestCertificateDownloadReturnsOnlyConfiguredDocument(t *testing.T) {
	service := &fakeCertificateService{document: certificate.Document{
		Bytes:       []byte("-----BEGIN CERTIFICATE-----\ntest\n-----END CERTIFICATE-----\n"),
		ContentType: "application/x-pem-file",
		Extension:   "pem",
	}}
	recorder := httptest.NewRecorder()
	certificateTestRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/certificates/ca", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Disposition") != `attachment; filename="netscope-ca-cert.pem"` {
		t.Fatalf("Content-Disposition = %q", recorder.Header().Get("Content-Disposition"))
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", recorder.Header().Get("Cache-Control"))
	}
}

func TestMissingCertificateReturns404(t *testing.T) {
	service := &fakeCertificateService{err: certificate.ErrNotFound}
	recorder := httptest.NewRecorder()
	certificateTestRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/certificates/ca", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestCertificateReadErrorReturns503(t *testing.T) {
	service := &fakeCertificateService{err: errors.New("permission denied")}
	recorder := httptest.NewRecorder()
	certificateTestRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/certificates", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func certificateTestRouter(service CertificateService) http.Handler {
	router := chi.NewRouter()
	router.Mount("/api/v1/certificates", NewCertificateHandler(service).Routes())
	return router
}
