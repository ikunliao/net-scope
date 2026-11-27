package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikunliao/net-scope/backend/internal/agent"
	"github.com/ikunliao/net-scope/backend/internal/api/dto"
	"github.com/ikunliao/net-scope/backend/internal/api/response"
	appmiddleware "github.com/ikunliao/net-scope/backend/internal/middleware"
)

const (
	defaultDeviceLimit = 50
	maxDeviceLimit     = 200
)

var macPattern = regexp.MustCompile(`^[0-9A-F]{2}(:[0-9A-F]{2}){5}$`)
var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type DeviceService interface {
	List(context.Context) ([]dto.Device, error)
	EnableCapture(context.Context, string) (dto.CaptureState, error)
	DisableCapture(context.Context, string) (dto.CaptureState, error)
}

type EventPublisher interface {
	Publish(eventType string, payload any)
}

type DeviceHandler struct {
	devices   DeviceService
	publisher EventPublisher
}

func NewDeviceHandler(devices DeviceService, publishers ...EventPublisher) *DeviceHandler {
	handler := &DeviceHandler{devices: devices}
	if len(publishers) > 0 {
		handler.publisher = publishers[0]
	}
	return handler
}

func (handler *DeviceHandler) Routes() chi.Router {
	router := chi.NewRouter()
	router.Get("/", handler.list)
	router.Post("/{mac}/capture", handler.enableCapture)
	router.Delete("/{mac}/capture", handler.disableCapture)
	return router
}

func (handler *DeviceHandler) list(writer http.ResponseWriter, request *http.Request) {
	query, err := parseDeviceQuery(request)
	if err != nil {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid request parameters", err.Error(), nil)
		return
	}
	devices, err := handler.devices.List(request.Context())
	if err != nil {
		handler.writeProblem(writer, request, http.StatusServiceUnavailable, "Host Agent unavailable", err.Error(), nil)
		return
	}

	filtered := filterDevices(devices, query)
	if query.offset > len(filtered) {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid cursor", "cursor is outside the current result set", nil)
		return
	}
	end := min(query.offset+query.limit, len(filtered))
	page := dto.CursorPage{HasMore: end < len(filtered)}
	if page.HasMore {
		next := encodeCursor(end)
		page.NextCursor = &next
	}
	writeJSON(writer, http.StatusOK, dto.DeviceList{Items: filtered[query.offset:end], Page: page})
}

func (handler *DeviceHandler) enableCapture(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel, mac, ok := handler.captureContext(writer, request)
	if !ok {
		return
	}
	defer cancel()
	state, err := handler.devices.EnableCapture(ctx, mac)
	if handler.publisher != nil && state.MAC != "" {
		handler.publisher.Publish("capture.state_changed", state)
	}
	handler.capture(writer, request, state, err)
}

func (handler *DeviceHandler) disableCapture(writer http.ResponseWriter, request *http.Request) {
	mac, err := captureMAC(request)
	if err != nil {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid MAC address", err.Error(), nil)
		return
	}
	state, err := handler.devices.DisableCapture(request.Context(), mac)
	if handler.publisher != nil && state.MAC != "" {
		handler.publisher.Publish("capture.state_changed", state)
	}
	handler.capture(writer, request, state, err)
}

func (handler *DeviceHandler) captureContext(writer http.ResponseWriter, request *http.Request) (context.Context, context.CancelFunc, string, bool) {
	mac, err := captureMAC(request)
	if err != nil {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid MAC address", err.Error(), nil)
		return nil, func() {}, "", false
	}
	var body struct {
		PolicyID      string `json:"policyId"`
		WaitTimeoutMS int    `json:"waitTimeoutMs"`
	}
	if request.Body != nil && request.ContentLength != 0 {
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid request body", err.Error(), nil)
			return nil, func() {}, "", false
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid request body", "request body must contain one JSON object", nil)
			return nil, func() {}, "", false
		}
	}
	if body.PolicyID != "" {
		handler.writeProblem(writer, request, http.StatusConflict, "Capture policy is not supported", "Host Agent does not yet support policy selection", nil)
		return nil, func() {}, "", false
	}
	if body.WaitTimeoutMS == 0 {
		ctx, cancel := context.WithTimeout(request.Context(), 10*time.Second)
		return ctx, cancel, mac, true
	}
	if body.WaitTimeoutMS < 1000 || body.WaitTimeoutMS > 30000 {
		handler.writeProblem(writer, request, http.StatusBadRequest, "Invalid wait timeout", "waitTimeoutMs must be between 1000 and 30000", nil)
		return nil, func() {}, "", false
	}
	ctx, cancel := context.WithTimeout(request.Context(), time.Duration(body.WaitTimeoutMS)*time.Millisecond)
	return ctx, cancel, mac, true
}

