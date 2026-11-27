package response

import (
	"encoding/json"
	"net/http"

	"github.com/ikunliao/net-scope/backend/internal/api/dto"
)

type Problem struct {
	Type         string            `json:"type"`
	Title        string            `json:"title"`
	Status       int               `json:"status"`
	Detail       string            `json:"detail,omitempty"`
	Instance     string            `json:"instance,omitempty"`
	RequestID    string            `json:"requestId,omitempty"`
	CaptureState *dto.CaptureState `json:"captureState,omitempty"`
	Errors       []FieldError      `json:"errors,omitempty"`
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func WriteProblem(writer http.ResponseWriter, problem Problem) {
	if problem.Type == "" {
		problem.Type = "about:blank"
	}
	if problem.Status == 0 {
		problem.Status = http.StatusInternalServerError
	}
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(problem.Status)
	_ = json.NewEncoder(writer).Encode(problem)
}
