// Package pointcosm is the official Go SDK for the PointCosm customer API.
//
// Create a client with [New] or [NewFromClientCredentials], then call operations through
// its Train, Storage, Spaces, Webhooks, Billing and LiveCosm fields. Every operation takes a
// context and returns the decoded data of the response envelope.
//
// The package has no dependencies outside the standard library.
package pointcosm

//go:generate go run ./internal/gen

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ContractInfo identifies a reviewed contract bundle.
type ContractInfo struct {
	// Revision is the pointcosm-sdk-contracts commit.
	Revision       string
	BundleRelease  string
	BundleSHA256   string
	CustomerSHA256 string
	AuthSHA256     string
	OperationCount int
}

// Options configures a [Client].
type Options struct {
	// BaseURL is the customer API origin, for example https://api.pointcosm.cn. Required;
	// there is no default.
	BaseURL string
	// HTTPClient is used for every request, with redirects disabled. It can observe tokens
	// and payloads, so it is inside your security boundary. Defaults to a new http.Client.
	HTTPClient *http.Client
	// Timeout applies to each attempt. Defaults to 30s.
	Timeout time.Duration
	// Retry is off by default and only ever applies to operations the contract marks safe.
	Retry RetryPolicy
	// AcceptLanguage is sent on every request when set: zh-Hans, zh-Hant or en-US.
	AcceptLanguage string
}

// Client is a PointCosm customer API client. It is safe for concurrent use.
type Client struct {
	// Train covers products, preflight checks, training tasks and their output files.
	Train *TrainAPI
	// Storage covers input assets. Creation is direct-upload only.
	Storage *StorageAPI
	// Spaces covers read-only 3D spaces, quota, share summary and temporary access tickets.
	// Preview: it may change in a minor release.
	Spaces *SpacesAPI
	// Webhooks covers multi-endpoint webhook management, secret rotation and delivery logs.
	Webhooks *WebhooksAPI
	// Billing covers the green-point account and ledger (read-only).
	Billing *BillingAPI
	// LiveCosm covers streaming rooms backed by 3D spaces. Preview: it may change in a minor release.
	LiveCosm *LiveCosmAPI

	transport *transport
}

// New returns a client that authenticates with a token you already hold.
func New(accessToken string, options Options) (*Client, error) {
	if accessToken == "" {
		return nil, &ConfigurationError{Message: "accessToken is required"}
	}
	t, err := newTransport(options)
	if err != nil {
		return nil, err
	}
	t.token = accessToken
	return newClient(t), nil
}

// NewFromClientCredentials returns a client that exchanges a client secret for short-lived
// tokens. Tokens are fetched on first use, cached in memory only, refreshed shortly before
// expiry and dropped by [Client.Close]. Use it on servers only.
func NewFromClientCredentials(credentials Credentials, options Options) (*Client, error) {
	authBaseURL, err := origin(credentials.AuthBaseURL, "AuthBaseURL")
	if err != nil {
		return nil, err
	}
	credentials.AuthBaseURL = authBaseURL
	for name, value := range map[string]string{
		"ClientID": credentials.ClientID, "ClientSecret": credentials.ClientSecret, "Resource": credentials.Resource,
	} {
		if value == "" {
			return nil, &ConfigurationError{Message: name + " is required"}
		}
	}
	t, err := newTransport(options)
	if err != nil {
		return nil, err
	}
	t.provider = &tokenProvider{credentials: credentials, client: t.client, timeout: t.timeout, now: time.Now}
	return newClient(t), nil
}

// Close drops cached tokens and makes further calls fail. It does not close the HTTP client.
func (c *Client) Close() {
	c.transport.closed.Store(true)
	if c.transport.provider != nil {
		c.transport.provider.clear()
	}
}

func newClient(t *transport) *Client {
	return &Client{
		Train:     &TrainAPI{t},
		Storage:   &StorageAPI{t},
		Spaces:    &SpacesAPI{t},
		Webhooks:  &WebhooksAPI{t},
		Billing:   &BillingAPI{t},
		LiveCosm:  &LiveCosmAPI{t},
		transport: t,
	}
}

func origin(value, name string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return "", &ConfigurationError{Message: name + " must be an absolute http(s) URL without credentials, query or fragment"}
	}
	return strings.TrimRight(value, "/"), nil
}

func newTransport(options Options) (*transport, error) {
	baseURL, err := origin(options.BaseURL, "BaseURL")
	if err != nil {
		return nil, err
	}
	retry := options.Retry
	if retry.MaxAttempts == 0 {
		retry.MaxAttempts = 1
	}
	if retry.BaseDelay == 0 {
		retry.BaseDelay = 250 * time.Millisecond
	}
	if retry.MaxDelay == 0 {
		retry.MaxDelay = 5 * time.Second
	}
	if retry.MaxElapsed == 0 {
		retry.MaxElapsed = 30 * time.Second
	}
	if retry.MaxAttempts < 1 {
		return nil, &ConfigurationError{Message: "Retry.MaxAttempts must be at least 1"}
	}
	if retry.BaseDelay < 0 || retry.MaxDelay < retry.BaseDelay || retry.MaxElapsed < 0 {
		return nil, &ConfigurationError{Message: "Retry delay bounds are invalid"}
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if timeout < 0 {
		return nil, &ConfigurationError{Message: "Timeout must be positive"}
	}
	// Copy the client so that disabling redirects does not change the caller's instance.
	client := http.Client{}
	if options.HTTPClient != nil {
		client = *options.HTTPClient
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &transport{
		baseURL:        baseURL,
		client:         &client,
		timeout:        timeout,
		retry:          retry,
		acceptLanguage: options.AcceptLanguage,
	}, nil
}
