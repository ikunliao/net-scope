package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/api/dto"
	"github.com/ikunliao/net-scope/backend/internal/api/response"
	"github.com/ikunliao/net-scope/backend/internal/certificate"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

type CertificateService interface {
	List(context.Context) ([]dto.Certificate, error)
	Download(context.Context) (certificate.Document, error)
}

type CertificateHandler struct {
	certificates CertificateService
}

func NewCertificateHandler(certificates CertificateService) *CertificateHandler {
	return &CertificateHandler{certificates: certificates}
}

func (handler *CertificateHandler) Routes() chi.Router {
	router := chi.NewRouter()
	router.Get("/", handler.list)
	router.Get("/ca", handler.downloadCA)
	return router
}

func (handler *CertificateHandler) list(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.certificates.List(request.Context())
	if err != nil {
		handler.problem(writer, request, http.StatusServiceUnavailable, "CA certificate unavailable", err.Error())
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(dto.CertificateList{Items: items})
}

func (handler *CertificateHandler) downloadCA(writer http.ResponseWriter, request *http.Request) {
	document, err := handler.certificates.Download(request.Context())
	if err != nil {
		if errors.Is(err, certificate.ErrNotFound) {
			handler.problem(writer, request, http.StatusNotFound, "CA certificate not found", "The public mitmproxy CA certificate has not been generated yet.")
			return
		}
		handler.problem(writer, request, http.StatusServiceUnavailable, "CA certificate unavailable", err.Error())
		return
	}
	filename := "netscope-ca-cert." + document.Extension
	writer.Header().Set("Content-Type", document.ContentType)
	writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	writer.Header().Set("Content-Length", strconv.Itoa(len(document.Bytes)))
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(document.Bytes)
}

func (handler *CertificateHandler) problem(writer http.ResponseWriter, request *http.Request, status int, title, detail string) {
	response.WriteProblem(writer, response.Problem{
		Title:     title,
		Status:    status,
		Detail:    detail,
		Instance:  request.URL.Path,
		RequestID: appmiddleware.RequestIDFromContext(request.Context()),
	})
}
