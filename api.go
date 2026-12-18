package pointcosm

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// Ptr returns a pointer to v, for optional request fields.
func Ptr[T any](v T) *T { return &v }

// PageParams selects a page. Zero values use the service defaults.
type PageParams struct {
	Offset int
	Limit  int
}

func (p PageParams) query() url.Values {
	query := url.Values{}
	if p.Offset != 0 {
		query.Set("offset", strconv.Itoa(p.Offset))
	}
	if p.Limit != 0 {
		query.Set("limit", strconv.Itoa(p.Limit))
	}
	return query
}

func setIf(query url.Values, name, value string) url.Values {
	if value != "" {
		query.Set(name, value)
	}
	return query
}

// TrainAPI covers products, preflight checks and training tasks.
type TrainAPI struct{ t *transport }

func (a *TrainAPI) ListProducts(ctx context.Context, page PageParams) (*PublicProductListOut, error) {
	return call[PublicProductListOut](ctx, a.t, "train_products_list", request{query: page.query()})
}

func (a *TrainAPI) GetProduct(ctx context.Context, productID string) (*PublicProductOut, error) {
	return call[PublicProductOut](ctx, a.t, "train_products_retrieve", request{path: map[string]string{"id": productID}})
}

// PreflightInput checks local file metadata and estimates green-point charges against a product
// without uploading files or freezing balance.
func (a *TrainAPI) PreflightInput(ctx context.Context, productID string, in InputPreflightIn) (*InputPreflightOut, error) {
	return call[InputPreflightOut](ctx, a.t, "train_products_input_preflight", request{
		path: map[string]string{"product_id": productID},
		body: in,
	})
}

// CreateTask creates a training task. It freezes green points and is never retried automatically.
// Optionally pass one idempotencyKey (16 to 128 characters of [A-Za-z0-9_-]) to replay the same
// request without freezing points a second time; omit it or pass "" to send none.
func (a *TrainAPI) CreateTask(ctx context.Context, in TaskCreateIn, idempotencyKey ...string) (*TaskOut, error) {
	if len(idempotencyKey) > 1 {
		return nil, &ConfigurationError{Message: "at most one idempotencyKey is allowed"}
	}
	var key string
	if len(idempotencyKey) == 1 {
		key = idempotencyKey[0]
	}
	return call[TaskOut](ctx, a.t, "train_tasks_create", request{
		body:    in,
		headers: map[string]string{"Idempotency-Key": key},
	})
}

// ListTasksParams filters and pages a task list.
type ListTasksParams struct {
	// Status keeps tasks in any of the given states. Empty means all.
	Status []TaskStatus
	PageParams
}

func (a *TrainAPI) ListTasks(ctx context.Context, params ListTasksParams) (*TaskListOut, error) {
	statuses := make([]string, len(params.Status))
	for index, status := range params.Status {
		statuses[index] = string(status)
	}
	query := setIf(params.query(), "status", strings.Join(statuses, ","))
	return call[TaskListOut](ctx, a.t, "train_tasks_list", request{query: query})
}

func (a *TrainAPI) GetTask(ctx context.Context, taskID string) (*TaskDetailOut, error) {
	return call[TaskDetailOut](ctx, a.t, "train_tasks_retrieve", request{path: map[string]string{"id": taskID}})
}

// CancelTask cancels a task that has not started training. It is never retried automatically.
func (a *TrainAPI) CancelTask(ctx context.Context, taskID string) (*TaskCancelOut, error) {
	return call[TaskCancelOut](ctx, a.t, "train_tasks_cancel", request{path: map[string]string{"id": taskID}})
}

func (a *TrainAPI) DeleteTask(ctx context.Context, taskID string) error {
	return callVoid(ctx, a.t, "train_tasks_delete", request{path: map[string]string{"id": taskID}})
}

// StorageAPI covers input assets. Creation is direct-upload only.
type StorageAPI struct{ t *transport }

func (a *StorageAPI) CreateAsset(ctx context.Context, in AssetCreateIn) (*AssetCreateOut, error) {
	return call[AssetCreateOut](ctx, a.t, "storage_assets_create", request{body: in})
}

// ListAssetsParams filters and pages an asset list.
type ListAssetsParams struct {
	// Status keeps assets in one state, for example "ready". Empty means all.
	Status string
	PageParams
}

func (a *StorageAPI) ListAssets(ctx context.Context, params ListAssetsParams) (*AssetListOut, error) {
	return call[AssetListOut](ctx, a.t, "storage_assets_list", request{query: setIf(params.query(), "status", params.Status)})
}

