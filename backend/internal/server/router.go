package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/api/handler"
	"github.com/ikunliao/net-scope/backend/internal/api/response"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

func NewRouter(logger *slog.Logger, deviceHandler *handler.DeviceHandler, ingestionHandler *handler.IngestionHandler, flowHandler *handler.FlowHandler, websocketHandler http.Handler, certificateHandlers ...*handler.CertificateHandler) http.Handler {
	router := chi.NewRouter()
	router.Use(appmiddleware.RequestID)
	router.Use(appmiddleware.AccessLog(logger))
	router.Use(appmiddleware.Recoverer(logger))
	router.Get("/healthz", healthHandler)
	if deviceHandler != nil {
		router.Mount("/api/v1/devices", deviceHandler.Routes())
	}
	if ingestionHandler != nil {
		router.Handle("/internal/v1/flows", ingestionHandler)
	}
	if flowHandler != nil {
		router.Mount("/api/v1/flows", flowHandler.Routes())
	}
	if websocketHandler != nil {
		router.Method(http.MethodGet, "/api/v1/ws", websocketHandler)
	}
	if len(certificateHandlers) > 0 && certificateHandlers[0] != nil {
		router.Mount("/api/v1/certificates", certificateHandlers[0].Routes())
	}

	router.NotFound(func(writer http.ResponseWriter, request *http.Request) {
		writeRouteProblem(writer, request, http.StatusNotFound, "Not Found", "The requested resource does not exist.")
	})
	router.MethodNotAllowed(func(writer http.ResponseWriter, request *http.Request) {
		writeRouteProblem(writer, request, http.StatusMethodNotAllowed, "Method Not Allowed", "The requested method is not supported for this resource.")
	})
	return router
}

func writeRouteProblem(writer http.ResponseWriter, request *http.Request, status int, title, detail string) {
	response.WriteProblem(writer, response.Problem{
		Title:     title,
		Status:    status,
		Detail:    detail,
		Instance:  request.URL.Path,
		RequestID: appmiddleware.RequestIDFromContext(request.Context()),
	})
}

type healthResponse struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	CheckedAt time.Time `json:"checkedAt"`
}

func healthHandler(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(healthResponse{
		Status:    "ok",
		Service:   "netscope-backend",
		CheckedAt: time.Now().UTC(),
	})
}