func captureMAC(request *http.Request) (string, error) {
	mac, err := url.PathUnescape(chi.URLParam(request, "mac"))
	if err != nil {
		return "", errors.New("mac path parameter is not valid URL encoding")
	}
	mac = strings.ToUpper(mac)
	if !macPattern.MatchString(mac) {
		return "", errors.New("mac must use the AA:BB:CC:11:22:33 format")
	}
	return mac, nil
}

func (handler *DeviceHandler) capture(writer http.ResponseWriter, request *http.Request, state dto.CaptureState, err error) {
	if err == nil {
		writeJSON(writer, http.StatusOK, state)
		return
	}
	status := http.StatusServiceUnavailable
	title := "Capture state did not converge"
	var upstream *agent.HTTPError
	if errors.As(err, &upstream) && upstream.StatusCode == http.StatusNotFound {
		status = http.StatusNotFound
		title = "Device not found"
	}
	var captureState *dto.CaptureState
	if state.MAC != "" {
		captureState = &state
	}
	handler.writeProblem(writer, request, status, title, err.Error(), captureState)
}

func (handler *DeviceHandler) writeProblem(writer http.ResponseWriter, request *http.Request, status int, title, detail string, captureState *dto.CaptureState) {
	response.WriteProblem(writer, response.Problem{
		Title:        title,
		Status:       status,
		Detail:       detail,
		Instance:     request.URL.Path,
		RequestID:    appmiddleware.RequestIDFromContext(request.Context()),
		CaptureState: captureState,
	})
}

type deviceQuery struct {
	offset        int
	limit         int
	online        *bool
	captureStatus string
}

func parseDeviceQuery(request *http.Request) (deviceQuery, error) {
	result := deviceQuery{limit: defaultDeviceLimit}
	values := request.URL.Query()
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxDeviceLimit {
			return result, fmt.Errorf("limit must be between 1 and %d", maxDeviceLimit)
		}
		result.limit = limit
	}
	if raw := values.Get("cursor"); raw != "" {
		offset, err := decodeCursor(raw)
		if err != nil {
			return result, errors.New("cursor is invalid")
		}
		result.offset = offset
	}
	if raw := values.Get("online"); raw != "" {
		online, err := strconv.ParseBool(raw)
		if err != nil {
			return result, errors.New("online must be true or false")
		}
		result.online = &online
	}
	if raw := values.Get("captureStatus"); raw != "" {
		switch raw {
		case "inactive", "applying", "active", "disabling", "failed":
			result.captureStatus = raw
		default:
			return result, errors.New("captureStatus is invalid")
		}
	}
	return result, nil
}

func filterDevices(devices []dto.Device, query deviceQuery) []dto.Device {
	filtered := make([]dto.Device, 0, len(devices))
	for _, device := range devices {
		if query.online != nil && device.Online != *query.online {
			continue
		}
		if query.captureStatus != "" && device.Capture.Status != query.captureStatus {
			continue
		}
		filtered = append(filtered, device)
	}
	return filtered
}

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeCursor(cursor string) (int, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, err
	}
	offset, err := strconv.Atoi(string(decoded))
	if err != nil || offset < 0 {
		return 0, errors.New("invalid cursor offset")
	}
	return offset, nil
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}
