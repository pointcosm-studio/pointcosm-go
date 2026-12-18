package pointcosm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	base     = "https://api.example.com"
	authBase = "https://auth.example.com"
	sentinel = "SENTINEL_SECRET_DO_NOT_LOG"
)

var ctx = context.Background()

type recorded struct {
	Method string
	URL    string
	Path   string
	Query  string
	Header http.Header
	Body   string
}

type handler func(r recorded) (*http.Response, error)

type roundTripper struct {
	mu       sync.Mutex
	requests []recorded
	handle   handler
}

func (rt *roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	r := recorded{req.Method, req.URL.String(), req.URL.Path, req.URL.RawQuery, req.Header.Clone(), string(body)}
	rt.mu.Lock()
	rt.requests = append(rt.requests, r)
	rt.mu.Unlock()
	if req.Context().Err() != nil {
		return nil, req.Context().Err()
	}
	response, err := rt.handle(r)
	if response != nil {
		response.Request = req
	}
	return response, err
}

func reply(status int, body string, headers ...string) (*http.Response, error) {
	header := http.Header{"Content-Type": {"application/json"}}
	for index := 0; index+1 < len(headers); index += 2 {
		header.Set(headers[index], headers[index+1])
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func ok(data string) string { return `{"success":true,"data":` + data + `,"error":null}` }

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("contracts/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func harness(t *testing.T, handle handler, options Options) (*Client, *roundTripper) {
	t.Helper()
	rt := &roundTripper{handle: handle}
	options.BaseURL = base
	options.HTTPClient = &http.Client{Transport: rt}
	client, err := New("synthetic-token", options)
	if err != nil {
		t.Fatal(err)
	}
	return client, rt
}

func flaky(first, then func() (*http.Response, error)) handler {
	count := 0
	return func(recorded) (*http.Response, error) {
		count++
		if count == 1 {
			return first()
		}
		return then()
	}
}

func unavailable() (*http.Response, error) { return reply(503, `{}`, "Retry-After", "0") }

func contractReason(err error) string {
	var target *ContractError
	if errors.As(err, &target) {
		return target.Reason
	}
	return fmt.Sprintf("not a contract error: %v", err)
}

func TestEveryManifestOperationIsExposedOnce(t *testing.T) {
	forbidden := fixture(t, "fixtures/envelopes/error-403.json")
	client, rt := harness(t, func(recorded) (*http.Response, error) { return reply(403, forbidden) }, Options{})
	page := PageParams{}
	calls := []func() error{
		func() error { _, err := client.Train.ListProducts(ctx, page); return err },
		func() error { _, err := client.Train.GetProduct(ctx, "ID"); return err },
		func() error {
			_, err := client.Train.PreflightInput(ctx, "ID", InputPreflightIn{Files: []InputPreflightFile{{Path: "a.jpg", SizeBytes: 1}}})
			return err
		},
		func() error {
			_, err := client.Train.CreateTask(ctx, TaskCreateIn{ProductID: "ID", AssetID: "ID"})
			return err
		},
		func() error { _, err := client.Train.ListTasks(ctx, ListTasksParams{}); return err },
		func() error { _, err := client.Train.GetTask(ctx, "ID"); return err },
		func() error { _, err := client.Train.CancelTask(ctx, "ID"); return err },
		func() error { return client.Train.DeleteTask(ctx, "ID") },
		func() error {
			_, err := client.Storage.CreateAsset(ctx, AssetCreateIn{ProductID: "ID", Name: "a"})
			return err
		},
		func() error { _, err := client.Storage.ListAssets(ctx, ListAssetsParams{}); return err },
		func() error { _, err := client.Storage.CreateAssetCredentials(ctx, "ID"); return err },
		func() error { _, err := client.Storage.CompleteAssetUpload(ctx, "ID"); return err },
		func() error { _, err := client.Storage.GetAsset(ctx, "ID"); return err },
		func() error { _, err := client.Storage.ListAssetFiles(ctx, "ID", page); return err },
		func() error { _, err := client.Storage.CheckAssetAdmission(ctx, "ID", "ID"); return err },
		func() error { return client.Storage.DeleteAsset(ctx, "ID") },
		func() error { _, err := client.Spaces.GetQuota(ctx); return err },
		func() error { _, err := client.Spaces.ListSpaces(ctx, ListSpacesParams{}); return err },
		func() error { _, err := client.Spaces.GetSpace(ctx, "ID"); return err },
		func() error { _, err := client.Spaces.ListFiles(ctx, "ID"); return err },
		func() error {
			_, err := client.Spaces.CreateFileDownloadURL(ctx, "ID", SpaceFileDownloadIn{})
			return err
		},
		func() error { _, err := client.Spaces.CreateAccessTicket(ctx, "ID", SpaceAccessTicketIn{}); return err },
		func() error { _, err := client.Spaces.GetShare(ctx, "ID"); return err },
		func() error { _, err := client.Webhooks.ListEventTypes(ctx); return err },
		func() error { _, err := client.Webhooks.ListEndpoints(ctx, page); return err },
		func() error {
			_, err := client.Webhooks.CreateEndpoint(ctx, WebhookEndpointCreateIn{Name: "h", URL: "https://hooks.example.com"})
			return err
		},
		func() error { _, err := client.Webhooks.GetEndpoint(ctx, "ID"); return err },
		func() error {
			_, err := client.Webhooks.UpdateEndpoint(ctx, "ID", WebhookEndpointUpdateIn{})
			return err
		},
		func() error { return client.Webhooks.DeleteEndpoint(ctx, "ID") },
		func() error { _, err := client.Webhooks.PauseEndpoint(ctx, "ID"); return err },
		func() error { _, err := client.Webhooks.ResumeEndpoint(ctx, "ID"); return err },
		func() error { _, err := client.Webhooks.RotateSecret(ctx, "ID", WebhookSecretRotateIn{}); return err },
		func() error { _, err := client.Webhooks.RevokeSecret(ctx, "ID", 1); return err },
		func() error { _, err := client.Webhooks.TestEndpoint(ctx, "ID", WebhookTestIn{}); return err },
		func() error {
			_, err := client.Webhooks.ReplayEndpoint(ctx, "ID", WebhookEndpointReplayIn{
				Since: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				Until: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			})
			return err
		},
		func() error { _, err := client.Webhooks.ListDeliveries(ctx, ListWebhookDeliveriesParams{}); return err },
		func() error { _, err := client.Webhooks.GetDelivery(ctx, "ID"); return err },
		func() error { _, err := client.Webhooks.ReplayDelivery(ctx, "ID"); return err },
		func() error { _, err := client.Billing.GetGreenPointAccount(ctx); return err },
		func() error { _, err := client.Billing.ListGreenPointLedger(ctx, page); return err },
		func() error { _, err := client.LiveCosm.GetConfig(ctx); return err },
		func() error {
			_, err := client.LiveCosm.CreateRoom(ctx, StreamSessionCreateIn{SpaceID: "ID", DurationHours: 1}, "")
			return err
		},
		func() error { _, err := client.LiveCosm.ListRooms(ctx, ListRoomsParams{}); return err },
		func() error { _, err := client.LiveCosm.GetRoom(ctx, "ID"); return err },
		func() error { _, err := client.LiveCosm.StopRoom(ctx, "ID"); return err },
		func() error { _, err := client.LiveCosm.CreateGuestLink(ctx, "ID", StreamGuestLinkIn{}); return err },
		func() error { _, err := client.LiveCosm.CreateHostLink(ctx, "ID"); return err },
		func() error { _, err := client.LiveCosm.ListMembers(ctx, "ID"); return err },
		func() error { _, err := client.LiveCosm.ListVisitors(ctx, "ID", PageParams{}); return err },
		func() error { return client.LiveCosm.RemoveMember(ctx, "ID", "ID") },
	}
	for index, invoke := range calls {
		if err := invoke(); !errors.Is(err, ErrAuthorization) {
			t.Fatalf("call %d: want ErrAuthorization, got %v", index, err)
		}
	}

	var manifest struct {
		OperationCount int `json:"operation_count"`
		Operations     []struct {
			Method string `json:"http_method"`
			Path   string `json:"path"`
		} `json:"operations"`
	}
	if err := json.Unmarshal([]byte(fixture(t, "customer-manifest.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	parameter := regexp.MustCompile(`\{\w+\}`)
	var want, got []string
	for _, op := range manifest.Operations {
		replaced := parameter.ReplaceAllStringFunc(op.Path, func(match string) string {
			if match == "{version}" {
				return "1"
			}
			return "ID"
		})
		want = append(want, op.Method+" "+replaced)
	}
	for _, r := range rt.requests {
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(want)
	sort.Strings(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("operations differ\n got: %v\nwant: %v", got, want)
	}
	var provenance struct {
		Source struct{ Revision string }
	}
	_ = json.Unmarshal([]byte(fixture(t, "provenance.json")), &provenance)
	if Contract.OperationCount != manifest.OperationCount || len(loadContract().Operations) != manifest.OperationCount ||
		Contract.Revision != provenance.Source.Revision {
		t.Fatalf("contract info is stale: %+v", Contract)
	}
}

func TestRequestCarriesBearerQueryAndNoAcceptLanguageByDefault(t *testing.T) {
	success := fixture(t, "fixtures/envelopes/success.json")
	client, rt := harness(t, func(recorded) (*http.Response, error) { return reply(200, success) }, Options{})
	page, err := client.Train.ListTasks(ctx, ListTasksParams{
		Status:     []TaskStatus{TaskStatusQueued, TaskStatusRunning},
		PageParams: PageParams{Limit: 20},
	})
	if err != nil || len(page.Items) != 0 || page.Limit != 20 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	r := rt.requests[0]
	if r.Header.Get("Authorization") != "Bearer synthetic-token" || r.Header.Get("Accept-Language") != "" ||
		r.Header.Get("User-Agent") != "pointcosm-go/"+Version || r.Query != "limit=20&status=queued%2Crunning" {
		t.Fatalf("unexpected request: %+v", r)
	}
}

const room = `{"id":"r","space_id":"s","model_name":null,"status":"preparing","preparing_hint":null,
"duration_hours":1,"hourly_points":100,"viewer_hourly_points":10,"prepaid_points":100,"viewer_seconds":0,
"billing_started_at":null,"expires_at":null,"billing_ended_at":null,"end_reason":null,"max_viewers":5,
"created_at":"2026-01-01T00:00:00Z","future_field":{"nested":true}}`

func TestTaskSpaceIDTypedFieldsAndIdempotencyKey(t *testing.T) {
	client, rt := harness(t, func(r recorded) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return reply(200, ok(`{"id":"t","code":"T-1","status":"passed","product_id":"p","asset_id":"a",
"input_validation_status":"passed","created_at":"2026-01-01T00:00:00Z","green_point_charge":null,
"progress":{"current_milestone":"finalizing","preprocess":{"availability":"final","quality_level":"high","quality_message":"ok"}},
"space_id":"s"}`))
		}
		return reply(200, ok(room))
	}, Options{})
	task, err := client.Train.GetTask(ctx, "t")
	if err != nil || task.SpaceID == nil || *task.SpaceID != "s" {
		t.Fatalf("task=%+v err=%v", task, err)
	}
	in := StreamSessionCreateIn{SpaceID: "s", DurationHours: 1}
	if _, err := client.LiveCosm.CreateRoom(ctx, in, ""); err != nil {
		t.Fatal(err)
	}
	created, err := client.LiveCosm.CreateRoom(ctx, in, "order-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if created.Viewers != nil || created.ExpiresAt != nil || created.Status != "preparing" ||
		!created.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected room: %+v", created)
	}
	if _, sent := rt.requests[1].Header["Idempotency-Key"]; sent {
		t.Fatal("idempotency key sent without a value")
	}
	if rt.requests[2].Header.Get("Idempotency-Key") != "order-0123456789abcdef" ||
		rt.requests[2].Body != `{"space_id":"s","duration_hours":1}` {
		t.Fatalf("unexpected request: %+v", rt.requests[2])
	}
}

func TestOperationWithoutData(t *testing.T) {
	client, _ := harness(t, func(recorded) (*http.Response, error) { return reply(200, ok("null")) }, Options{})
	if err := client.Train.DeleteTask(ctx, "t"); err != nil {
		t.Fatal(err)
	}
}

func TestSharedErrorFixtures(t *testing.T) {
	for _, tc := range []struct {
		file   string
		status int
		kind   error
	}{
		{"error-401.json", 401, ErrAuthentication},
		{"error-403.json", 403, ErrAuthorization},
		{"error-422.json", 422, ErrValidation},
		{"error-500.json", 500, ErrServer},
	} {
		body := fixture(t, "fixtures/envelopes/"+tc.file)
		var parsed struct {
			Error struct{ Code, Message string }
		}
		_ = json.Unmarshal([]byte(body), &parsed)
		client, _ := harness(t, func(recorded) (*http.Response, error) {
			return reply(tc.status, body, "X-Request-Id", "req-1")
		}, Options{})
		_, err := client.Train.GetTask(ctx, "t")
		var api *APIError
		if !errors.As(err, &api) || !errors.Is(err, tc.kind) {
			t.Fatalf("%s: got %v", tc.file, err)
		}
		if api.StatusCode != tc.status || api.Code != parsed.Error.Code || api.Message != parsed.Error.Message ||
			api.RequestID != "req-1" || api.OperationID != "train_tasks_retrieve" || api.LocalizedMessage != nil {
			t.Fatalf("%s: unexpected error %+v", tc.file, api)
		}
		for _, other := range []error{ErrAuthentication, ErrAuthorization, ErrValidation, ErrRateLimit, ErrServer, ErrTimeout} {
			if other != tc.kind && errors.Is(err, other) {
				t.Fatalf("%s also matches %v", tc.file, other)
			}
		}
	}
}

func TestLocalizedMessageAndMaskedDetails(t *testing.T) {
	body := `{"success":false,"data":null,"error":{"code":"task_not_cancellable","message":"Task can no longer be cancelled.",
"details":{"secret":"` + sentinel + `","nested":{"token":"` + sentinel + `","field":"limit"}},
"localized_message":{"locale":"zh-Hans","message":"任务已无法取消"}}}`
	client, rt := harness(t, func(recorded) (*http.Response, error) { return reply(409, body) }, Options{AcceptLanguage: "zh-Hans"})
	_, err := client.Train.CancelTask(ctx, "t")
	var api *APIError
	if !errors.As(err, &api) {
		t.Fatal(err)
	}
	if rt.requests[0].Header.Get("Accept-Language") != "zh-Hans" || api.Message != "Task can no longer be cancelled." ||
		api.LocalizedMessage == nil || *api.LocalizedMessage != (LocalizedMessage{Locale: "zh-Hans", Message: "任务已无法取消"}) {
		t.Fatalf("unexpected error: %+v", api)
	}
	if api.Details["nested"].(map[string]any)["field"] != "limit" {
		t.Fatalf("details lost: %v", api.Details)
	}
	if rendered := fmt.Sprintf("%v %+v %#v", err, api, api.Details); strings.Contains(rendered, sentinel) {
		t.Fatal("details leaked a sensitive value")
	}
}

func TestContractViolations(t *testing.T) {
	for name, tc := range map[string]struct{ body, reason string }{
		"contradictory success":  {`{"success":true,"data":{},"error":{"code":"x","message":"y"}}`, "contradictory-envelope"},
		"contradictory failure":  {`{"success":false,"data":{},"error":{"code":"x","message":"y"}}`, "contradictory-envelope"},
		"missing error key":      {`{"success":true,"data":{}}`, "invalid-envelope"},
		"missing required field": {ok(`{"task_id":"t","status":"cancelled"}`), "invalid-data"},
		"unknown closed enum":    {ok(`{"task_id":"t","status":"cancelled","outcome":"exploded"}`), "invalid-data"},
		"wrong field type":       {ok(`{"task_id":7,"status":"cancelled","outcome":"cancelled"}`), "invalid-data"},
		"trailing data":          {ok(`null`) + `{}`, "invalid-json"},
		"not an object":          {`[]`, "invalid-envelope"},
	} {
		client, _ := harness(t, func(recorded) (*http.Response, error) { return reply(200, tc.body) }, Options{})
		if _, err := client.Train.CancelTask(ctx, "t"); contractReason(err) != tc.reason {
			t.Errorf("%s: want %s, got %v", name, tc.reason, err)
		}
	}
	client, _ := harness(t, func(recorded) (*http.Response, error) {
		return reply(200, ok(`"`+strings.Repeat("a", maxResponseBytes)+`"`))
	}, Options{})
	if _, err := client.Train.CancelTask(ctx, "t"); contractReason(err) != "response-too-large" {
		t.Errorf("oversized response: got %v", err)
	}
}

func TestNonJSONRedirectNetworkFailureAndTimeout(t *testing.T) {
	html, _ := harness(t, func(recorded) (*http.Response, error) {
		return &http.Response{StatusCode: 502, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	}, Options{})
	if _, err := html.Train.GetTask(ctx, "t"); contractReason(err) != "unexpected-content-type" {
		t.Errorf("html: got %v", err)
	}

	redirect, rt := harness(t, func(recorded) (*http.Response, error) {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://x.example/"}}, Body: http.NoBody}, nil
	}, Options{})
	if _, err := redirect.Train.GetTask(ctx, "t"); contractReason(err) != "unexpected-content-type" || len(rt.requests) != 1 {
		t.Errorf("redirect: got %v after %d requests", err, len(rt.requests))
	}

	network, _ := harness(t, func(recorded) (*http.Response, error) {
		return nil, errors.New("dial failed " + sentinel)
	}, Options{})
	_, err := network.Train.GetTask(ctx, "t")
	var transportErr *TransportError
	if !errors.As(err, &transportErr) || transportErr.Timeout || errors.Is(err, ErrTimeout) ||
		strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), sentinel) {
		t.Errorf("network: got %#v", err)
	}

	slow := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	timeout, err := New("t", Options{BaseURL: base, HTTPClient: slow, Timeout: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := timeout.Train.GetTask(ctx, "t"); !errors.Is(err, ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: got %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	retrying, err := New("t", Options{BaseURL: base, HTTPClient: slow, Retry: RetryPolicy{MaxAttempts: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := retrying.Train.GetTask(cancelled, "t"); !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimeout) {
		t.Errorf("cancelled: got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestConfigurationErrors(t *testing.T) {
	for name, build := range map[string]func() (*Client, error){
		"relative base URL": func() (*Client, error) { return New("t", Options{BaseURL: "api.example.com"}) },
		"missing base URL":  func() (*Client, error) { return New("t", Options{}) },
		"query in base URL": func() (*Client, error) { return New("t", Options{BaseURL: base + "?a=1"}) },
		"empty token":       func() (*Client, error) { return New("", Options{BaseURL: base}) },
		"negative attempts": func() (*Client, error) {
			return New("t", Options{BaseURL: base, Retry: RetryPolicy{MaxAttempts: -1}})
		},
		"negative timeout": func() (*Client, error) { return New("t", Options{BaseURL: base, Timeout: -1}) },
		"missing auth URL": func() (*Client, error) {
			return NewFromClientCredentials(Credentials{ClientID: "a", ClientSecret: "b", Resource: "c"}, Options{BaseURL: base})
		},
		"missing client secret": func() (*Client, error) {
			return NewFromClientCredentials(Credentials{AuthBaseURL: authBase, ClientID: "a", Resource: "c"}, Options{BaseURL: base})
		},
	} {
		var target *ConfigurationError
		if _, err := build(); !errors.As(err, &target) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	client, rt := harness(t, func(recorded) (*http.Response, error) { return reply(200, ok("null")) }, Options{})
	var target *ConfigurationError
	if err := client.Train.DeleteTask(ctx, ""); !errors.As(err, &target) || len(rt.requests) != 0 {
		t.Errorf("empty path parameter: got %v", err)
	}
	client.Close()
	if err := client.Train.DeleteTask(ctx, "t"); !errors.As(err, &target) || len(rt.requests) != 0 {
		t.Errorf("closed client: got %v", err)
	}
}

func TestCallerHTTPClientIsNotModified(t *testing.T) {
	own := &http.Client{}
	if _, err := New("t", Options{BaseURL: base + "/", HTTPClient: own}); err != nil {
		t.Fatal(err)
	}
	if own.CheckRedirect != nil {
		t.Fatal("caller's http.Client was modified")
	}
}

func rendered(values ...any) string {
	var out strings.Builder
	logger := slog.New(slog.NewTextHandler(&out, nil))
	for _, value := range values {
		encoded, _ := json.Marshal(value)
		fmt.Fprintf(&out, "%v %+v %#v %s %q %x %d", value, value, value, value, value, value, value)
		out.Write(encoded)
		logger.Info("value", "value", value)
	}
	return out.String()
}

func TestSensitiveResponseFieldsStayOutOfOutput(t *testing.T) {
	client, _ := harness(t, func(recorded) (*http.Response, error) {
		return reply(200, ok(`{"provider_id":"oss","bucket":"b","region":"r","endpoint":"`+sentinel+`","upload_prefix":"`+sentinel+
			`","access_key_id":"`+sentinel+`","access_key_secret":"`+sentinel+`","security_token":"`+sentinel+
			`","expires_at":"2026-01-01T00:00:00Z","future_field":1}`))
	}, Options{})
	credentials, err := client.Storage.CreateAssetCredentials(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if credentials.AccessKeySecret.Reveal() != sentinel || credentials.SecurityToken.Reveal() != sentinel || credentials.Bucket != "b" {
		t.Fatalf("unexpected credentials: %+v", credentials)
	}
	if out := rendered(credentials, *credentials, credentials.AccessKeySecret, credentials.SecurityToken, client); strings.Contains(out, sentinel) {
		t.Fatalf("secret leaked: %s", out)
	}
	if !strings.Contains(fmt.Sprint(credentials.AccessKeySecret), "[REDACTED]") {
		t.Fatal("secret is not rendered as a placeholder")
	}
}

func TestLiveCosmLinksAndPlainRequestPassword(t *testing.T) {
	client, rt := harness(t, func(r recorded) (*http.Response, error) {
		if strings.HasSuffix(r.Path, "/guest-link") {
			return reply(200, ok(`{"link":"https://live.example.com/r/1","password":"`+sentinel+`","expires_at":"2026-01-01T00:00:00Z"}`))
		}
		return reply(200, ok(`{"link":"`+sentinel+`","expires_at":"2026-01-01T00:00:00Z"}`))
	}, Options{})
	guest, err := client.LiveCosm.CreateGuestLink(ctx, "r", StreamGuestLinkIn{Password: Ptr("guest-pass"), EvictGuests: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	host, err := client.LiveCosm.CreateHostLink(ctx, "r")
	if err != nil {
		t.Fatal(err)
	}
	if rt.requests[0].Body != `{"password":"guest-pass","evict_guests":true}` || rt.requests[0].Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected request: %+v", rt.requests[0])
	}
	if guest.Link != "https://live.example.com/r/1" || guest.Password.Reveal() != sentinel || host.Link.Reveal() != sentinel {
		t.Fatalf("unexpected links: %+v %+v", guest, host)
	}
	if out := rendered(guest, host, *guest, *host); strings.Contains(out, sentinel) {
		t.Fatalf("secret leaked: %s", out)
	}
	empty, _ := harness(t, func(recorded) (*http.Response, error) {
		return reply(403, fixture(t, "fixtures/envelopes/error-403.json"))
	}, Options{})
	_, _ = empty.LiveCosm.CreateGuestLink(ctx, "r", StreamGuestLinkIn{})
}

func TestRetryIsOffByDefault(t *testing.T) {
	failure := fixture(t, "fixtures/envelopes/error-500.json")
	client, rt := harness(t, flaky(
		func() (*http.Response, error) { return reply(503, failure, "Retry-After", "0") },
		func() (*http.Response, error) { return reply(200, ok("null")) },
	), Options{})
	if _, err := client.Train.GetTask(ctx, "t"); !errors.Is(err, ErrServer) || len(rt.requests) != 1 {
		t.Fatalf("got %v after %d requests", err, len(rt.requests))
	}
}

func TestRetryAppliesToSafeOperationsOnly(t *testing.T) {
	success := fixture(t, "fixtures/envelopes/success.json")
	retry := Options{Retry: RetryPolicy{MaxAttempts: 3}}

	safe, rt := harness(t, flaky(unavailable, func() (*http.Response, error) { return reply(200, success) }), retry)
	if page, err := safe.Train.ListTasks(ctx, ListTasksParams{}); err != nil || page.Total != 0 || len(rt.requests) != 2 {
		t.Fatalf("safe GET: err=%v requests=%d", err, len(rt.requests))
	}

	network, rt := harness(t, flaky(
		func() (*http.Response, error) { return nil, errors.New("connection reset") },
		func() (*http.Response, error) { return reply(200, success) },
	), retry)
	if _, err := network.Train.ListTasks(ctx, ListTasksParams{}); err != nil || len(rt.requests) != 2 {
		t.Fatalf("network failure: err=%v requests=%d", err, len(rt.requests))
	}

	nonGet, rt := harness(t, flaky(unavailable, func() (*http.Response, error) { return reply(200, ok("null")) }), retry)
	if err := nonGet.LiveCosm.RemoveMember(ctx, "r", "m"); err != nil || len(rt.requests) != 2 {
		t.Fatalf("safe POST: err=%v requests=%d", err, len(rt.requests))
	}

	failure := fixture(t, "fixtures/envelopes/error-500.json")
	never, rt := harness(t, flaky(
		func() (*http.Response, error) { return reply(503, failure, "Retry-After", "0") },
		func() (*http.Response, error) { return reply(200, ok("null")) },
	), retry)
	if _, err := never.Train.CancelTask(ctx, "t"); !errors.Is(err, ErrServer) || len(rt.requests) != 1 {
		t.Fatalf("cancel: err=%v requests=%d", err, len(rt.requests))
	}

	create, rt := harness(t, flaky(unavailable, func() (*http.Response, error) { return reply(200, ok(room)) }), retry)
	if _, err := create.LiveCosm.CreateRoom(ctx, StreamSessionCreateIn{SpaceID: "s", DurationHours: 1}, ""); contractReason(err) != "invalid-envelope" || len(rt.requests) != 1 {
		t.Fatalf("create room: err=%v requests=%d", err, len(rt.requests))
	}

	download, rt := harness(t, flaky(unavailable, func() (*http.Response, error) { return reply(200, ok("{}")) }), retry)
	if _, err := download.Spaces.CreateFileDownloadURL(ctx, "sp", SpaceFileDownloadIn{}); contractReason(err) != "invalid-envelope" || len(rt.requests) != 1 {
		t.Fatalf("create file download URL: err=%v requests=%d", err, len(rt.requests))
	}

	exhausted, rt := harness(t, func(recorded) (*http.Response, error) { return unavailable() }, retry)
	if _, err := exhausted.Train.ListTasks(ctx, ListTasksParams{}); contractReason(err) != "invalid-envelope" || len(rt.requests) != 3 {
		t.Fatalf("exhausted: err=%v requests=%d", err, len(rt.requests))
	}
}

func credentialsClient(t *testing.T, issue func() (*http.Response, error)) (*Client, *[]recorded, *[]recorded) {
	t.Helper()
	var mu sync.Mutex
	auth, api := &[]recorded{}, &[]recorded{}
	rt := &roundTripper{handle: func(r recorded) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.URL, authBase) {
			*auth = append(*auth, r)
			return issue()
		}
		*api = append(*api, r)
		return reply(200, ok("null"))
	}}
	client, err := NewFromClientCredentials(
		Credentials{AuthBaseURL: authBase, ClientID: "client id", ClientSecret: sentinel, Resource: "https://api.example.com"},
		Options{BaseURL: base, HTTPClient: &http.Client{Transport: rt}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return client, auth, api
}

func TestClientCredentialsIssueLazilyAndOnce(t *testing.T) {
	success := fixture(t, "fixtures/auth/token-success.json")
	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal([]byte(success), &parsed)
	client, auth, api := credentialsClient(t, func() (*http.Response, error) { return reply(200, success) })
	if len(*auth) != 0 {
		t.Fatal("token issued before first use")
	}
	var wait sync.WaitGroup
	for _, id := range []string{"a", "b", "c", "d"} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := client.Train.DeleteTask(ctx, id); err != nil {
				t.Error(err)
			}
		}()
	}
	wait.Wait()
	if err := client.Train.DeleteTask(ctx, "e"); err != nil {
		t.Fatal(err)
	}
	if len(*auth) != 1 || len(*api) != 5 {
		t.Fatalf("auth=%d api=%d", len(*auth), len(*api))
	}
	issue := (*auth)[0]
	wantBasic := "Basic " + base64.StdEncoding.EncodeToString([]byte("client+id:"+sentinel))
	if (*api)[0].Header.Get("Authorization") != "Bearer "+parsed.AccessToken || issue.Header.Get("Authorization") != wantBasic ||
		issue.Method != http.MethodPost || issue.Path != "/api/oauth/token" ||
		issue.Body != "grant_type=client_credentials&resource=https%3A%2F%2Fapi.example.com" {
		t.Fatalf("unexpected token request: %+v", issue)
	}
	if out := rendered(client, *client); strings.Contains(out, sentinel) || strings.Contains(out, parsed.AccessToken) {
		t.Fatal("client output leaked a credential")
	}
	client.Close()
	if client.transport.provider.current != nil {
		t.Fatal("Close kept the cached token")
	}
}

func TestClientCredentialsRefreshAndFallback(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	fail := false
	client, auth, _ := credentialsClient(t, func() (*http.Response, error) {
		if fail {
			return reply(503, `{"error":"temporarily_unavailable"}`)
		}
		return reply(200, `{"access_token":"token","token_type":"Bearer","expires_in":100}`)
	})
	client.transport.provider.now = func() time.Time { return now }
	step := func(advance time.Duration, wantIssues int, wantErr error) {
		t.Helper()
		now = now.Add(advance)
		err := client.Train.DeleteTask(ctx, "a")
		if (wantErr == nil) != (err == nil) || (wantErr != nil && !errors.Is(err, wantErr)) || len(*auth) != wantIssues {
			t.Fatalf("after %v: err=%v issues=%d", advance, err, len(*auth))
		}
	}
	step(0, 1, nil)
	step(89*time.Second, 1, nil) // still fresh: the margin is 10% of the lifetime
	step(2*time.Second, 2, nil)  // inside the margin: refreshed
	fail = true
	step(91*time.Second, 3, nil)       // refresh failed, the old token is still valid
	step(10*time.Second, 4, ErrServer) // expired and the refresh still fails
}

func TestClientCredentialsErrors(t *testing.T) {
	failing, _, api := credentialsClient(t, func() (*http.Response, error) {
		return reply(401, fixture(t, "fixtures/auth/token-error.json"))
	})
	err := failing.Train.DeleteTask(ctx, "a")
	var target *APIError
	if !errors.As(err, &target) || !errors.Is(err, ErrAuthentication) || target.Code != "invalid_client" ||
		target.OperationID != "auth_tokens_issue" || len(*api) != 0 || strings.Contains(rendered(err), sentinel) {
		t.Fatalf("token error: got %#v", err)
	}

	badRequest, _, _ := credentialsClient(t, func() (*http.Response, error) { return reply(400, `{"error":"invalid_target"}`) })
	if err := badRequest.Train.DeleteTask(ctx, "a"); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("400 from auth: got %v", err)
	}

	for name, body := range map[string]string{
		"refresh token":  `{"access_token":"t","token_type":"Bearer","expires_in":60,"refresh_token":"r"}`,
		"wrong type":     `{"access_token":"t","token_type":"MAC","expires_in":60}`,
		"zero lifetime":  `{"access_token":"t","token_type":"Bearer","expires_in":0}`,
		"missing token":  `{"token_type":"Bearer","expires_in":60}`,
		"not an object":  `[]`,
		"string expires": `{"access_token":"t","token_type":"Bearer","expires_in":"60"}`,
	} {
		client, _, _ := credentialsClient(t, func() (*http.Response, error) { return reply(200, body) })
		var target *ContractError
		if err := client.Train.DeleteTask(ctx, "a"); !errors.As(err, &target) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestSpaceAccessTicketFilesSecretsAndInitialCameraTuple(t *testing.T) {
	client, rt := harness(t, func(r recorded) (*http.Response, error) {
		switch {
		case r.Method == http.MethodGet && r.Path == "/api/v1/spaces/sp":
			return reply(200, ok(`{"id":"sp","code":"SP-1","ownership_state":"tenant_owned","origin_kind":"generated",
"source_pipeline":"PP9","title":"Hall","status":"ready","format_version":"v8","entry_relative_key":"scene.pointcosm",
"has_walk_mesh":true,"has_preview_pose":true,"current_version_no":2,"scene_up":"z_up","has_source_splat":true,
"files":[{"role":"source_splat","format":"ply","relative_key":"model.ply","file_name":"model.ply","size_bytes":42,"content_type":"application/octet-stream"}],
"has_poster":false,"revision":1,"etag":"W/\"1\"",
"initial_camera":{"target":[1.5,-2,3.25],"yaw":0,"pitch":0.5,"distance":4,"fov":60,"upAxis":"+Z"},
"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`))
		case r.Method == http.MethodGet && r.Path == "/api/v1/spaces/sp/files":
			return reply(200, ok(`{"space_id":"sp","version_no":2,"items":[
{"role":"source_splat","format":"ply","relative_key":"model.ply","file_name":"model.ply","size_bytes":42,"content_type":"application/octet-stream","sha256":"abc"}]}`))
		case r.Method == http.MethodPost && r.Path == "/api/v1/spaces/sp/files/download":
			return reply(200, ok(`{"role":"source_splat","format":"ply","file_name":"model.ply","size_bytes":42,
"content_type":"application/octet-stream","url":"`+sentinel+`","expires_at":"2026-01-01T00:00:00Z"}`))
		}
		return reply(200, ok(`{"pointcosm_url":"`+sentinel+`","walk_url":"`+sentinel+`","scene_manifest_url":null,
"asset_urls":{},"download_url":"`+sentinel+`","expires_at":"2026-01-01T00:00:00Z"}`))
	}, Options{})
	space, err := client.Spaces.GetSpace(ctx, "sp")
	if err != nil || space.InitialCamera == nil || space.InitialCamera.Target != [3]float64{1.5, -2, 3.25} ||
		space.CurrentVersionNo == nil || *space.CurrentVersionNo != 2 || space.SceneUp == nil || *space.SceneUp != "z_up" ||
		space.HasSourceSplat == nil || !*space.HasSourceSplat || len(space.Files) != 1 || space.Files[0].Role != "source_splat" {
		t.Fatalf("unexpected space: %+v err=%v", space, err)
	}
	files, err := client.Spaces.ListFiles(ctx, "sp")
	if err != nil || files.VersionNo != 2 || len(files.Items) != 1 || files.Items[0].FileName != "model.ply" {
		t.Fatalf("unexpected space files: %+v err=%v", files, err)
	}
	download, err := client.Spaces.CreateFileDownloadURL(ctx, "sp", SpaceFileDownloadIn{
		Role:        Ptr("source_splat"),
		RelativeKey: Ptr("model.ply"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rt.requests[2].Body != `{"role":"source_splat","relative_key":"model.ply"}` || download.URL.Reveal() != sentinel {
		t.Fatalf("unexpected download: %+v", download)
	}
	ticket, err := client.Spaces.CreateAccessTicket(ctx, "sp", SpaceAccessTicketIn{IncludeDownload: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if rt.requests[3].Body != `{"include_download":true}` || ticket.PointcosmURL.Reveal() != sentinel ||
		ticket.DownloadURL == nil || ticket.DownloadURL.Reveal() != sentinel {
		t.Fatalf("unexpected ticket: %+v", ticket)
	}
	if out := rendered(download, *download, download.URL, ticket, *ticket); strings.Contains(out, sentinel) {
		t.Fatalf("space secret leaked: %s", out)
	}
}

func TestGeneratedFilesAreCurrent(t *testing.T) {
	data, err := os.ReadFile("contract_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(Contract.Revision)) {
		t.Fatal("contract_gen.go does not carry the pinned revision")
	}
	for id, op := range loadContract().Operations {
		if op.Method == "" || !strings.HasPrefix(op.Path, "/api/") {
			t.Errorf("operation %s is malformed: %+v", id, op)
		}
	}
}