func (a *StorageAPI) CreateAssetCredentials(ctx context.Context, assetID string) (*StorageCredentialsOut, error) {
	return call[StorageCredentialsOut](ctx, a.t, "storage_assets_create_credentials", request{path: map[string]string{"id": assetID}})
}

func (a *StorageAPI) CompleteAssetUpload(ctx context.Context, assetID string) (*AssetCreateOut, error) {
	return call[AssetCreateOut](ctx, a.t, "storage_assets_complete_upload", request{path: map[string]string{"id": assetID}})
}

func (a *StorageAPI) GetAsset(ctx context.Context, assetID string) (*AssetDetailOut, error) {
	return call[AssetDetailOut](ctx, a.t, "storage_assets_retrieve", request{path: map[string]string{"id": assetID}})
}

func (a *StorageAPI) ListAssetFiles(ctx context.Context, assetID string, page PageParams) (*AssetFileListOut, error) {
	return call[AssetFileListOut](ctx, a.t, "storage_assets_files_list", request{path: map[string]string{"id": assetID}, query: page.query()})
}

// CheckAssetAdmission checks an asset against a product. Admissible false is a normal
// result, not an error.
func (a *StorageAPI) CheckAssetAdmission(ctx context.Context, assetID, productID string) (*AssetAdmissionOut, error) {
	return call[AssetAdmissionOut](ctx, a.t, "storage_assets_admission_check", request{
		path:  map[string]string{"asset_id": assetID},
		query: url.Values{"product_id": {productID}},
	})
}

func (a *StorageAPI) DeleteAsset(ctx context.Context, assetID string) error {
	return callVoid(ctx, a.t, "storage_assets_delete", request{path: map[string]string{"id": assetID}})
}

// SpacesAPI covers read-only 3D spaces, deliverable files, quota, share summary and temporary access tickets.
//
// Preview: it may change in a minor release.
type SpacesAPI struct{ t *transport }

func (a *SpacesAPI) GetQuota(ctx context.Context) (*SpaceQuotaOut, error) {
	return call[SpaceQuotaOut](ctx, a.t, "spaces_quota_retrieve", request{})
}

// ListSpacesParams filters and pages a 3D space list.
type ListSpacesParams struct {
	OriginKind   string
	Status       string
	Shared       *bool
	SourceTaskID string
	Q            string
	PageParams
}

func (a *SpacesAPI) ListSpaces(ctx context.Context, params ListSpacesParams) (*SpacePageOut, error) {
	query := params.query()
	setIf(query, "origin_kind", params.OriginKind)
	setIf(query, "status", params.Status)
	if params.Shared != nil {
		query.Set("shared", strconv.FormatBool(*params.Shared))
	}
	setIf(query, "source_task_id", params.SourceTaskID)
	setIf(query, "q", params.Q)
	return call[SpacePageOut](ctx, a.t, "spaces_list", request{query: query})
}

func (a *SpacesAPI) GetSpace(ctx context.Context, spaceID string) (*SpaceOut, error) {
	return call[SpaceOut](ctx, a.t, "spaces_retrieve", request{path: map[string]string{"space_id": spaceID}})
}

func (a *SpacesAPI) ListFiles(ctx context.Context, spaceID string) (*SpaceFileListOut, error) {
	return call[SpaceFileListOut](ctx, a.t, "spaces_files_list", request{path: map[string]string{"space_id": spaceID}})
}

// CreateFileDownloadURL issues a short-lived signed attachment download URL for a space file.
// It is never retried automatically.
func (a *SpacesAPI) CreateFileDownloadURL(ctx context.Context, spaceID string, in SpaceFileDownloadIn) (*SpaceFileDownloadOut, error) {
	return call[SpaceFileDownloadOut](ctx, a.t, "spaces_files_create_download_url", request{
		path: map[string]string{"space_id": spaceID},
		body: in,
	})
}

// CreateAccessTicket issues short-lived signed scene and optional download URLs for a space.
// It is never retried automatically.
func (a *SpacesAPI) CreateAccessTicket(ctx context.Context, spaceID string, in SpaceAccessTicketIn) (*SpaceAccessTicketOut, error) {
	return call[SpaceAccessTicketOut](ctx, a.t, "spaces_access_ticket_create", request{
		path: map[string]string{"space_id": spaceID},
		body: in,
	})
}

func (a *SpacesAPI) GetShare(ctx context.Context, spaceID string) (*SpaceShareOut, error) {
	return call[SpaceShareOut](ctx, a.t, "spaces_share_retrieve", request{path: map[string]string{"space_id": spaceID}})
}

// WebhooksAPI covers multi-endpoint webhook management, secret rotation and delivery logs.
type WebhooksAPI struct{ t *transport }

