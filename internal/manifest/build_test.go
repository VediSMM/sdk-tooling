package manifest

import (
	"slices"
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
