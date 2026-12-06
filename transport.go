package pointcosm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"math/rand"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// Version is the SDK version.
	Version   = "0.2.0"
	userAgent = "pointcosm-go/" + Version

	maxResponseBytes = 1 << 20
)

// RetryPolicy bounds automatic retries. The zero value disables them.
type RetryPolicy struct {
	// MaxAttempts is the total number of attempts including the first. 0 or 1 disables retries.
	MaxAttempts int
	// BaseDelay defaults to 250ms.
	BaseDelay time.Duration
	// MaxDelay defaults to 5s.
	MaxDelay time.Duration
	// MaxElapsed defaults to 30s.
	MaxElapsed time.Duration
}

type transport struct {
	baseURL        string
	token          string
	provider       *tokenProvider
	client         *http.Client
	timeout        time.Duration
	retry          RetryPolicy
	acceptLanguage string
	closed         atomic.Bool
}

type request struct {
	path    map[string]string
	query   url.Values
	headers map[string]string
	body    any
}

func requestID(header http.Header) string { return truncate(header.Get("X-Request-Id"), 1024) }

// exchange sends one request and reads at most maxResponseBytes+1 bytes of the body.
func exchange(client *http.Client, req *http.Request) (int, http.Header, []byte, error) {
	response, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return 0, nil, nil, err
	}
	return response.StatusCode, response.Header, raw, nil
}

func retryAfter(value string) (time.Duration, bool) {
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			return 0, false
		}
		return time.Duration(seconds * float64(time.Second)), true
	}
	when, err := http.ParseTime(value)
	if err != nil || time.Until(when) < 0 {
		return 0, false
	}
	return time.Until(when), true
}

func retryStatus(status int) bool {
	return status == 429 || status == 502 || status == 503 || status == 504
}

// call performs an operation and returns the validated `data` of its envelope, or nil when
// the operation has none.
func (t *transport) call(ctx context.Context, operationID string, in request) (json.RawMessage, error) {
	if t.closed.Load() {
		return nil, &ConfigurationError{Message: "client is closed"}
	}
	op := loadContract().Operations[operationID]
	path := op.Path
	for strings.Contains(path, "{") {
		start, end := strings.Index(path, "{"), strings.Index(path, "}")
		name := path[start+1 : end]
		if in.path[name] == "" {
			return nil, &ConfigurationError{Message: "missing path parameter " + name}
		}
		path = path[:start] + url.PathEscape(in.path[name]) + path[end+1:]
	}
	target := t.baseURL + path
	if len(in.query) > 0 {
		target += "?" + in.query.Encode()
	}
	var body []byte
	if in.body != nil {
		var err error
		if body, err = json.Marshal(in.body); err != nil {
			return nil, &ConfigurationError{Message: "request body cannot be encoded as JSON"}
		}
	}

	started := time.Now()
	for attempt := 1; ; attempt++ {
		bearer := t.token
		if t.provider != nil {
			var err error
			if bearer, err = t.provider.get(ctx); err != nil {
				return nil, err
			}
		}
		status, header, raw, failure := t.attempt(ctx, operationID, op.Method, target, bearer, body, in.headers)
		if failure != nil && ctx.Err() != nil {
			return nil, failure
		}
		if op.Retry && attempt < t.retry.MaxAttempts && (failure != nil || retryStatus(status)) {
			ceiling := t.retry.MaxDelay
			if backoff := t.retry.BaseDelay << (attempt - 1); backoff > 0 && backoff < ceiling {
				ceiling = backoff
			}
			delay, ok := retryAfter(header.Get("Retry-After"))
			if !ok {
				delay = time.Duration(rand.Float64() * float64(ceiling))
			}
			if delay <= t.retry.MaxElapsed-time.Since(started) {
				timer := time.NewTimer(delay)
				select {
				case <-timer.C:
					continue
				case <-ctx.Done():
					timer.Stop()
					return nil, &TransportError{OperationID: operationID, cause: ctx.Err()}
				}
			}
		}
		if failure != nil {
			return nil, failure
		}
		return decodeEnvelope(operationID, op, status, header, raw)
	}
}

func (t *transport) attempt(ctx context.Context, operationID, method, target, bearer string, body []byte, headers map[string]string) (int, http.Header, []byte, error) {
	attempt, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(attempt, method, target, reader)
	if err != nil {
		return 0, http.Header{}, nil, &TransportError{OperationID: operationID}
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if t.acceptLanguage != "" {
		req.Header.Set("Accept-Language", t.acceptLanguage)
	}
	for name, value := range headers {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, header, raw, err := exchange(t.client, req)
	if err != nil {
		return 0, http.Header{}, nil, transportError(ctx, attempt, operationID)
	}
	return status, header, raw, nil
}

func decodeEnvelope(operationID string, op *operation, status int, header http.Header, raw []byte) (json.RawMessage, error) {
	id := requestID(header)
	contract := func(reason string) error {
		return &ContractError{Reason: reason, OperationID: operationID, StatusCode: status, RequestID: id}
	}
	if len(raw) > maxResponseBytes {
		return nil, contract("response-too-large")
	}
	mediaType, _, _ := mime.ParseMediaType(header.Get("Content-Type"))
	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return nil, contract("unexpected-content-type")
	}
	var payload any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil || decoder.More() {
		return nil, contract("invalid-json")
	}
	envelope, ok := payload.(map[string]any)
	if !ok {
		return nil, contract("invalid-envelope")
	}
	success, isBool := envelope["success"].(bool)
	data, hasData := envelope["data"]
	failure, hasError := envelope["error"]
	if !isBool || !hasData || !hasError {
		return nil, contract("invalid-envelope")
	}
	if !success {
		body, isObject := failure.(map[string]any)
		if data != nil || !isObject {
			return nil, contract("contradictory-envelope")
		}
		_, hasCode := body["code"].(string)
		_, hasMessage := body["message"].(string)
		if !hasCode || !hasMessage {
			return nil, contract("invalid-envelope")
		}
		return nil, newAPIError(status, operationID, id, body, statusKind(status))
	}
	if failure != nil || status < 200 || status >= 300 {
		return nil, contract("contradictory-envelope")
	}
	if _, isObject := envelope["meta"].(map[string]any); op.Meta && !isObject {
		return nil, contract("invalid-envelope")
	}
	if op.Data == nil {
		if data != nil {
			return nil, contract("invalid-data")
		}
		return nil, nil
	}
	if validate(op.Data, data, loadContract().Schemas) != nil {
		return nil, contract("invalid-data")
	}
	var typed struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &typed) != nil {
		return nil, contract("invalid-json")
	}
	return typed.Data, nil
}

// call decodes an operation's data into T.
func call[T any](ctx context.Context, t *transport, operationID string, in request) (*T, error) {
	data, err := t.call(ctx, operationID, in)
	if err != nil {
		return nil, err
	}
	out := new(T)
	if json.Unmarshal(data, out) != nil {
		return nil, &ContractError{Reason: "invalid-data", OperationID: operationID, StatusCode: http.StatusOK}
	}
	return out, nil
}

func callVoid(ctx context.Context, t *transport, operationID string, in request) error {
	_, err := t.call(ctx, operationID, in)
	return err
}