func (a *WebhooksAPI) ListEventTypes(ctx context.Context) (*WebhookEventTypeListOut, error) {
	return call[WebhookEventTypeListOut](ctx, a.t, "webhooks_event_types_list", request{})
}

func (a *WebhooksAPI) ListEndpoints(ctx context.Context, page PageParams) (*WebhookEndpointPageOut, error) {
	return call[WebhookEndpointPageOut](ctx, a.t, "webhooks_endpoints_list", request{query: page.query()})
}

func (a *WebhooksAPI) CreateEndpoint(ctx context.Context, in WebhookEndpointCreateIn) (*WebhookEndpointCreatedOut, error) {
	return call[WebhookEndpointCreatedOut](ctx, a.t, "webhooks_endpoints_create", request{body: in})
}

func (a *WebhooksAPI) GetEndpoint(ctx context.Context, endpointID string) (*WebhookEndpointOut, error) {
	return call[WebhookEndpointOut](ctx, a.t, "webhooks_endpoints_retrieve", request{path: map[string]string{"endpoint_id": endpointID}})
}

func (a *WebhooksAPI) UpdateEndpoint(ctx context.Context, endpointID string, in WebhookEndpointUpdateIn) (*WebhookEndpointOut, error) {
	return call[WebhookEndpointOut](ctx, a.t, "webhooks_endpoints_update", request{
		path: map[string]string{"endpoint_id": endpointID},
		body: in,
	})
}

func (a *WebhooksAPI) DeleteEndpoint(ctx context.Context, endpointID string) error {
	return callVoid(ctx, a.t, "webhooks_endpoints_delete", request{path: map[string]string{"endpoint_id": endpointID}})
}

func (a *WebhooksAPI) PauseEndpoint(ctx context.Context, endpointID string) (*WebhookEndpointOut, error) {
	return call[WebhookEndpointOut](ctx, a.t, "webhooks_endpoints_pause", request{path: map[string]string{"endpoint_id": endpointID}})
}

func (a *WebhooksAPI) ResumeEndpoint(ctx context.Context, endpointID string) (*WebhookEndpointOut, error) {
	return call[WebhookEndpointOut](ctx, a.t, "webhooks_endpoints_resume", request{path: map[string]string{"endpoint_id": endpointID}})
}

func (a *WebhooksAPI) RotateSecret(ctx context.Context, endpointID string, in WebhookSecretRotateIn) (*WebhookSecretRotatedOut, error) {
	return call[WebhookSecretRotatedOut](ctx, a.t, "webhooks_secrets_rotate", request{
		path: map[string]string{"endpoint_id": endpointID},
		body: in,
	})
}

func (a *WebhooksAPI) RevokeSecret(ctx context.Context, endpointID string, version int64) (*WebhookEndpointOut, error) {
	return call[WebhookEndpointOut](ctx, a.t, "webhooks_secrets_revoke", request{
		path: map[string]string{"endpoint_id": endpointID, "version": strconv.FormatInt(version, 10)},
	})
}

func (a *WebhooksAPI) TestEndpoint(ctx context.Context, endpointID string, in WebhookTestIn) (*WebhookTestOut, error) {
	return call[WebhookTestOut](ctx, a.t, "webhooks_endpoints_test", request{
		path: map[string]string{"endpoint_id": endpointID},
		body: in,
	})
}

func (a *WebhooksAPI) ReplayEndpoint(ctx context.Context, endpointID string, in WebhookEndpointReplayIn) (*WebhookReplayBatchOut, error) {
	return call[WebhookReplayBatchOut](ctx, a.t, "webhooks_endpoints_replay", request{
		path: map[string]string{"endpoint_id": endpointID},
		body: in,
	})
}

// ListWebhookDeliveriesParams filters and pages webhook delivery logs.
type ListWebhookDeliveriesParams struct {
	EndpointID string
	Status     WebhookDeliveryStatus
	EventType  string
	Trigger    WebhookDeliveryTrigger
	PageParams
}

func (a *WebhooksAPI) ListDeliveries(ctx context.Context, params ListWebhookDeliveriesParams) (*WebhookDeliveryPageOut, error) {
	query := params.query()
	setIf(query, "endpoint_id", params.EndpointID)
	setIf(query, "status", string(params.Status))
	setIf(query, "event_type", params.EventType)
	setIf(query, "trigger", string(params.Trigger))
	return call[WebhookDeliveryPageOut](ctx, a.t, "webhooks_deliveries_list", request{query: query})
}

func (a *WebhooksAPI) GetDelivery(ctx context.Context, deliveryID string) (*WebhookDeliveryDetailOut, error) {
	return call[WebhookDeliveryDetailOut](ctx, a.t, "webhooks_deliveries_retrieve", request{path: map[string]string{"delivery_id": deliveryID}})
}

