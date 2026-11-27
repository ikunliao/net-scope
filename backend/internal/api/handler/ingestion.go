package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/ikunliao/net-scope/backend/internal/api/response"
	"github.com/ikunliao/net-scope/backend/internal/ingestion"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

type FlowAcceptor interface {
	Accept(context.Context, ingestion.Envelope) (ingestion.Result, error)
}

type IngestionHandler struct {
	acceptor        FlowAcceptor
	maxRequestBytes int64
}

func NewIngestionHandler(acceptor FlowAcceptor, maxRequestBytes int64) *IngestionHandler {
	return &IngestionHandler{acceptor: acceptor, maxRequestBytes: maxRequestBytes}
}

func (handler *IngestionHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		handler.writeProblem(writer, request, http.StatusMethodNotAllowed, "Method Not Allowed", "Only POST is supported.", nil)
		return
	}
	if !isLoopbackRequest(request.RemoteAddr) {
		handler.writeProblem(writer, request, http.StatusForbidden, "Local access only", "The ingestion endpoint only accepts loopback clients.", nil)
		return
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(request.Header.Get("Content-Type"), ";")[0]))
	if mediaType != "application/json" {
		handler.writeProblem(writer, request, http.StatusUnsupportedMediaType, "Unsupported media type", "Content-Type must be application/json.", nil)
		return
	}

	reader := http.MaxBytesReader(writer, request.Body, handler.maxRequestBytes)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var envelope ingestion.Envelope
	if err := decoder.Decode(&envelope); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "request body too large") {
			status = http.StatusRequestEntityTooLarge
		}
		handler.writeProblem(writer, request, status, "Invalid Flow envelope", safeDecodeError(err), nil)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid Flow envelope", "The request body must contain one JSON object.", nil)
		return
	}
	result, err := handler.acceptor.Accept(request.Context(), envelope)
	if err != nil {
		switch {
		case isValidationError(err):
			var validationErrors ingestion.ValidationErrors
			_ = errors.As(err, &validationErrors)
			fields := make([]response.FieldError, 0, len(validationErrors))
			for _, item := range validationErrors {
				fields = append(fields, response.FieldError{Field: item.Field, Message: item.Message})
			}
			handler.writeProblem(writer, request, http.StatusUnprocessableEntity, "Invalid Flow envelope", err.Error(), fields)
		case errors.Is(err, ingestion.ErrConflict):
			handler.writeProblem(writer, request, http.StatusConflict, "Conflicting Flow event", err.Error(), nil)
		case errors.Is(err, ingestion.ErrCapacity):
			handler.writeProblem(writer, request, http.StatusServiceUnavailable, "Ingestion temporarily unavailable", err.Error(), nil)
		default:
			handler.writeProblem(writer, request, http.StatusInternalServerError, "Flow ingestion failed", "The Flow event could not be accepted.", nil)
		}
		return
	}
	status := http.StatusAccepted
	if result.Duplicate {
		status = http.StatusOK
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(result)
}

func isValidationError(err error) bool {
	var validationErrors ingestion.ValidationErrors
	return errors.As(err, &validationErrors)
}

func (handler *IngestionHandler) writeProblem(writer http.ResponseWriter, request *http.Request, status int, title, detail string, fields []response.FieldError) {
	response.WriteProblem(writer, response.Problem{
		Title:     title,
		Status:    status,
		Detail:    detail,
		Instance:  request.URL.Path,
		RequestID: appmiddleware.RequestIDFromContext(request.Context()),
		Errors:    fields,
	})
}

func isLoopbackRequest(remoteAddress string) bool {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		host = strings.Trim(remoteAddress, "[]")
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

func safeDecodeError(err error) string {
	var syntaxError *json.SyntaxError
	var typeError *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntaxError):
		return fmt.Sprintf("Malformed JSON near byte %d.", syntaxError.Offset)
	case errors.As(err, &typeError):
		return fmt.Sprintf("Field %q has an invalid JSON type.", typeError.Field)
	case strings.Contains(err.Error(), "unknown field"):
		return err.Error()
	case strings.Contains(err.Error(), "request body too large"):
		return "The request body exceeds the configured size limit."
	case errors.Is(err, io.EOF):
		return "The request body is empty."
	default:
		return "The request body is not a valid Flow envelope."
	}
}
