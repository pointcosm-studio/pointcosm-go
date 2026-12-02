# Changelog

## 0.1.0 - Unreleased

- Initial Go SDK for the PointCosm customer API: `Train`, `Storage`, `Webhooks` and `Billing`
  namespaces plus the preview `LiveCosm` namespace, covering all 37 operations of contract bundle
  `0.14.1` (`pointcosm-sdk-contracts` revision `aa2ca9aac8752d8e092d4fe0db6fff25c988154d`).
- Static bearer token and server-side client credentials authentication.
- Envelope and schema checking, typed errors with `errors.Is` sentinels, opt-in retries for safe
  operations, `Secret` wrapping of sensitive response fields, optional `AcceptLanguage`, and an
  optional idempotency key for LiveCosm room creation.
- Standard library only; Go 1.22 or later.
