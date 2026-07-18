package manifest

import (
	"bytes"
	"strings"
	"testing"
)

func TestVerifyAcceptsExactManifest(t *testing.T) {
	value := verificationFixture()

	if err := Verify(value, value); err != nil {
		t.Fatalf("Verify exact manifest: %v", err)
	}
}

func TestVerifyRejectsChangedContractHash(t *testing.T) {
	expected := verificationFixture()
	actual := verificationFixture()
	actual.ContractSHA256 = strings.Repeat("b", 64)

	err := Verify(expected, actual)
	if err == nil || !strings.Contains(err.Error(), "contract SHA-256 mismatch") {
		t.Fatalf("Verify error = %v, want contract SHA-256 mismatch", err)
	}
}

func TestVerifyRejectsMissingOperation(t *testing.T) {
	expected := verificationFixture()
	actual := verificationFixture()
	actual.Operations = actual.Operations[:1]
	actual.OperationCount = len(actual.Operations)

	err := Verify(expected, actual)
	if err == nil || !strings.Contains(err.Error(), "operation count mismatch") {
		t.Fatalf("Verify error = %v, want operation count mismatch", err)
	}
}

func TestVerifyRejectsAdministrativePath(t *testing.T) {
	value := verificationFixture()
	value.Operations[0].Method = "get"
	value.Operations[0].Path = "/admin/users"

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "administrative path is forbidden: /admin/users") {
		t.Fatalf("Verify error = %v, want administrative path error", err)
	}
}

func TestVerifyRejectsEveryOperationFieldDrift(t *testing.T) {
	tests := map[string]func(*Operation){
		"operation ID":          func(operation *Operation) { operation.OperationID = "changed" },
		"method":                func(operation *Operation) { operation.Method = "put" },
		"path":                  func(operation *Operation) { operation.Path = "/changed" },
		"tag":                   func(operation *Operation) { operation.Tag = "changed" },
		"authentication":        func(operation *Operation) { operation.Authenticated = !operation.Authenticated },
		"scopes":                func(operation *Operation) { operation.Scopes = []string{"posts:read"} },
		"request content types": func(operation *Operation) { operation.RequestContentTypes = []string{"text/plain"} },
		"response statuses":     func(operation *Operation) { operation.ResponseStatuses = []string{"204"} },
		"capabilities":          func(operation *Operation) { operation.Capabilities = []string{"binary_response"} },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			expected := verificationFixture()
			actual := verificationFixture()
			mutate(&actual.Operations[0])

			if err := Verify(expected, actual); err == nil {
				t.Fatalf("Verify accepted %s drift", name)
			}
		})
	}
}

func TestVerifyRejectsTopLevelFieldDrift(t *testing.T) {
	tests := map[string]struct {
		mutate  func(*Manifest)
		message string
	}{
		"schema version": {
			mutate:  func(value *Manifest) { value.SchemaVersion = "2.0.0" },
			message: "schema version mismatch",
		},
		"contract version": {
			mutate:  func(value *Manifest) { value.ContractVersion = "2.0.0" },
			message: "contract version mismatch",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			expected := verificationFixture()
			actual := verificationFixture()
			test.mutate(&actual)

			err := Verify(expected, actual)
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("Verify error = %v, want %s", err, test.message)
			}
		})
	}
}

func TestVerifyRejectsDuplicateOperation(t *testing.T) {
	value := verificationFixture()
	value.Operations = append(value.Operations, cloneOperation(value.Operations[1]))
	value.OperationCount = len(value.Operations)

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "duplicate operation") {
		t.Fatalf("Verify error = %v, want duplicate operation error", err)
	}
}

func TestVerifyRejectsDuplicateEndpoint(t *testing.T) {
	value := verificationFixture()
	duplicate := cloneOperation(value.Operations[1])
	duplicate.OperationID = "thirdOperation"
	value.Operations = append(value.Operations, duplicate)
	value.OperationCount = len(value.Operations)

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "duplicate operation") {
		t.Fatalf("Verify error = %v, want duplicate operation error", err)
	}
}

