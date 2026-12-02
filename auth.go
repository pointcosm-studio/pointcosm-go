package pointcosm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const authOperation = "auth_tokens_issue"

// Credentials are OAuth client credentials for server-side use.
type Credentials struct {
	// AuthBaseURL is the Auth service origin. There is no default.
	AuthBaseURL  string
	ClientID     string
	ClientSecret string
	Resource     string
}

type token struct {
	value     string
	refreshAt time.Time
	expiresAt time.Time
}

// tokenProvider is a lazy, in-memory client-credentials token cache. Concurrent callers
// share one refresh.
type tokenProvider struct {
	credentials Credentials
	client      *http.Client
	timeout     time.Duration
	now         func() time.Time

	mu      sync.Mutex
	current *token
}

func (p *tokenProvider) get(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if p.current != nil && now.Before(p.current.refreshAt) {
		return p.current.value, nil
	}
	issued, err := p.issue(ctx)
	if err != nil {
		// A failed early refresh falls back to a token that is still valid.
		if p.current != nil && now.Before(p.current.expiresAt) && ctx.Err() == nil {
			return p.current.value, nil
		}
		return "", err
	}
	p.current = issued
	return issued.value, nil
}

func (p *tokenProvider) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = nil
}

func (p *tokenProvider) issue(ctx context.Context) (*token, error) {
	obtainedAt := p.now()
	attempt, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	form := url.Values{"grant_type": {"client_credentials"}, "resource": {p.credentials.Resource}}
	request, err := http.NewRequestWithContext(attempt, http.MethodPost, p.credentials.AuthBaseURL+"/api/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &TransportError{OperationID: authOperation}
	}
	// RFC 6749 section 2.3.1: form-encode each part before Basic encoding.
	basic := url.QueryEscape(p.credentials.ClientID) + ":" + url.QueryEscape(p.credentials.ClientSecret)
	request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(basic)))
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", userAgent)

	status, header, raw, err := exchange(p.client, request)
	if err != nil {
		return nil, transportError(ctx, attempt, authOperation)
	}
	var body map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&body) != nil || body == nil {
		return nil, &ContractError{Reason: "invalid-oauth-envelope", OperationID: authOperation, StatusCode: status}
	}
	if status != http.StatusOK {
		kind := ErrAuthentication
		if status == http.StatusTooManyRequests {
			kind = ErrRateLimit
		} else if status >= 500 {
			kind = ErrServer
		}
		return nil, newAPIError(status, authOperation, requestID(header), map[string]any{
			"code": body["error"], "message": body["error_description"],
		}, kind)
	}
	accessToken, _ := body["access_token"].(string)
	expiresIn := math.NaN()
	if isInteger(body["expires_in"]) {
		expiresIn, _ = body["expires_in"].(json.Number).Float64()
	}
	_, hasRefresh := body["refresh_token"]
	_, hasRefreshExpiry := body["refresh_expires_in"]
	if accessToken == "" || body["token_type"] != "Bearer" || !(expiresIn > 0) || hasRefresh || hasRefreshExpiry {
		return nil, &ContractError{Reason: "invalid-oauth-token", OperationID: authOperation, StatusCode: status}
	}
	lifetime := time.Duration(expiresIn * float64(time.Second))
	margin := time.Duration(min(60, max(1, expiresIn*0.1)) * float64(time.Second))
	expiresAt := obtainedAt.Add(lifetime)
	return &token{value: accessToken, expiresAt: expiresAt, refreshAt: expiresAt.Add(-margin)}, nil
}

// transportError classifies a failed exchange without keeping the underlying error text.
func transportError(parent, attempt context.Context, operationID string) error {
	if err := parent.Err(); err != nil {
		return &TransportError{OperationID: operationID, cause: err}
	}
	return &TransportError{OperationID: operationID, Timeout: errors.Is(attempt.Err(), context.DeadlineExceeded)}
}
