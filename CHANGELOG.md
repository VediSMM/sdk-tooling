# Changelog

## [0.3.0] - 2026-12-03

- Document calendar readiness, confirmed recovery, and the two-step CSV flow.
- Add a canonical inactive-account problem fixture.

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-08-15

### Added

- Preserve nested OpenAPI component schemas for SDK model consumers.
- Derive successful `ETag` and declared `503` operation capabilities from response metadata.

### Changed

- Validate `x-required-scopes` as non-empty unique exact scope arrays and continue emitting them in deterministic order.
- Expand the conformance contract and bilingual guidance for tracking tags, scopes, cursor pagination, idempotency, and optimistic concurrency.

## [0.1.0] - 2026-07-18

### Added

- Deterministic OpenAPI operation manifest generation and drift verification.
- Secure conformance fixture validation and integrity index regeneration.
- Canonical conformance fixtures and a JSON Schema for operation manifests.
- English and Russian usage guides, contribution and security policies, and cross-platform CI.
