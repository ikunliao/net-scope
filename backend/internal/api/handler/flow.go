package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/api/response"
	"github.com/ikunliao/net-scope/backend/internal/flow"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

type FlowRepository interface {
	List(context.Context, flow.Filter) (flow.Page, error)
	Get(context.Context, string) (flow.Detail, error)
	Delete(context.Context, string) error
}

type FlowHandler struct{ repository FlowRepository }

func NewFlowHandler(repository FlowRepository) *FlowHandler {
	return &FlowHandler{repository: repository}
}
func (handler *FlowHandler) Routes() chi.Router {
	router := chi.NewRouter()
	router.Get("/", handler.list)
	router.Get("/{id}", handler.get)
	router.Delete("/{id}", handler.delete)
	return router
}

func (handler *FlowHandler) list(writer http.ResponseWriter, request *http.Request) {
	filter, err := parseFlowFilter(request)
	if err != nil {
		handler.problem(writer, request, http.StatusBadRequest, "Invalid request parameters", err.Error())
		return
	}
	page, err := handler.repository.List(request.Context(), filter)
	if errors.Is(err, flow.ErrInvalidCursor) {
		handler.problem(writer, request, http.StatusBadRequest, "Invalid cursor", "cursor is invalid or expired.")
		return
	}
	if err != nil {
		handler.problem(writer, request, http.StatusInternalServerError, "Flow query failed", "The Flow list could not be loaded.")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": page.Items, "page": map[string]any{"nextCursor": page.NextCursor, "hasMore": page.HasMore}})
}
func (handler *FlowHandler) get(writer http.ResponseWriter, request *http.Request) {
	id := chi.URLParam(request, "id")
	if !uuidPattern.MatchString(id) {
		handler.problem(writer, request, http.StatusBadRequest, "Invalid Flow ID", "id must be a UUID.")
		return
	}
	detail, err := handler.repository.Get(request.Context(), id)
	if errors.Is(err, flow.ErrNotFound) {
		handler.problem(writer, request, http.StatusNotFound, "Flow not found", "The requested Flow does not exist.")
		return
	}
	if err != nil {
		handler.problem(writer, request, http.StatusInternalServerError, "Flow query failed", "The Flow could not be loaded.")
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}
func (handler *FlowHandler) delete(writer http.ResponseWriter, request *http.Request) {
	id := chi.URLParam(request, "id")
	if !uuidPattern.MatchString(id) {
		handler.problem(writer, request, http.StatusBadRequest, "Invalid Flow ID", "id must be a UUID.")
		return
	}
	err := handler.repository.Delete(request.Context(), id)
	if errors.Is(err, flow.ErrNotFound) {
		handler.problem(writer, request, http.StatusNotFound, "Flow not found", "The requested Flow does not exist.")
		return
	}
	if err != nil {
		handler.problem(writer, request, http.StatusInternalServerError, "Flow deletion failed", "The Flow could not be deleted.")
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
func (handler *FlowHandler) problem(writer http.ResponseWriter, request *http.Request, status int, title, detail string) {
	response.WriteProblem(writer, response.Problem{Title: title, Status: status, Detail: detail, Instance: request.URL.Path, RequestID: appmiddleware.RequestIDFromContext(request.Context())})
}

func parseFlowFilter(request *http.Request) (flow.Filter, error) {
	values := request.URL.Query()
	filter := flow.Filter{Limit: 50, Cursor: values.Get("cursor"), DeviceMAC: strings.ToUpper(values.Get("deviceMac")), Method: strings.ToUpper(values.Get("method")), Host: values.Get("host")}
	if raw := values.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 200 {
			return filter, errors.New("limit must be between 1 and 200")
		}
		filter.Limit = value
	}
	if filter.DeviceMAC != "" && !macPattern.MatchString(filter.DeviceMAC) {
		return filter, errors.New("deviceMac is invalid")
	}
	if filter.Method != "" && !httpMethod(filter.Method) {
		return filter, errors.New("method is invalid")
	}
	if raw := values.Get("statusClass"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 2 || value > 5 {
			return filter, errors.New("statusClass must be 2, 3, 4, or 5")
		}
		filter.StatusClass = value
	}
	if raw := values.Get("from"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return filter, errors.New("from must be RFC3339")
		}
		filter.From = &value
	}
	if raw := values.Get("to"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return filter, errors.New("to must be RFC3339")
		}
		filter.To = &value
	}
	if filter.From != nil && filter.To != nil && filter.To.Before(*filter.From) {
		return filter, errors.New("to must not be earlier than from")
	}
	return filter, nil
}
func httpMethod(value string) bool {
	switch value {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		return true
	}
	return false
}
