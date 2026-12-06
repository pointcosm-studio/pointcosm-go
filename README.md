# PointCosm Go SDK

Official Go SDK for the PointCosm customer API. [中文文档](README.zh-CN.md)

- Go 1.22 or later. Standard library only, no dependencies.
- Five namespaces covering all 36 customer operations: `Train`, `Storage`, `Webhooks`, `Billing`
  and the preview `LiveCosm`.
- Safe for concurrent use. Every call takes a `context.Context`.

Status: 0.2.0, early release. The API may change before 1.0.

## Usage

```sh
go get github.com/pointcosm-studio/pointcosm-go
```

```go
import pointcosm "github.com/pointcosm-studio/pointcosm-go"

client, err := pointcosm.NewFromClientCredentials(
	pointcosm.Credentials{
		AuthBaseURL:  os.Getenv("POINTCOSM_AUTH_URL"),
		ClientID:     os.Getenv("POINTCOSM_CLIENT_ID"),
		ClientSecret: os.Getenv("POINTCOSM_CLIENT_SECRET"),
		Resource:     os.Getenv("POINTCOSM_RESOURCE"),
	},
	pointcosm.Options{BaseURL: "https://api.pointcosm.cn"},
)
if err != nil {
	log.Fatal(err)
}
defer client.Close()

products, err := client.Train.ListProducts(ctx, pointcosm.PageParams{Limit: 20})
created, err := client.Storage.CreateAsset(ctx, pointcosm.AssetCreateIn{
	ProductID: products.Items[0].ID,
	Name:      "building-a",
})
```

`BaseURL` and `AuthBaseURL` have no defaults; pass the site you use (for example
`https://api.pointcosm.cn` or `https://api.pointcosm.ai`).

With a token you already hold:

```go
client, err := pointcosm.New(accessToken, pointcosm.Options{BaseURL: "https://api.pointcosm.cn"})
```

`NewFromClientCredentials` is for servers only. Tokens are fetched on first use, cached in memory
only, refreshed shortly before expiry, and dropped by `client.Close()`.

## Operations

| Namespace | Methods |
|---|---|
| `client.Train` | `ListProducts`, `GetProduct`, `CreateTask`, `ListTasks`, `GetTask`, `CancelTask`, `DeleteTask`, `ListArtifacts`, `CreateArtifactDownloadURL` |
| `client.Storage` | `CreateAsset`, `ListAssets`, `CreateAssetCredentials`, `CompleteAssetUpload`, `GetAsset`, `ListAssetFiles`, `CheckAssetAdmission`, `DeleteAsset` |
| `client.Webhooks` | `GetConfiguration`, `UpdateConfiguration`, `DisableConfiguration`, `RotateSecret` |
| `client.Billing` | `GetGreenPointAccount`, `ListGreenPointLedger` |
| `client.LiveCosm` (preview) | `GetConfig`, `ListScenes`, `RegisterScene`, `RevokeScene`, `CreateRoom`, `ListRooms`, `GetRoom`, `StopRoom`, `CreateGuestLink`, `CreateHostLink`, `ListMembers`, `ListVisitors`, `RemoveMember` |

Methods return the decoded `data` of the response envelope.

### Types

Request and response types are generated from the contract and keep its names (`TaskOut`,
`AssetOut`, …).

- UUIDs are `string`, timestamps are `time.Time`, integers are `int64`.
- A field that is nullable or optional is a pointer; slices and maps are nil instead. Use
  `pointcosm.Ptr(v)` for optional request fields.
- Three enums have their own type (`TaskStatus`, `AssetSourceType`, `CustomerFailureCode`). Other
  enum fields are `string`, with the allowed values listed in the field comment.
- Unknown response fields are ignored. A missing required field or an unknown value of a closed
  enum returns a `*ContractError`.

Asset creation is direct upload only. `Admissible: false` from an admission check is a normal
result, not an error.

### LiveCosm (preview)

`client.LiveCosm` may change in a minor release. In production it returns 403 until the service
is deployed and your credentials are granted access.

