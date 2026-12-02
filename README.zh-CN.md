# PointCosm Go SDK

PointCosm 客户 API 的官方 Go SDK。[English](README.md)

- 需要 Go 1.22 或更高版本。只用标准库，没有第三方依赖。
- 五个命名空间覆盖全部 37 个客户接口：`Train`、`Storage`、`Webhooks`、`Billing`，以及预览阶段的
  `LiveCosm`。
- 可并发使用。每个调用都接收 `context.Context`。

状态：0.1.0，早期版本。1.0 之前接口可能调整。

## 使用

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

`BaseURL` 和 `AuthBaseURL` 没有默认值，请传入你使用的站点（例如 `https://api.pointcosm.cn` 或
`https://api.pointcosm.ai`）。

已经持有令牌时：

```go
client, err := pointcosm.New(accessToken, pointcosm.Options{BaseURL: "https://api.pointcosm.cn"})
```

`NewFromClientCredentials` 只用于服务端。令牌在首次调用时获取，只缓存在内存中，临近过期时自动
刷新，`client.Close()` 时丢弃。

## 接口

| 命名空间 | 方法 |
|---|---|
| `client.Train` | `ListProducts`、`GetProduct`、`CreateTask`、`ListTasks`、`GetTask`、`GetTaskFinalization`、`CancelTask`、`DeleteTask`、`ListArtifacts`、`CreateArtifactDownloadURL` |
| `client.Storage` | `CreateAsset`、`ListAssets`、`CreateAssetCredentials`、`CompleteAssetUpload`、`GetAsset`、`ListAssetFiles`、`CheckAssetAdmission`、`DeleteAsset` |
| `client.Webhooks` | `GetConfiguration`、`UpdateConfiguration`、`DisableConfiguration`、`RotateSecret` |
| `client.Billing` | `GetGreenPointAccount`、`ListGreenPointLedger`、`ListGreenPointPurchaseOrders` |
| `client.LiveCosm`（预览） | `GetConfig`、`ListScenes`、`RegisterScene`、`RevokeScene`、`CreateRoom`、`ListRooms`、`GetRoom`、`StopRoom`、`CreateGuestLink`、`CreateHostLink`、`ListMembers`、`RemoveMember` |

方法返回响应信封中解码后的 `data`。

### 类型

请求和响应类型由合同生成，沿用合同中的名字（`TaskOut`、`AssetOut` 等）。

- UUID 是 `string`，时间是 `time.Time`，整数是 `int64`。
- 可为空或可省略的字段是指针；切片和 map 用 nil 表示。可选的请求字段可以用 `pointcosm.Ptr(v)`。
- 三个枚举有独立类型（`TaskStatus`、`AssetSourceType`、`CustomerFailureCode`）。其他枚举字段是
  `string`，允许的取值写在字段注释里。
- `PaymentOrderListItem.Adjustments` 是 `[]json.RawMessage`，按每项的 `type` 自行解码。
- 未知的响应字段会被忽略。缺少必填字段，或封闭枚举出现未知取值时，返回 `*ContractError`。

创建素材只支持直传。准入检查返回 `Admissible: false` 是正常结果，不是错误。

### LiveCosm（预览阶段）

`client.LiveCosm` 的接口可能在次版本中调整。生产环境需等服务端部署并为凭证授权后才可调用，
此前返回 403。

```go
artifacts, err := client.Train.ListArtifacts(ctx, taskID, pointcosm.PageParams{})
file := artifacts.Items[0] // 取 StreamRegisterable 为 true 的一项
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

`CreateRoom` 会扣绿点，SDK 不会自动重试。需要重试时传入同一个幂等键（16 到 128 位字母、数字、
`_`、`-`），不会重复扣费；传 `""` 表示不发送。房间的 `Viewers` 为 `nil` 表示未知，不表示 0。

## 敏感值

签名下载地址、存储凭证、Webhook 密钥、Webhook 地址、LiveCosm 访客密码和房主链接以
`pointcosm.Secret` 返回。在 `fmt` 的所有格式、`log/slog` 以及重新编码为 JSON 时都显示为
`[REDACTED]`，调用 `.Reveal()` 取得原值。SDK 自身不写日志。自定义的 `HTTPClient` 能看到令牌和完整
报文，请把它当作你自己安全边界的一部分。

## 错误

| 错误 | 何时出现 | 判断方式 |
|---|---|---|
| `*APIError` | API 返回失败 | `errors.As`；配合下表的哨兵值用 `errors.Is` |
| `*TransportError` | 没有收到 HTTP 响应 | `errors.As`；`errors.Is(err, pointcosm.ErrTimeout)` |
| `*ContractError` | 响应不符合合同 | `errors.As` |
| `*ConfigurationError` | 选项无效，或 `Close` 之后继续调用 | `errors.As` |

| 哨兵值 | 匹配的 `*APIError` |
|---|---|
| `ErrAuthentication` | HTTP 401，或客户端凭证被拒绝 |
| `ErrAuthorization` | HTTP 403 |
| `ErrValidation` | HTTP 422 |
| `ErrRateLimit` | HTTP 429 |
| `ErrServer` | HTTP 5xx |

`*APIError` 提供 `StatusCode`、`Code`、`Message`、`Details`、`RequestID`、`OperationID` 和
`LocalizedMessage`。`Message` 始终是面向开发者的英文消息。把 `Options.AcceptLanguage` 设为
`zh-Hans`、`zh-Hant` 或 `en-US`，可在 `LocalizedMessage` 中得到面向最终用户的消息。

错误中不会带响应体、请求头或 URL。你自己的 context 被取消或超过期限时，返回的
`*TransportError` 同时匹配 `context.Canceled` 或 `context.DeadlineExceeded`。

## 超时与重试

`Options.Timeout`（默认 30 秒）作用于每一次尝试；整个调用的时限请用 context 控制。重试默认关闭。
设置 `Retry: pointcosm.RetryPolicy{MaxAttempts: 3}` 后，只重试合同标记为安全的接口，且只在连接
错误、超时和 HTTP 429/502/503/504 时重试，退避带抖动并受 `MaxElapsed` 限制。创建任务、取消、
删除、创建房间和签发密钥类接口永不重试。

## 合同

固定在 `pointcosm-sdk-contracts` 提交 `aa2ca9aac8752d8e092d4fe0db6fff25c988154d`、bundle
`0.14.1`，同样的值以 `pointcosm.Contract` 导出。类型由 `internal/gen` 生成。构建过程不会从网络
获取合同。

```sh
go run ./internal/importcontract <检出到该提交的合同仓库> -revision <commit>
go generate ./...
go run ./internal/gen -check && go vet ./... && go test -race ./...
```

推送 `vX.Y.Z` 形式的 tag 即发布一个版本。本地构建不代表获得打 tag 的授权。