func (a *WebhooksAPI) ReplayDelivery(ctx context.Context, deliveryID string) (*WebhookDeliveryOut, error) {
	return call[WebhookDeliveryOut](ctx, a.t, "webhooks_deliveries_replay", request{path: map[string]string{"delivery_id": deliveryID}})
}

// BillingAPI covers the green-point account, and ledger (read-only).
type BillingAPI struct{ t *transport }

func (a *BillingAPI) GetGreenPointAccount(ctx context.Context) (*PublicGreenPointAccountOut, error) {
	return call[PublicGreenPointAccountOut](ctx, a.t, "billing_green_points_account_retrieve", request{})
}

func (a *BillingAPI) ListGreenPointLedger(ctx context.Context, page PageParams) (*GreenPointCustomerLedgerPage, error) {
	return call[GreenPointCustomerLedgerPage](ctx, a.t, "billing_green_points_ledger_list", request{query: page.query()})
}

// LiveCosmAPI covers LiveCosm streaming rooms backed by 3D spaces.
//
// Preview: it may change in a minor release.
type LiveCosmAPI struct{ t *transport }

func (a *LiveCosmAPI) GetConfig(ctx context.Context) (*StreamConfigOut, error) {
	return call[StreamConfigOut](ctx, a.t, "stream_config_get", request{})
}

// CreateRoom buys and creates a room for a ready SpaceID. It spends green points and is never
// retried automatically. Pass the same idempotencyKey (16 to 128 characters of [A-Za-z0-9_-]) to
// repeat it without a second charge; pass "" to send none.
func (a *LiveCosmAPI) CreateRoom(ctx context.Context, in StreamSessionCreateIn, idempotencyKey string) (*StreamSessionOut, error) {
	return call[StreamSessionOut](ctx, a.t, "stream_sessions_create", request{
		body:    in,
		headers: map[string]string{"Idempotency-Key": idempotencyKey},
	})
}

// ListRoomsParams filters and pages a room list.
type ListRoomsParams struct {
	// Status keeps rooms in one state, for example "ready". Empty means all.
	Status string
	PageParams
}

func (a *LiveCosmAPI) ListRooms(ctx context.Context, params ListRoomsParams) (*StreamSessionPage, error) {
	return call[StreamSessionPage](ctx, a.t, "stream_sessions_list", request{query: setIf(params.query(), "status", params.Status)})
}

func (a *LiveCosmAPI) GetRoom(ctx context.Context, roomID string) (*StreamSessionOut, error) {
	return call[StreamSessionOut](ctx, a.t, "stream_sessions_get", request{path: map[string]string{"session_id": roomID}})
}

func (a *LiveCosmAPI) StopRoom(ctx context.Context, roomID string) (*StreamSessionOut, error) {
	return call[StreamSessionOut](ctx, a.t, "stream_sessions_stop", request{path: map[string]string{"session_id": roomID}})
}

// CreateGuestLink sets a new guest password; the previous one stops working. The password
// is returned once.
func (a *LiveCosmAPI) CreateGuestLink(ctx context.Context, roomID string, in StreamGuestLinkIn) (*StreamGuestLinkOut, error) {
	return call[StreamGuestLinkOut](ctx, a.t, "stream_sessions_guest_link", request{path: map[string]string{"session_id": roomID}, body: in})
}

// CreateHostLink returns the host link, which is returned only once.
func (a *LiveCosmAPI) CreateHostLink(ctx context.Context, roomID string) (*StreamLinkOut, error) {
	return call[StreamLinkOut](ctx, a.t, "stream_sessions_host_link", request{path: map[string]string{"session_id": roomID}})
}

func (a *LiveCosmAPI) ListMembers(ctx context.Context, roomID string) (*StreamMembersOut, error) {
	return call[StreamMembersOut](ctx, a.t, "stream_sessions_members", request{path: map[string]string{"session_id": roomID}})
}

// ListVisitors lists visitors who have left the room. People still inside are in ListMembers.
func (a *LiveCosmAPI) ListVisitors(ctx context.Context, roomID string, page PageParams) (*StreamVisitorPage, error) {
	return call[StreamVisitorPage](ctx, a.t, "stream_sessions_visitors", request{path: map[string]string{"session_id": roomID}, query: page.query()})
}

func (a *LiveCosmAPI) RemoveMember(ctx context.Context, roomID, memberID string) error {
	return callVoid(ctx, a.t, "stream_sessions_member_remove", request{path: map[string]string{"session_id": roomID, "member_id": memberID}})
}