func TestVerifyRejectsUnsortedOperationList(t *testing.T) {
	value := verificationFixture()
	value.Operations[0], value.Operations[1] = value.Operations[1], value.Operations[0]

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "operations must be sorted") {
		t.Fatalf("Verify error = %v, want unsorted operations error", err)
	}
}

func TestVerifyRejectsUnsortedNestedList(t *testing.T) {
	tests := map[string]func(*Operation){
		"scopes": func(operation *Operation) {
			operation.Scopes = []string{"posts:write", "posts:read"}
		},
		"request content types": func(operation *Operation) {
			operation.RequestContentTypes = []string{"text/plain", "application/json"}
		},
		"response statuses": func(operation *Operation) {
			operation.ResponseStatuses = []string{"404", "200"}
		},
		"capabilities": func(operation *Operation) {
			operation.Capabilities = []string{"idempotency_key", "authenticated"}
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			value := verificationFixture()
			mutate(&value.Operations[0])

			err := Verify(value, value)
			if err == nil || !strings.Contains(err.Error(), "must be sorted") {
				t.Fatalf("Verify error = %v, want unsorted %s error", err, name)
			}
		})
	}
}

func TestVerifyRejectsDuplicateNestedListValue(t *testing.T) {
	value := verificationFixture()
	value.Operations[0].Scopes = []string{"posts:read", "posts:read"}

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "must not contain duplicates") {
		t.Fatalf("Verify error = %v, want duplicate list value error", err)
	}
}

func TestVerifyRejectsInconsistentOperationCount(t *testing.T) {
	value := verificationFixture()
	value.OperationCount++

	err := Verify(value, value)
	if err == nil || !strings.Contains(err.Error(), "operation_count") {
		t.Fatalf("Verify error = %v, want inconsistent operation_count error", err)
	}
}

func TestMarshalAppendsExactlyOneTrailingNewline(t *testing.T) {
	encoded, err := Marshal(verificationFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(encoded, []byte("\n")) {
		t.Fatalf("Marshal output has no trailing newline: %q", encoded)
	}
	if bytes.HasSuffix(encoded, []byte("\n\n")) {
		t.Fatalf("Marshal output has multiple trailing newlines: %q", encoded)
	}
	if !bytes.Contains(encoded, []byte("\n  \"schema_version\"")) {
		t.Fatalf("Marshal output is not indented: %q", encoded)
	}
}

func verificationFixture() Manifest {
	return Manifest{
		SchemaVersion:   "1.0.0",
		ContractVersion: "1.2.3",
		ContractSHA256:  strings.Repeat("a", 64),
		OperationCount:  2,
		Operations: []Operation{
			{
				OperationID:         "createPost",
				Method:              "post",
				Path:                "/posts",
				Tag:                 "posts",
				Authenticated:       true,
				Scopes:              []string{"posts:read", "posts:write"},
				RequestContentTypes: []string{"application/json", "text/plain"},
				ResponseStatuses:    []string{"201", "400"},
				Capabilities:        []string{"authenticated", "idempotency_key"},
			},
			{
				OperationID:         "getPost",
				Method:              "get",
				Path:                "/posts/{id}",
				Tag:                 "posts",
				Authenticated:       false,
				Scopes:              []string{},
				RequestContentTypes: []string{},
				ResponseStatuses:    []string{"200", "404"},
				Capabilities:        []string{},
			},
		},
	}
}

func cloneOperation(source Operation) Operation {
	result := source
	result.Scopes = append([]string{}, source.Scopes...)
	result.RequestContentTypes = append([]string{}, source.RequestContentTypes...)
	result.ResponseStatuses = append([]string{}, source.ResponseStatuses...)
	result.Capabilities = append([]string{}, source.Capabilities...)
	return result
}
