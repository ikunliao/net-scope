package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/flow"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

type fakeFlowRepository struct {
	page   flow.Page
	detail flow.Detail
	err    error
	filter flow.Filter
	id     string
}

func (repository *fakeFlowRepository) List(_ context.Context, filter flow.Filter) (flow.Page, error) {
	repository.filter = filter
	return repository.page, repository.err
}
func (repository *fakeFlowRepository) Get(_ context.Context, id string) (flow.Detail, error) {
	repository.id = id
	return repository.detail, repository.err
}
func (repository *fakeFlowRepository) Delete(_ context.Context, id string) error {
	repository.id = id
	return repository.err
}

func TestFlowHandlerListParsesFilters(t *testing.T) {
	next := "cursor"
	repository := &fakeFlowRepository{page: flow.Page{Items: []flow.Summary{}, NextCursor: &next, HasMore: true}}
	recorder := httptest.NewRecorder()
	flowTestRouter(repository).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows?limit=25&deviceMac=aa:bb:cc:11:22:33&method=get&statusClass=2&host=example.com&from=2026-11-27T10:00:00Z&to=2026-11-27T11:00:00Z", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if repository.filter.Limit != 25 || repository.filter.DeviceMAC != "AA:BB:CC:11:22:33" || repository.filter.Method != "GET" || repository.filter.StatusClass != 2 || repository.filter.Host != "example.com" {
		t.Fatalf("filter = %#v", repository.filter)
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	page := body["page"].(map[string]any)
	if page["hasMore"] != true || page["nextCursor"] == nil {
		t.Fatalf("body = %#v", body)
	}
}

func TestFlowHandlerRejectsInvalidFilters(t *testing.T) {
	for _, query := range []string{"limit=201", "deviceMac=bad", "method=TRACE", "statusClass=9", "from=bad", "from=2026-11-27T11:00:00Z&to=2026-11-27T10:00:00Z"} {
		t.Run(query, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			flowTestRouter(&fakeFlowRepository{}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows?"+query, nil))
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d", recorder.Code)
			}
		})
	}
}

func TestFlowHandlerGetDeleteAndNotFound(t *testing.T) {
	id := "018f5f0e-7b2e-7000-8000-000000000001"
	started := time.Now().UTC()
	repository := &fakeFlowRepository{detail: flow.Detail{Summary: flow.Summary{ID: id, StartedAt: &started}}}
	router := flowTestRouter(repository)
	getRecorder := httptest.NewRecorder()
	router.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows/"+id, nil))
	if getRecorder.Code != http.StatusOK || repository.id != id {
		t.Fatalf("GET status = %d id=%s", getRecorder.Code, repository.id)
	}
	deleteRecorder := httptest.NewRecorder()
	router.ServeHTTP(deleteRecorder, httptest.NewRequest(http.MethodDelete, "/api/v1/flows/"+id, nil))
	if deleteRecorder.Code != http.StatusNoContent {
		t.Fatalf("DELETE status = %d", deleteRecorder.Code)
	}

	notFound := &fakeFlowRepository{err: flow.ErrNotFound}
	recorder := httptest.NewRecorder()
	flowTestRouter(notFound).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows/"+id, nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", recorder.Code)
	}
}

func TestFlowHandlerHidesRepositoryErrors(t *testing.T) {
	recorder := httptest.NewRecorder()
	flowTestRouter(&fakeFlowRepository{err: errors.New("database path secret")}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows", nil))
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "database path secret") {
		t.Fatalf("response = %s", recorder.Body.String())
	}
}

func TestFlowHandlerMapsInvalidCursor(t *testing.T) {
	recorder := httptest.NewRecorder()
	flowTestRouter(&fakeFlowRepository{err: flow.ErrInvalidCursor}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/flows?cursor=bad", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func flowTestRouter(repository FlowRepository) http.Handler {
	router := chi.NewRouter()
	router.Use(appmiddleware.RequestID)
	router.Mount("/api/v1/flows", NewFlowHandler(repository).Routes())
	return router
}
