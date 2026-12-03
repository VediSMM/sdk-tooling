# VediSMM SDK Tooling

[Русская версия](README.ru.md)

`sdk-tooling` provides deterministic tooling and conformance assets for VediSMM SDK maintainers. It builds an operation manifest from the versioned OpenAPI contract, verifies a stored manifest against that contract, and validates and indexes the canonical JSON fixtures.

This repository does not generate SDK code and is not a runtime dependency of any SDK. Generated SDKs do not import, embed, or execute it.

## Requirements

- Go 1.25.5
- The `api-contract` repository checked out next to this repository when running the manifest commands below

Run all commands from the repository root.

## Consumer workflow

Build a deterministic operation manifest from the canonical OpenAPI contract:

```bash
go run ./cmd/sdk-tooling manifest --contract ../api-contract/openapi/openapi.json --output /tmp/vedismm-sdk-operations.json
```

Verify that the stored manifest still matches the contract:

```bash
go run ./cmd/sdk-tooling verify --contract ../api-contract/openapi/openapi.json --manifest /tmp/vedismm-sdk-operations.json
```

Validate every conformance fixture and deterministically regenerate `fixtures/index.json`:

```bash
go run ./cmd/sdk-tooling fixtures --directory fixtures
```

Run the full race-enabled test suite:

```bash
go test ./... -race
```

The three CLI commands are silent on success; `go test` prints its normal package results. A validation or drift failure returns a non-zero exit code and writes a diagnostic to standard error.

## Manifest metadata

Operation tags are preserved exactly so SDK generators can assign `Tracking links` and `Tracking analytics` to their corresponding service surfaces without relying on operation names. `x-required-scopes` must be a non-empty array of unique exact scopes in the `<resource>:read`, `<resource>:write`, or `<resource>:publish` grammar; manifest scopes are sorted deterministically.

Capabilities are derived from protocol signals in the contract. In addition to authentication, multipart, binary, and asynchronous-operation metadata, the manifest records cursor parameters, `Idempotency-Key`, `If-Match`, successful `ETag` response headers, and declared `503` responses as `cursor_pagination`, `idempotency_key`, `optimistic_concurrency`, `etag_response`, and `service_unavailable`. Component schemas remain available to parser consumers with nested objects and `$ref` values intact, including `TrackingSettings` under post options.

Clients that receive the inactive_account problem should show the connected-account action and refresh calendar readiness after the owner reconnects. A transient provider_unavailable error calls for checking again later. Recover only copies with a confirmed skipped status. The versioned API contract defines CSV preview and commit, current scopes, and idempotency requirements.

## Repository contents

- `cmd/sdk-tooling` — the `manifest`, `verify`, and `fixtures` CLI commands.
- `conformance/manifest.schema.json` — JSON Schema for the generated operation manifest.
- `fixtures` — safe, canonical HTTP, pagination, and webhook conformance vectors plus their generated integrity index.
- `internal` — contract loading, manifest construction and verification, and secure fixture validation.

The fixture index records exact byte lengths and SHA-256 digests. Do not edit `fixtures/index.json` manually; regenerate it with the documented `fixtures` command and review the resulting diff.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) for the RED-first development and deterministic regeneration workflow. Report security concerns privately as described in [SECURITY.md](SECURITY.md), and never put real secrets, tokens, or credentials in fixtures or tests.

## License

Licensed under the [MIT License](LICENSE).
