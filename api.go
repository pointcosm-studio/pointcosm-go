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

// TrainAPI covers products, training tasks and their output files.
type TrainAPI struct{ t *transport }

func (a *TrainAPI) ListProducts(ctx context.Context, page PageParams) (*PublicProductListOut, error) {
	return call[PublicProductListOut](ctx, a.t, "train_products_list", request{query: page.query()})
}

func (a *TrainAPI) GetProduct(ctx context.Context, productID string) (*PublicProductOut, error) {
	return call[PublicProductOut](ctx, a.t, "train_products_retrieve", request{path: map[string]string{"id": productID}})
}

func (a *TrainAPI) CreateTask(ctx context.Context, in TaskCreateIn) (*TaskOut, error) {
	return call[TaskOut](ctx, a.t, "train_tasks_create", request{body: in})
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

func (a *TrainAPI) GetTaskFinalization(ctx context.Context, taskID string) (*CustomerFinalizationData, error) {
	return call[CustomerFinalizationData](ctx, a.t, "train_tasks_finalization_get", request{path: map[string]string{"id": taskID}})
}

// CancelTask cancels a task that has not started training. It is never retried automatically.
func (a *TrainAPI) CancelTask(ctx context.Context, taskID string) (*TaskCancelOut, error) {
	return call[TaskCancelOut](ctx, a.t, "train_tasks_cancel", request{path: map[string]string{"id": taskID}})
}

func (a *TrainAPI) DeleteTask(ctx context.Context, taskID string) error {
	return callVoid(ctx, a.t, "train_tasks_delete", request{path: map[string]string{"id": taskID}})
}

func (a *TrainAPI) ListArtifacts(ctx context.Context, taskID string, page PageParams) (*ArtifactListOut, error) {
	return call[ArtifactListOut](ctx, a.t, "train_artifacts_list", request{path: map[string]string{"id": taskID}, query: page.query()})
}

func (a *TrainAPI) CreateArtifactDownloadURL(ctx context.Context, taskID, artifactID string) (*ArtifactDownloadOut, error) {
	return call[ArtifactDownloadOut](ctx, a.t, "train_artifacts_create_download_url", request{path: map[string]string{"id": taskID, "artifact_id": artifactID}})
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

// WebhooksAPI covers the webhook configuration and signing-secret rotation.
type WebhooksAPI struct{ t *transport }

func (a *WebhooksAPI) GetConfiguration(ctx context.Context) (*WebhookConfigurationOut, error) {
	return call[WebhookConfigurationOut](ctx, a.t, "webhooks_configuration_retrieve", request{})
}

func (a *WebhooksAPI) UpdateConfiguration(ctx context.Context, in WebhookConfigurationIn) (*WebhookMutationOut, error) {
	return call[WebhookMutationOut](ctx, a.t, "webhooks_configuration_update", request{body: in})
}

func (a *WebhooksAPI) DisableConfiguration(ctx context.Context) (*WebhookConfigurationOut, error) {
	return call[WebhookConfigurationOut](ctx, a.t, "webhooks_configuration_disable", request{})
}

func (a *WebhooksAPI) RotateSecret(ctx context.Context) (*WebhookSecretRotationOut, error) {
	return call[WebhookSecretRotationOut](ctx, a.t, "webhooks_secret_rotate", request{})
}

// BillingAPI covers the green-point account, ledger and purchase orders (read-only).
type BillingAPI struct{ t *transport }

func (a *BillingAPI) GetGreenPointAccount(ctx context.Context) (*PublicGreenPointAccountOut, error) {
	return call[PublicGreenPointAccountOut](ctx, a.t, "billing_green_points_account_retrieve", request{})
}

func (a *BillingAPI) ListGreenPointLedger(ctx context.Context, page PageParams) (*GreenPointCustomerLedgerPage, error) {
	return call[GreenPointCustomerLedgerPage](ctx, a.t, "billing_green_points_ledger_list", request{query: page.query()})
}

// ListPurchaseOrdersParams pages purchase orders by cursor. Zero values use the service defaults.
type ListPurchaseOrdersParams struct {
	Limit int
	// Cursor is the next cursor of the previous page.
	Cursor string
}

func (a *BillingAPI) ListGreenPointPurchaseOrders(ctx context.Context, params ListPurchaseOrdersParams) (*PaymentOrderListData, error) {
	query := setIf(PageParams{Limit: params.Limit}.query(), "cursor", params.Cursor)
	return call[PaymentOrderListData](ctx, a.t, "billing_green_point_purchase_orders_list", request{query: query})
}

// LiveCosmAPI covers LiveCosm scenes and rooms.
//
// Preview: it may change in a minor release.
type LiveCosmAPI struct{ t *transport }

func (a *LiveCosmAPI) GetConfig(ctx context.Context) (*StreamConfigOut, error) {
	return call[StreamConfigOut](ctx, a.t, "stream_config_get", request{})
}

func (a *LiveCosmAPI) ListScenes(ctx context.Context, page PageParams) (*StreamModelPage, error) {
	return call[StreamModelPage](ctx, a.t, "stream_models_list", request{query: page.query()})
}

// RegisterScene registers a training output as a scene. Take AssetID and Key from an
// artifact whose StreamRegisterable is true, and Source from the artifact list's PipelineCode.
func (a *LiveCosmAPI) RegisterScene(ctx context.Context, in StreamModelRegisterIn) (*StreamModelOut, error) {
	return call[StreamModelOut](ctx, a.t, "stream_models_register", request{body: in})
}

func (a *LiveCosmAPI) RevokeScene(ctx context.Context, sceneID string) error {
	return callVoid(ctx, a.t, "stream_models_revoke", request{path: map[string]string{"model_id": sceneID}})
}

// CreateRoom buys and creates a room. It spends green points and is never retried
// automatically. Pass the same idempotencyKey (16 to 128 characters of [A-Za-z0-9_-]) to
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

func (a *LiveCosmAPI) RemoveMember(ctx context.Context, roomID, memberID string) error {
	return callVoid(ctx, a.t, "stream_sessions_member_remove", request{path: map[string]string{"session_id": roomID, "member_id": memberID}})
}
