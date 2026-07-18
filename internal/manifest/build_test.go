package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/VediSMM/sdk-tooling/internal/openapi"
)

func TestBuildSortsOperationsAndExtractsProtocolMetadata(t *testing.T) {
	doc, raw, err := openapi.Load("../../testdata/minimal-openapi.json")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Build(doc, raw)
	if err != nil {
		t.Fatal(err)
	}

	if got.SchemaVersion != "1.0.0" {
		t.Fatalf("schema version = %q", got.SchemaVersion)
	}
	if got.ContractVersion != "1.0.0" {
		t.Fatalf("contract version = %q", got.ContractVersion)
	}
	if got.OperationCount != 2 {
		t.Fatalf("operation count = %d", got.OperationCount)
	}
	if got.Operations[0].OperationID != "createPostDraft" {
		t.Fatalf("first operation = %q", got.Operations[0].OperationID)
	}
	if got.Operations[1].OperationID != "ping" {
		t.Fatalf("second operation = %q", got.Operations[1].OperationID)
	}
	if !slices.Contains(got.Operations[0].Capabilities, "idempotency_key") {
		t.Fatal("missing idempotency capability")
	}
	if !slices.Equal(got.Operations[0].Scopes, []string{"posts:write"}) {
		t.Fatalf("scopes = %v", got.Operations[0].Scopes)
	}
}

func TestBuildHashesExactRawBytes(t *testing.T) {
	raw := []byte("exact contract bytes, including trailing whitespace  \n")
	document := validDocument(nil)

	got, err := Build(document, raw)
	if err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.Sum256(raw)
	want := hex.EncodeToString(wantDigest[:])
	if got.ContractSHA256 != want {
		t.Fatalf("contract SHA-256 = %q, want %q", got.ContractSHA256, want)
	}
}

func TestBuildRejectsMissingOperationID(t *testing.T) {
	document := validDocument(map[string]map[string]json.RawMessage{
		"/missing": {"get": rawOperation(t, openapi.Operation{Tags: []string{"test"}})},
	})

	if _, err := Build(document, nil); err == nil || !strings.Contains(err.Error(), "empty operationId") {
		t.Fatalf("Build error = %v, want empty operationId error", err)
	}
}

func TestBuildRejectsDuplicateOperationID(t *testing.T) {
	operation := openapi.Operation{OperationID: "duplicate", Tags: []string{"test"}}
	document := validDocument(map[string]map[string]json.RawMessage{
		"/first":  {"get": rawOperation(t, operation)},
		"/second": {"post": rawOperation(t, operation)},
	})

	if _, err := Build(document, nil); err == nil || !strings.Contains(err.Error(), "duplicate operationId") {
		t.Fatalf("Build error = %v, want duplicate operationId error", err)
	}
}

func TestBuildRequiresExactlyOneTag(t *testing.T) {
	for name, tags := range map[string][]string{
		"no tags":       nil,
		"multiple tags": {"first", "second"},
	} {
		t.Run(name, func(t *testing.T) {
			document := validDocument(map[string]map[string]json.RawMessage{
				"/tags": {"get": rawOperation(t, openapi.Operation{OperationID: "tagged", Tags: tags})},
			})

			if _, err := Build(document, nil); err == nil || !strings.Contains(err.Error(), "exactly one tag") {
				t.Fatalf("Build error = %v, want exactly one tag error", err)
			}
		})
	}
}

func TestBuildInspectsOnlySupportedHTTPMethods(t *testing.T) {
	methods := []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}
	pathItem := map[string]json.RawMessage{
		"connect":    json.RawMessage(`{"this is":"not an operation"}`),
		"parameters": json.RawMessage(`not-json`),
	}
	for _, method := range methods {
		pathItem[method] = rawOperation(t, openapi.Operation{
			OperationID: method,
			Tags:        []string{"test"},
		})
	}
	document := validDocument(map[string]map[string]json.RawMessage{"/methods": pathItem})

	got, err := Build(document, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.OperationCount != len(methods) {
		t.Fatalf("operation count = %d, want %d", got.OperationCount, len(methods))
	}
	gotMethods := make([]string, 0, len(got.Operations))
	for _, operation := range got.Operations {
		gotMethods = append(gotMethods, operation.Method)
	}
	slices.Sort(gotMethods)
	slices.Sort(methods)
	if !slices.Equal(gotMethods, methods) {
		t.Fatalf("methods = %v, want %v", gotMethods, methods)
	}
}

