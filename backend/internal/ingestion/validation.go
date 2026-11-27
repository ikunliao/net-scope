package ingestion

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	maxConnectionIDLength = 256
	maxURLLength          = 16 << 10
	maxHostLength         = 1024
	maxPathLength         = 16 << 10
	maxMapEntries         = 512
	maxNameLength         = 256
	maxValueLength        = 16 << 10
	maxErrorLength        = 4 << 10
)

var (
	uuidV7Pattern = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	macPattern    = regexp.MustCompile("^[0-9A-F]{2}(:[0-9A-F]{2}){5}$")
	methodPattern = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]{1,32}$")
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ValidationErrors []FieldError

func (errors ValidationErrors) Error() string {
	return "Flow envelope validation failed"
}

func Validate(envelope Envelope, maxBodyBytes int64) error {
	var problems ValidationErrors
	add := func(field, message string) {
		problems = append(problems, FieldError{Field: field, Message: message})
	}
	if envelope.SchemaVersion != 1 {
		add("schema_version", "must be 1")
	}
	switch envelope.Phase {
	case PhaseCreated, PhaseUpdated, PhaseCompleted, PhaseError:
	default:
		add("phase", "must be created, updated, completed, or error")
	}
	if !uuidV7Pattern.MatchString(envelope.ID) {
		add("id", "must be an RFC 9562 UUIDv7")
	}
	if strings.TrimSpace(envelope.ConnectionID) == "" || len(envelope.ConnectionID) > maxConnectionIDLength {
		add("connection_id", "must contain 1 to 256 characters")
	}
	validateAddress("client_ip", envelope.ClientIP, false, add)
	validateAddress("server_ip", envelope.ServerIP, true, add)
	validatePort("client_port", envelope.ClientPort, false, add)
	validatePort("server_port", envelope.ServerPort, true, add)
	if envelope.Device != nil {
		validateAddress("device.ip", envelope.Device.IP, false, add)
		if envelope.Device.MAC != nil && !macPattern.MatchString(*envelope.Device.MAC) {
			add("device.mac", "must use the AA:BB:CC:11:22:33 format")
		}
		if len(envelope.Device.Name) > 128 {
			add("device.name", "must not exceed 128 characters")
		}
	}
	if envelope.Request == nil {
		add("request", "is required")
	} else {
		validateRequest(*envelope.Request, envelope.Phase, maxBodyBytes, add)
	}
	if envelope.Response != nil {
		validateResponse(*envelope.Response, envelope.Phase, maxBodyBytes, add)
	}
	if (envelope.Phase == PhaseUpdated || envelope.Phase == PhaseCompleted) && envelope.Response == nil {
		add("response", "is required for updated and completed phases")
	}
	if envelope.Timing == nil {
		add("timing", "is required")
	} else {
		if envelope.Timing.DurationMS != nil && *envelope.Timing.DurationMS < 0 {
			add("timing.duration_ms", "must not be negative")
		}
		if envelope.Timing.StartedAt != nil && envelope.Timing.CompletedAt != nil && envelope.Timing.CompletedAt.Before(*envelope.Timing.StartedAt) {
			add("timing.completed_at", "must not be earlier than started_at")
		}
	}
	if envelope.Error != nil && len(*envelope.Error) > maxErrorLength {
		add("error", "must not exceed 4096 characters")
	}
	if envelope.Phase == PhaseError && (envelope.Error == nil || strings.TrimSpace(*envelope.Error) == "") {
		add("error", "is required for the error phase")
	}
	if envelope.TLS == nil {
		add("tls", "is required")
	} else if envelope.TLS.Version != nil && len(*envelope.TLS.Version) > 64 {
		add("tls.version", "must not exceed 64 characters")
	}
	if len(problems) > 0 {
		return problems
	}
	return nil
}

func validateRequest(request Request, phase Phase, maxBodyBytes int64, add func(string, string)) {
	if !methodPattern.MatchString(request.Method) {
		add("request.method", "must be a valid HTTP method token")
	}
	if len(request.URL) == 0 || len(request.URL) > maxURLLength {
		add("request.url", "must contain 1 to 16384 characters")
	} else if parsed, err := url.ParseRequestURI(request.URL); err != nil || parsed.Scheme == "" || parsed.Host == "" {
		add("request.url", "must be an absolute URI")
	}
	if request.Scheme != "http" && request.Scheme != "https" {
		add("request.scheme", "must be http or https")
	}
	if len(request.Host) == 0 || len(request.Host) > maxHostLength {
		add("request.host", "must contain 1 to 1024 characters")
	}
	if len(request.Path) == 0 || len(request.Path) > maxPathLength || !strings.HasPrefix(request.Path, "/") {
		add("request.path", "must be an absolute path no longer than 16384 characters")
	}
	if len(request.HTTPVersion) == 0 || len(request.HTTPVersion) > 32 {
		add("request.http_version", "must contain 1 to 32 characters")
	}
	validateMultiMap("request.headers", request.Headers, add)
	validateMultiMap("request.query", request.Query, add)
	validateStringMap("request.cookies", request.Cookies, add)
	if request.Body == nil {
		add("request.body", "is required")
	} else {
		validateBody("request.body", *request.Body, phase, maxBodyBytes, add)
	}
}

