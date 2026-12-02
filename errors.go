package pointcosm

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors for errors.Is. An [*APIError] matches at most one of the first five.
var (
	// ErrAuthentication reports HTTP 401, or client credentials the Auth service rejected.
	ErrAuthentication = errors.New("pointcosm: authentication failed")
	// ErrAuthorization reports HTTP 403.
	ErrAuthorization = errors.New("pointcosm: not authorized")
	// ErrValidation reports HTTP 422.
	ErrValidation = errors.New("pointcosm: request validation failed")
	// ErrRateLimit reports HTTP 429.
	ErrRateLimit = errors.New("pointcosm: rate limited")
	// ErrServer reports HTTP 5xx.
	ErrServer = errors.New("pointcosm: server error")
	// ErrTimeout reports an attempt that exceeded the configured timeout.
	ErrTimeout = errors.New("pointcosm: request timed out")
)

const (
	maxText  = 1024
	maxDepth = 4
	maxItems = 20
)

var sensitiveKeys = map[string]bool{
	"access_key_id": true, "access_key_secret": true, "authorization": true,
	"client_secret": true, "cookie": true, "secret": true, "security_token": true,
	"token": true, "url": true,
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return strings.ToValidUTF8(value[:limit], "")
}

func safeDetails(value any, depth int) any {
	if depth <= 0 {
		return "<truncated>"
	}
	switch typed := value.(type) {
	case []any:
		if len(typed) > maxItems {
			typed = typed[:maxItems]
		}
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = safeDetails(item, depth-1)
		}
		return out
	case map[string]any:
		out := make(map[string]any, min(len(typed), maxItems))
		for key, child := range typed {
			if len(out) == maxItems {
				break
			}
			name := truncate(key, 128)
			if sensitiveKeys[strings.ToLower(name)] {
				out[name] = "**********"
			} else {
				out[name] = safeDetails(child, depth-1)
			}
		}
		return out
	case string:
		return truncate(typed, maxText)
	}
	return value
}

func text(value any, fallback string) string {
	if typed, ok := value.(string); ok && typed != "" {
		return truncate(typed, maxText)
	}
	return fallback
}

// APIError is a caller-safe API failure. It never carries raw bodies, headers or URLs.
type APIError struct {
	StatusCode int
	// Code is the stable machine-readable error code.
	Code string
	// Message is always the English developer message.
	Message string
	// Details has sensitive keys masked and is bounded in size. It may be nil.
	Details     map[string]any
	RequestID   string
	OperationID string
	// LocalizedMessage is an end-user message in the response locale, when the service sent
	// one. It never replaces Message.
	LocalizedMessage *LocalizedMessage

	kind error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("pointcosm: %s (code=%s status=%d operation=%s)", e.Message, e.Code, e.StatusCode, e.OperationID)
}

// Is matches the sentinel for this error's class, for example [ErrAuthorization].
func (e *APIError) Is(target error) bool { return e.kind != nil && target == e.kind }

func newAPIError(status int, operationID, requestID string, body map[string]any, kind error) *APIError {
	out := &APIError{
		StatusCode:  status,
		Code:        text(body["code"], "api_error"),
		Message:     text(body["message"], "PointCosm API request failed"),
		RequestID:   requestID,
		OperationID: operationID,
		kind:        kind,
	}
	if details, ok := body["details"].(map[string]any); ok {
		out.Details, _ = safeDetails(details, maxDepth).(map[string]any)
	}
	if localized, ok := body["localized_message"].(map[string]any); ok {
		locale, hasLocale := localized["locale"].(string)
		message, _ := localized["message"].(string)
		if hasLocale && message != "" {
			out.LocalizedMessage = &LocalizedMessage{Locale: truncate(locale, 64), Message: truncate(message, maxText)}
		}
	}
	return out
}

func statusKind(status int) error {
	switch {
	case status == 401:
		return ErrAuthentication
	case status == 403:
		return ErrAuthorization
	case status == 422:
		return ErrValidation
	case status == 429:
		return ErrRateLimit
	case status >= 500:
		return ErrServer
	}
	return nil
}

// TransportError reports an HTTP exchange that produced no response. It deliberately drops
// the underlying error text; only context cancellation is kept for errors.Is.
type TransportError struct {
	OperationID string
	// Timeout is true when the attempt exceeded the configured timeout.
	Timeout bool

	cause error
}

func (e *TransportError) Error() string {
	if e.Timeout {
		return fmt.Sprintf("pointcosm: request timed out for operation %q", e.OperationID)
	}
	return fmt.Sprintf("pointcosm: transport failure for operation %q", e.OperationID)
}

// Is matches [ErrTimeout] when the attempt timed out.
func (e *TransportError) Is(target error) bool { return e.Timeout && target == ErrTimeout }

// Unwrap returns the caller's context error, if that is what ended the request.
func (e *TransportError) Unwrap() error { return e.cause }

// ContractError reports a response that violated the reviewed SDK contract.
type ContractError struct {
	// Reason is a short stable identifier such as "invalid-data".
	Reason      string
	OperationID string
	StatusCode  int
	RequestID   string
}

func (e *ContractError) Error() string {
	return fmt.Sprintf("pointcosm: contract failure reason=%q operation=%q status=%d", e.Reason, e.OperationID, e.StatusCode)
}

// ConfigurationError reports invalid options, or a call on a closed client.
type ConfigurationError struct {
	Message string
}

func (e *ConfigurationError) Error() string { return "pointcosm: " + e.Message }
