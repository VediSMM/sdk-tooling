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
