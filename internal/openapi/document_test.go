package openapi

import (
	"bytes"
	"os"
	"path/filepath"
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