```go
artifacts, err := client.Train.ListArtifacts(ctx, taskID, pointcosm.PageParams{})
file := artifacts.Items[0] // one whose StreamRegisterable is true
scene, err := client.LiveCosm.RegisterScene(ctx, pointcosm.StreamModelRegisterIn{
	AssetID: *file.AssetID,
	Key:     *file.Key,
	Source:  *artifacts.PipelineCode,
})
room, err := client.LiveCosm.CreateRoom(ctx,
	pointcosm.StreamSessionCreateIn{ModelID: scene.ID, DurationHours: 1},
	idempotencyKey,
)
```

Registration is asynchronous. `RegisterScene` may return a scene whose `Status` is `preparing`;
read it from `ListScenes` until `Status` is `ready` before calling `CreateRoom`. On `failed`, the
reason is in `FailureReason`. `ListVisitors` lists visitors who have left a room; people still
inside are in `ListMembers`.

`CreateRoom` spends green points and is never retried automatically. Repeat it with the same
idempotency key (16–128 characters of `[A-Za-z0-9_-]`) to avoid a second charge; pass `""` to send
none. A room's `Viewers` of `nil` means unknown, not zero.

## Secrets

Signed download URLs, storage credentials, webhook secrets, the webhook URL, LiveCosm guest
passwords and host links are returned as `pointcosm.Secret`. They print as `[REDACTED]` with every
`fmt` verb, in `log/slog` and when re-encoded as JSON; call `.Reveal()` to get the value. The SDK
writes no logs. A custom `HTTPClient` sees tokens and full payloads, so treat it as part of your
own security boundary.

## Errors

| Error | When | Match with |
|---|---|---|
| `*APIError` | The API returned a failure | `errors.As`; `errors.Is` with the sentinels below |
| `*TransportError` | No HTTP response was received | `errors.As`; `errors.Is(err, pointcosm.ErrTimeout)` |
| `*ContractError` | The response did not match the contract | `errors.As` |
| `*ConfigurationError` | Invalid options, or a call after `Close` | `errors.As` |

| Sentinel | Matches an `*APIError` with |
|---|---|
| `ErrAuthentication` | HTTP 401, or rejected client credentials |
| `ErrAuthorization` | HTTP 403 |
| `ErrValidation` | HTTP 422 |
| `ErrRateLimit` | HTTP 429 |
| `ErrServer` | HTTP 5xx |

`*APIError` exposes `StatusCode`, `Code`, `Message`, `Details`, `RequestID`, `OperationID` and
`LocalizedMessage`. `Message` is always the English developer message. Set
`Options.AcceptLanguage` to `zh-Hans`, `zh-Hant` or `en-US` to receive an end-user message in
`LocalizedMessage`.

Errors never carry response bodies, headers or URLs. When your own context is cancelled or its
deadline passes, the returned `*TransportError` also matches `context.Canceled` or
`context.DeadlineExceeded`.

## Timeouts and retries

`Options.Timeout` (default 30s) applies to each attempt; bound the whole call with your context.
Retries are off by default. Setting `Retry: pointcosm.RetryPolicy{MaxAttempts: 3}` retries only
operations the contract marks safe, and only on connection errors, timeouts and HTTP
429/502/503/504, with jittered backoff bounded by `MaxElapsed`. Task creation, cancellation,
deletion, room creation and secret-issuing calls are never retried.

## Contract

Pinned to `pointcosm-sdk-contracts` revision `bbebad947a057e5c4ee9cbfda41d4d5d4db9da7a`, bundle
`0.17.0`; the same values are exported as `pointcosm.Contract`. Types are generated by
`internal/gen`. The build never fetches a contract from the network.

```sh
go run ./internal/importcontract <contracts checkout at that commit> -revision <commit>
go generate ./...
go run ./internal/gen -check && go vet ./... && go test -race ./...
```

A version is released by pushing a `vX.Y.Z` tag. Building locally does not authorize tagging.
