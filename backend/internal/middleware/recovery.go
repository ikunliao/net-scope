package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/ikunliao/net-scope/backend/internal/api/response"
)

func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					requestID := RequestIDFromContext(request.Context())
					logger.Error("request panic recovered",
						"request_id", requestID,
						"method", request.Method,
						"path", request.URL.Path,
						"panic", recovered,
						"stack", string(debug.Stack()),
					)
					response.WriteProblem(writer, response.Problem{
						Title:     "Internal Server Error",
						Status:    http.StatusInternalServerError,
						Detail:    "The server could not complete the request.",
						Instance:  request.URL.Path,
						RequestID: requestID,
					})
				}
			}()
			next.ServeHTTP(writer, request)
		})
	}
}
