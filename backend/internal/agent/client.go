package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes int64 = 2 << 20

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
}

type HTTPError struct {
	StatusCode int
	Problem    Problem
	Cause      error
}

func (err *HTTPError) Error() string {
	if err.Problem.Detail != "" {
		return fmt.Sprintf("host agent returned HTTP %d: %s", err.StatusCode, err.Problem.Detail)
	}
	if err.Cause != nil {
		return fmt.Sprintf("host agent returned HTTP %d: %v", err.StatusCode, err.Cause)
	}
	return fmt.Sprintf("host agent returned HTTP %d", err.StatusCode)
}

func (err *HTTPError) Unwrap() error {
	return err.Cause
}

func NewClient(baseURL string, timeout time.Duration) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse Host Agent URL: %w", err)
	}
	if err := validateBaseURL(parsed); err != nil {
		return nil, err
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Client{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}, nil
}

func NewClientWithHTTPClient(baseURL string, httpClient *http.Client) (*Client, error) {
	if httpClient == nil {
		return nil, errors.New("Host Agent HTTP client is required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse Host Agent URL: %w", err)
	}
	if err := validateBaseURL(parsed); err != nil {
		return nil, err
	}
	return &Client{baseURL: parsed, httpClient: httpClient}, nil
}

func (client *Client) ListDevices(ctx context.Context) ([]Device, error) {
	var payload struct {
		Items []Device `json:"items"`
	}
	if err := client.do(ctx, http.MethodGet, "/devices", nil, &payload, nil); err != nil {
		return nil, err
	}
	if payload.Items == nil {
		payload.Items = []Device{}
	}
	return payload.Items, nil
}

func (client *Client) Health(ctx context.Context) (Health, error) {
	var health Health
	err := client.do(ctx, http.MethodGet, "/health", nil, &health, &health)
	return health, err
}

func (client *Client) EnableCapture(ctx context.Context, mac string) (CaptureState, error) {
	return client.capture(ctx, http.MethodPost, mac)
}

func (client *Client) DisableCapture(ctx context.Context, mac string) (CaptureState, error) {
	return client.capture(ctx, http.MethodDelete, mac)
}

func (client *Client) capture(ctx context.Context, method, mac string) (CaptureState, error) {
	var state CaptureState
	err := client.do(ctx, method, "/devices/"+url.PathEscape(mac)+"/capture", nil, &state, nil)
	var httpError *HTTPError
	if errors.As(err, &httpError) && httpError.Problem.CaptureState != nil {
		state = *httpError.Problem.CaptureState
	}
	return state, err
}

func (client *Client) do(ctx context.Context, method, path string, requestBody any, responseBody any, errorBody any) error {
	var body io.Reader
	if requestBody != nil {
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("encode Host Agent request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	endpoint := *client.baseURL
	endpoint.Path = strings.TrimRight(client.baseURL.Path, "/") + path
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return fmt.Errorf("create Host Agent request: %w", err)
	}
	request.Header.Set("Accept", "application/json, application/problem+json")
	if requestBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("call Host Agent: %w", err)
	}
	defer response.Body.Close()

	data, err := readBounded(response.Body, maxResponseBytes)
	if err != nil {
		return fmt.Errorf("read Host Agent response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		httpError := &HTTPError{StatusCode: response.StatusCode}
		if len(data) > 0 {
			problemErr := json.Unmarshal(data, &httpError.Problem)
			errorBodyErr := error(nil)
			if errorBody != nil {
				errorBodyErr = json.Unmarshal(data, errorBody)
			}
			if problemErr != nil && (errorBody == nil || errorBodyErr != nil) {
				httpError.Cause = problemErr
			}
		}
		return httpError
	}
	if len(data) == 0 {
		return errors.New("Host Agent returned an empty response")
	}
	if err := json.Unmarshal(data, responseBody); err != nil {
		return fmt.Errorf("decode Host Agent response: %w", err)
	}
	return nil
}

func readBounded(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, nil
}

func validateBaseURL(parsed *url.URL) error {
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("Host Agent URL must use http or https")
	}
	if parsed.Host == "" {
		return errors.New("Host Agent URL must include a host")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("Host Agent URL must not include credentials, query, or fragment")
	}
	host := parsed.Hostname()
	address := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (address == nil || !address.IsLoopback()) {
		return errors.New("Host Agent URL must use a loopback host")
	}
	return nil
}
