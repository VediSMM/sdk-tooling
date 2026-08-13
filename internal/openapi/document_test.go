package openapi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadReturnsParsedDocumentAndExactRawBytes(t *testing.T) {
	raw := []byte("{\n  \"openapi\": \"3.1.0\",\n  \"info\": {\"version\": \"2.3.4\"},\n  \"paths\": {}\n}\n")
	path := filepath.Join(t.TempDir(), "contract.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	document, gotRaw, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if document.OpenAPI != "3.1.0" {
		t.Fatalf("OpenAPI version = %q", document.OpenAPI)
	}
	if document.Info.Version != "2.3.4" {
		t.Fatalf("contract version = %q", document.Info.Version)
	}
	if !bytes.Equal(gotRaw, raw) {
		t.Fatalf("raw bytes changed:\n got: %q\nwant: %q", gotRaw, raw)
	}
}

func TestLoadRejectsUnsupportedOpenAPIVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contract.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.0.3","info":{"version":"1.0.0"},"paths":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, err := Load(path); err == nil {
		t.Fatal("Load accepted an unsupported OpenAPI version")
	}
}

func TestLoadPreservesNestedComponentSchemas(t *testing.T) {
	document, _, err := Load("../../testdata/minimal-openapi.json")
	if err != nil {
		t.Fatal(err)
	}

	tracking := document.Components.Schemas["TrackingSettings"]
	properties, ok := tracking["properties"].(map[string]any)
	if !ok {
		t.Fatalf("TrackingSettings properties = %#v", tracking["properties"])
	}
	shortenLinks, ok := properties["shorten_links"].(map[string]any)
	if !ok || shortenLinks["type"] != "boolean" || shortenLinks["default"] != false {
		t.Fatalf("TrackingSettings.shorten_links = %#v", properties["shorten_links"])
	}
	addSource, ok := properties["add_source"].(map[string]any)
	if !ok || addSource["type"] != "boolean" || addSource["default"] != false {
		t.Fatalf("TrackingSettings.add_source = %#v", properties["add_source"])
	}

	postCreate := document.Components.Schemas["PostCreateRequest"]
	postProperties, ok := postCreate["properties"].(map[string]any)
	if !ok {
		t.Fatalf("PostCreateRequest properties = %#v", postCreate["properties"])
	}
	options, ok := postProperties["options"].(map[string]any)
	if !ok {
		t.Fatalf("PostCreateRequest.options = %#v", postProperties["options"])
	}
	optionsProperties, ok := options["properties"].(map[string]any)
	if !ok {
		t.Fatalf("PostCreateRequest.options.properties = %#v", options["properties"])
	}
	trackingReference, ok := optionsProperties["tracking"].(map[string]any)
	if !ok || trackingReference["$ref"] != "#/components/schemas/TrackingSettings" {
		t.Fatalf("PostCreateRequest.options.tracking = %#v", optionsProperties["tracking"])
	}
}

func TestOperationAcceptsKnownExactScopeGrammar(t *testing.T) {
	var operation Operation
	err := json.Unmarshal([]byte(`{
		"tags":["Tracking links"],
		"operationId":"scoped",
		"x-required-scopes":["tracking:write","tracking:read","posts:publish","future_resource:read"]
	}`), &operation)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tracking:write", "tracking:read", "posts:publish", "future_resource:read"}
	if !reflect.DeepEqual(operation.RequiredScopes, want) {
		t.Fatalf("required scopes = %v, want %v", operation.RequiredScopes, want)
	}
}

func TestOperationRejectsMalformedOrUnknownScopeArrays(t *testing.T) {
	tests := map[string]string{
		"null":              `null`,
		"object":            `{"tracking:read":true}`,
		"string":            `"tracking:read"`,
		"empty":             `[]`,
		"non-string member": `["tracking:read",42]`,
		"unknown action":    `["tracking:delete"]`,
		"uppercase":         `["Tracking:read"]`,
		"whitespace":        `[" tracking:read"]`,
		"duplicate":         `["tracking:read","tracking:read"]`,
	}

	for name, scopes := range tests {
		t.Run(name, func(t *testing.T) {
			var operation Operation
			raw := `{"tags":["test"],"operationId":"invalid","x-required-scopes":` + scopes + `}`
			err := json.Unmarshal([]byte(raw), &operation)
			if err == nil {
				t.Fatalf("Operation accepted x-required-scopes %s", scopes)
			}
			if !strings.Contains(err.Error(), "x-required-scopes") {
				t.Fatalf("Operation error = %q, want x-required-scopes diagnostic", err)
			}
		})
	}
}

func TestResolveParameterReturnsInlineParameter(t *testing.T) {
	parameter := Parameter{Name: "cursor", In: "query", Required: true}

	got, err := (Document{}).ResolveParameter(parameter)
	if err != nil {
		t.Fatal(err)
	}
	if got != parameter {
		t.Fatalf("resolved parameter = %#v, want %#v", got, parameter)
	}
}

func TestResolveParameterResolvesDirectLocalReference(t *testing.T) {
	want := Parameter{Name: "Idempotency-Key", In: "header", Required: true}
	document := Document{Components: Components{Parameters: map[string]Parameter{
		"IdempotencyKey": want,
	}}}

	got, err := document.ResolveParameter(Parameter{Ref: "#/components/parameters/IdempotencyKey"})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("resolved parameter = %#v, want %#v", got, want)
	}
}

func TestResolveParameterRejectsNonLocalReferences(t *testing.T) {
	for _, reference := range []string{
		"https://example.com/parameters.json#/IdempotencyKey",
		"../parameters.json#/IdempotencyKey",
		"#/components/parameters/IdempotencyKey/extra",
	} {
		t.Run(reference, func(t *testing.T) {
			if _, err := (Document{}).ResolveParameter(Parameter{Ref: reference}); err == nil {
				t.Fatalf("ResolveParameter accepted %q", reference)
			}
		})
	}
}

func TestResolveParameterResolvesNestedLocalReference(t *testing.T) {
	want := Parameter{Name: "If-Match", In: "header", Required: true}
	document := Document{Components: Components{Parameters: map[string]Parameter{
		"Alias":  {Ref: "#/components/parameters/Target"},
		"Target": want,
	}}}

	got, err := document.ResolveParameter(Parameter{Ref: "#/components/parameters/Alias"})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("resolved parameter = %#v, want %#v", got, want)
	}
}

func TestResolveParameterRejectsNestedNonLocalReference(t *testing.T) {
	document := Document{Components: Components{Parameters: map[string]Parameter{
		"Unsafe": {
			Ref:  "https://example.com/parameters.json#/IdempotencyKey",
			Name: "Idempotency-Key",
			In:   "header",
		},
	}}}

	if _, err := document.ResolveParameter(Parameter{Ref: "#/components/parameters/Unsafe"}); err == nil {
		t.Fatal("ResolveParameter accepted a nested remote reference")
	}
}

func TestResolveParameterRejectsReferenceCycle(t *testing.T) {
	document := Document{Components: Components{Parameters: map[string]Parameter{
		"First":  {Ref: "#/components/parameters/Second"},
		"Second": {Ref: "#/components/parameters/First"},
	}}}

	if _, err := document.ResolveParameter(Parameter{Ref: "#/components/parameters/First"}); err == nil {
		t.Fatal("ResolveParameter accepted a reference cycle")
	}
}
