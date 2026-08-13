package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/VediSMM/sdk-tooling/internal/openapi"
)

const schemaVersion = "1.0.0"

var supportedMethods = []string{
	"get",
	"post",
	"put",
	"patch",
	"delete",
	"head",
	"options",
	"trace",
}

func Build(document openapi.Document, raw []byte) (Manifest, error) {
	if document.OpenAPI != "3.1.0" {
		return Manifest{}, fmt.Errorf("unsupported OpenAPI version %q", document.OpenAPI)
	}
	if document.Info.Version == "" {
		return Manifest{}, fmt.Errorf("OpenAPI info.version is required")
	}

	operations := make([]Operation, 0)
	operationIDs := make(map[string]struct{})
	paths := sortedKeys(document.Paths)

	for _, path := range paths {
		pathItem := document.Paths[path]
		for _, method := range supportedMethods {
			rawOperation, ok := pathItem[method]
			if !ok {
				continue
			}

			operation, err := buildOperation(document, method, path, rawOperation)
			if err != nil {
				return Manifest{}, err
			}
			if _, duplicate := operationIDs[operation.OperationID]; duplicate {
				return Manifest{}, fmt.Errorf("duplicate operationId %q", operation.OperationID)
			}
			operationIDs[operation.OperationID] = struct{}{}
			operations = append(operations, operation)
		}
	}

	sort.Slice(operations, func(i, j int) bool {
		return operations[i].OperationID < operations[j].OperationID
	})

	digest := sha256.Sum256(raw)
	return Manifest{
		SchemaVersion:   schemaVersion,
		ContractVersion: document.Info.Version,
		ContractSHA256:  hex.EncodeToString(digest[:]),
		OperationCount:  len(operations),
		Operations:      operations,
	}, nil
}

func buildOperation(document openapi.Document, method, path string, raw json.RawMessage) (Operation, error) {
	var source openapi.Operation
	if err := json.Unmarshal(raw, &source); err != nil {
		return Operation{}, fmt.Errorf("decode %s %s operation: %w", method, path, err)
	}
	if source.OperationID == "" {
		return Operation{}, fmt.Errorf("%s %s has an empty operationId", method, path)
	}
	if len(source.Tags) != 1 {
		return Operation{}, fmt.Errorf("operation %q must have exactly one tag", source.OperationID)
	}

	result := Operation{
		OperationID:         source.OperationID,
		Method:              method,
		Path:                path,
		Tag:                 source.Tags[0],
		Authenticated:       hasBearerAuthentication(source.Security),
		Scopes:              sortedUnique(source.RequiredScopes),
		RequestContentTypes: make([]string, 0),
		ResponseStatuses:    sortedKeys(source.Responses),
		Capabilities:        make([]string, 0),
	}

	if source.RequestBody != nil {
		result.RequestContentTypes = sortedKeys(source.RequestBody.Content)
	}

	capabilities, err := operationCapabilities(document, source, result.Authenticated)
	if err != nil {
		return Operation{}, fmt.Errorf("operation %q: %w", source.OperationID, err)
	}
	result.Capabilities = capabilities

	return result, nil
}

func operationCapabilities(document openapi.Document, operation openapi.Operation, authenticated bool) ([]string, error) {
	capabilities := make([]string, 0)
	if authenticated {
		capabilities = append(capabilities, "authenticated")
	}

	for _, parameter := range operation.Parameters {
		resolved, err := document.ResolveParameter(parameter)
		if err != nil {
			return nil, err
		}

		switch {
		case resolved.In == "header" && resolved.Name == "Idempotency-Key":
			capabilities = appendUnique(capabilities, "idempotency_key")
		case resolved.In == "header" && resolved.Name == "If-Match":
			capabilities = appendUnique(capabilities, "optimistic_concurrency")
		case resolved.In == "query" && resolved.Name == "cursor":
			capabilities = appendUnique(capabilities, "cursor_pagination")
		}
	}

	if operation.RequestBody != nil {
		if _, ok := operation.RequestBody.Content["multipart/form-data"]; ok {
			capabilities = append(capabilities, "multipart_upload")
		}
	}
	if hasBinaryResponse(operation.Responses) {
		capabilities = append(capabilities, "binary_response")
	}
	if hasSuccessfulResponseHeader(operation.Responses, "ETag") {
		capabilities = append(capabilities, "etag_response")
	}
	if _, ok := operation.Responses["202"]; ok {
		capabilities = append(capabilities, "async_job")
	}
	if _, ok := operation.Responses["503"]; ok {
		capabilities = append(capabilities, "service_unavailable")
	}

	return sortedUnique(capabilities), nil
}

func hasSuccessfulResponseHeader(responses map[string]openapi.Response, name string) bool {
	for status, response := range responses {
		if !is2xxStatus(status) {
			continue
		}
		for header := range response.Headers {
			if strings.EqualFold(header, name) {
				return true
			}
		}
	}
	return false
}

func hasBearerAuthentication(security []map[string][]string) bool {
	for _, requirement := range security {
		if _, ok := requirement["bearerAuth"]; ok {
			return true
		}
	}
	return false
}

func hasBinaryResponse(responses map[string]openapi.Response) bool {
	for status, response := range responses {
		if !is2xxStatus(status) {
			continue
		}
		for _, mediaType := range response.Content {
			if format, ok := mediaType.Schema["format"].(string); ok && format == "binary" {
				return true
			}
		}
	}
	return false
}

func is2xxStatus(status string) bool {
	if strings.EqualFold(status, "2XX") {
		return true
	}
	code, err := strconv.Atoi(status)
	return err == nil && code >= 200 && code <= 299
}

func appendUnique(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func sortedUnique(values []string) []string {
	result := append([]string{}, values...)
	sort.Strings(result)
	return slices.Compact(result)
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