func validateResponse(response Response, phase Phase, maxBodyBytes int64, add func(string, string)) {
	if response.StatusCode < 100 || response.StatusCode > 599 {
		add("response.status_code", "must be between 100 and 599")
	}
	if len(response.StatusMessage) > 256 {
		add("response.status_message", "must not exceed 256 characters")
	}
	if len(response.HTTPVersion) == 0 || len(response.HTTPVersion) > 32 {
		add("response.http_version", "must contain 1 to 32 characters")
	}
	validateMultiMap("response.headers", response.Headers, add)
	validateStringMap("response.cookies", response.Cookies, add)
	if response.Body == nil {
		add("response.body", "is required")
	} else {
		validateBody("response.body", *response.Body, phase, maxBodyBytes, add)
	}
}

func validateBody(field string, body BodyMetadata, phase Phase, maxBodyBytes int64, add func(string, string)) {
	if body.Size < 0 {
		add(field+".size", "must not be negative")
	}
	if body.CapturedSize < 0 || body.CapturedSize > maxBodyBytes {
		add(field+".captured_size", fmt.Sprintf("must be between 0 and %d", maxBodyBytes))
	}
	if len(body.ContentType) > 1024 {
		add(field+".content_type", "must not exceed 1024 characters")
	}
	if body.OmittedForSafety && body.ContentBase64 != nil {
		add(field+".content_base64", "must be omitted when omitted_for_safety is true")
	}
	if body.ContentBase64 == nil {
		if body.CapturedSize != 0 {
			add(field+".captured_size", "must be zero when content_base64 is absent")
		}
		return
	}
	if phase != PhaseCompleted && phase != PhaseError {
		add(field+".content_base64", "is only allowed for completed and error phases")
	}
	decoded, err := base64.StdEncoding.DecodeString(*body.ContentBase64)
	if err != nil {
		add(field+".content_base64", "must be valid standard base64")
		return
	}
	if int64(len(decoded)) > maxBodyBytes {
		add(field+".content_base64", "decoded content exceeds the configured limit")
		return
	}
	if int64(len(decoded)) != body.CapturedSize {
		add(field+".captured_size", "must equal the decoded content length")
	}
}

func validateMultiMap(field string, values map[string]json.RawMessage, add func(string, string)) {
	if values == nil {
		add(field, "is required")
		return
	}
	if len(values) > maxMapEntries {
		add(field, "must not contain more than 512 entries")
	}
	for name, raw := range values {
		if len(name) == 0 || len(name) > maxNameLength {
			add(field, "contains an invalid key length")
			continue
		}
		var scalar string
		if err := json.Unmarshal(raw, &scalar); err == nil {
			if len(scalar) > maxValueLength {
				add(field+"."+name, "value must not exceed 16384 characters")
			}
			continue
		}
		var list []string
		if err := json.Unmarshal(raw, &list); err != nil || list == nil {
			add(field+"."+name, "value must be a string or an array of strings")
			continue
		}
		for _, value := range list {
			if len(value) > maxValueLength {
				add(field+"."+name, "value must not exceed 16384 characters")
				break
			}
		}
	}
}

func validateStringMap(field string, values map[string]string, add func(string, string)) {
	if values == nil {
		add(field, "is required")
		return
	}
	if len(values) > maxMapEntries {
		add(field, "must not contain more than 512 entries")
	}
	for name, value := range values {
		if len(name) == 0 || len(name) > maxNameLength || len(value) > maxValueLength {
			add(field, "contains an invalid key or value length")
		}
	}
}

func validateAddress(field, value string, allowEmpty bool, add func(string, string)) {
	if value == "" && allowEmpty {
		return
	}
	if net.ParseIP(value) == nil {
		add(field, "must be a valid IP address")
	}
}

func validatePort(field string, value int, allowZero bool, add func(string, string)) {
	minimum := 1
	if allowZero {
		minimum = 0
	}
	if value < minimum || value > 65535 {
		add(field, fmt.Sprintf("must be between %d and 65535", minimum))
	}
}
