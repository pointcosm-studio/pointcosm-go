# Changelog

## 0.4.0 - Unreleased

- Refresh to contract bundle `0.19.0` (`pointcosm-sdk-contracts` revision
  `df1f2cd60a7fd5fd073c58bbe28285b81cea311f`), with 50 operations (Train Customer API 0.16.0).
- **Breaking:** Legacy task artifact methods (`Train.ListArtifacts`,
  `Train.CreateArtifactDownloadURL`) and `ArtifactOut`, `ArtifactListOut`, `ArtifactDownloadOut`
  are removed. Locate a completed task's space via `TaskListItem.SpaceID` or
  `TaskDetailOut.SpaceID` (or `Spaces.ListSpaces` with `SourceTaskID`), then list and download
  `.pointcosm`, `.ply` and companion files via `Spaces.ListFiles` and
  `Spaces.CreateFileDownloadURL`.
- Add `Spaces.ListFiles(ctx, spaceID)` and `Spaces.CreateFileDownloadURL(ctx, spaceID, in)` with
  `SpaceFileOut`, `SpaceFileListOut`, `SpaceFileDownloadIn`, and `SpaceFileDownloadOut` (wrapping
  `SpaceFileDownloadOut.URL` as `Secret`).
- Add `SpaceID` on `TaskListItem` and `TaskDetailOut`, and `CurrentVersionNo`, `SceneUp`,
  `HasSourceSplat`, and `Files` on `SpaceOut`.

## 0.3.0 - Unreleased

- Refresh to contract bundle `0.18.0` (`pointcosm-sdk-contracts` revision
  `081e60ba1ef7dd6003a56d1514c8ebe4f135984d`), with 50 operations (Train Customer API 0.15.0).
- **Breaking:** LiveCosm scene registration (`ListScenes`, `RegisterScene`, `RevokeScene` and
  `StreamModel*` types) is removed. `StreamSessionCreateIn` and `StreamSessionOut` replace `ModelID`
  with `SpaceID`; query spaces via `client.Spaces.ListSpaces` (`SourceTaskID`) before calling
  `LiveCosm.CreateRoom`.
- **Breaking:** Single-endpoint `Webhooks` methods (`GetConfiguration`, `UpdateConfiguration`,
  `DisableConfiguration`, `RotateSecret`) are replaced by the 15 multi-endpoint methods
  (`ListEventTypes`, `ListEndpoints`, `CreateEndpoint`, `GetEndpoint`, `UpdateEndpoint`,
  `DeleteEndpoint`, `PauseEndpoint`, `ResumeEndpoint`, `RotateSecret`, `RevokeSecret`,
  `TestEndpoint`, `ReplayEndpoint`, `ListDeliveries`, `GetDelivery`, `ReplayDelivery`).
- Add preview `client.Spaces` (`GetQuota`, `ListSpaces`, `GetSpace`, `CreateAccessTicket`,
  `GetShare`), wrapping signed URLs in `SpaceAccessTicketOut` as `Secret`.
- Add `Train.PreflightInput(ctx, productID, in)` and optional `idempotencyKey` support on
  `Train.CreateTask(ctx, in, idempotencyKey...)`.

## 0.2.0 - 2026-12-06

- Refresh to contract bundle `0.17.0` (`pointcosm-sdk-contracts` revision
  `bbebad947a057e5c4ee9cbfda41d4d5d4db9da7a`), with 36 operations (Train Customer API 0.14.0).
- **Breaking:** LiveCosm scene registration is asynchronous. `StreamModelOut` gains the required
  fields `Status` (`preparing`, `ready` or `failed`) and `FailureReason`. `LiveCosm.RegisterScene`
  may return a scene that is still `preparing`, and only a `ready` scene can open a room.
  Migration: after registering, read the scene from `LiveCosm.ListScenes` until `Status` is
  `ready` before calling `LiveCosm.CreateRoom`; on `failed`, read `FailureReason`.
- **Breaking:** `StreamModelOut.Source` no longer takes `ply:z`, `ply:-z`, `ply:y` and `ply:-y`; a
  response carrying one of them now fails with a `ContractError`. Scenes are all in the v8 format
  and come from `PP5`, `PP6`, `PP7` or `PP9`.
- **Breaking:** this version requires Train Customer API 0.14.0 or later, because `status` and
  `failure_reason` are required on scenes.
- Add `LiveCosm.ListVisitors(ctx, roomID, page)` and the `StreamVisitorPage` and
  `StreamVisitorOut` types: visitors who have left a room, with source, region, watch seconds and
  visit count.
- Add optional `StreamMemberOut.Avatar` and `StreamMemberOut.Source`.
- The other 35 operations and all request types are unchanged.

## 0.1.0 - 2026-12-02

- Initial Go SDK for the PointCosm customer API: `Train`, `Storage`, `Webhooks` and `Billing`
  namespaces plus the preview `LiveCosm` namespace, covering all 35 operations of contract bundle
  `0.16.0` (`pointcosm-sdk-contracts` revision `70115a834d59e81c92c4a6e82d0a95421589d37f`).
- **Breaking** relative to earlier contract bundles, for callers moving from another PointCosm
  SDK: there is no `train.tasks.finalization` method (`GetTaskFinalization`) and no
  `CustomerFinalizationEnvelope`, `CustomerFinalizationData`, `OutputFilesView`,
  `TaskMilestoneTiming` or `SafeTransferProgress` type. `TaskProgress` has no `milestones`,
  `milestone_ordinal`, `transfer`, `observation_status`, `last_observed_at`,
  `observed_elapsed_seconds` or `activity_status`; it has `current_milestone`, `waiting`,
  `preprocess` and the server-computed `percent` and `estimated_remaining_seconds`, where `nil`
  means unknown. To decide whether results can be downloaded, wait for the task to reach `passed`,
  then call `Train.ListArtifacts`.
- Static bearer token and server-side client credentials authentication.
- Envelope and schema checking, typed errors with `errors.Is` sentinels, opt-in retries for safe
  operations, `Secret` wrapping of sensitive response fields, optional `AcceptLanguage`, and an
  optional idempotency key for LiveCosm room creation.
- Standard library only; Go 1.22 or later.
