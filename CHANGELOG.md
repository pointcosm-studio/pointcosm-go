# Changelog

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