func TestBuildNormalizesOperationMetadata(t *testing.T) {
	operation := openapi.Operation{
		OperationID:    "normalize",
		Tags:           []string{"test"},
		RequiredScopes: []string{"posts:write", "posts:read", "posts:write"},
		RequestBody: &openapi.RequestBody{Content: map[string]openapi.MediaType{
			"multipart/form-data": {},
			"application/json":    {},
		}},
		Responses: map[string]openapi.Response{
			"404": {},
			"200": {},
			"202": {},
		},
	}
	document := validDocument(map[string]map[string]json.RawMessage{
		"/normalize": {"post": rawOperation(t, operation)},
	})

	got, err := Build(document, nil)
	if err != nil {
		t.Fatal(err)
	}
	metadata := got.Operations[0]
	if !slices.Equal(metadata.Scopes, []string{"posts:read", "posts:write"}) {
		t.Fatalf("scopes = %v", metadata.Scopes)
	}
	if !slices.Equal(metadata.RequestContentTypes, []string{"application/json", "multipart/form-data"}) {
		t.Fatalf("content types = %v", metadata.RequestContentTypes)
	}
	if !slices.Equal(metadata.ResponseStatuses, []string{"200", "202", "404"}) {
		t.Fatalf("response statuses = %v", metadata.ResponseStatuses)
	}
}

func TestBuildDetectsAllCapabilitiesWithoutDuplicates(t *testing.T) {
	operation := openapi.Operation{
		OperationID: "capabilities",
		Tags:        []string{"test"},
		Security:    []map[string][]string{{"bearerAuth": {}}},
		Parameters: []openapi.Parameter{
			{Ref: "#/components/parameters/IdempotencyKey"},
			{Ref: "#/components/parameters/IdempotencyKey"},
			{Name: "If-Match", In: "header"},
			{Name: "If-Match", In: "header"},
			{Name: "cursor", In: "query"},
			{Name: "cursor", In: "query"},
		},
		RequestBody: &openapi.RequestBody{Content: map[string]openapi.MediaType{
			"multipart/form-data": {},
		}},
		Responses: map[string]openapi.Response{
			"202": {Content: map[string]openapi.MediaType{
				"application/octet-stream": {Schema: map[string]any{"type": "string", "format": "binary"}},
			}},
		},
	}
	document := validDocument(map[string]map[string]json.RawMessage{
		"/capabilities": {"post": rawOperation(t, operation)},
	})
	document.Components.Parameters = map[string]openapi.Parameter{
		"IdempotencyKey": {Name: "Idempotency-Key", In: "header"},
	}

	got, err := Build(document, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"async_job",
		"authenticated",
		"binary_response",
		"cursor_pagination",
		"idempotency_key",
		"multipart_upload",
		"optimistic_concurrency",
	}
	if !slices.Equal(got.Operations[0].Capabilities, want) {
		t.Fatalf("capabilities = %v, want %v", got.Operations[0].Capabilities, want)
	}
}

func TestBuildRejectsUnresolvedNestedParameterReference(t *testing.T) {
	operation := openapi.Operation{
		OperationID: "unsafe",
		Tags:        []string{"test"},
		Parameters: []openapi.Parameter{
			{Ref: "#/components/parameters/Unsafe"},
		},
	}
	document := validDocument(map[string]map[string]json.RawMessage{
		"/unsafe": {"post": rawOperation(t, operation)},
	})
	document.Components.Parameters = map[string]openapi.Parameter{
		"Unsafe": {
			Ref:  "../parameters.json#/IdempotencyKey",
			Name: "Idempotency-Key",
			In:   "header",
		},
	}

	if _, err := Build(document, nil); err == nil {
		t.Fatal("Build accepted a nested relative parameter reference")
	}
}

func validDocument(paths map[string]map[string]json.RawMessage) openapi.Document {
	return openapi.Document{
		OpenAPI: "3.1.0",
		Info:    openapi.Info{Version: "1.0.0"},
		Paths:   paths,
	}
}

func rawOperation(t *testing.T, operation openapi.Operation) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(operation)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
