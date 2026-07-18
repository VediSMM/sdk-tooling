package manifest

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

func Verify(expected, actual Manifest) error {
	if err := validateNormalized(expected); err != nil {
		return fmt.Errorf("expected manifest is invalid: %w", err)
	}
	if expected.SchemaVersion != actual.SchemaVersion {
		return fmt.Errorf("schema version mismatch: expected %q, got %q", expected.SchemaVersion, actual.SchemaVersion)
	}
	if err := validateNormalized(actual); err != nil {
		return fmt.Errorf("actual manifest is invalid: %w", err)
	}
	if expected.ContractVersion != actual.ContractVersion {
		return fmt.Errorf("contract version mismatch: expected %q, got %q", expected.ContractVersion, actual.ContractVersion)
	}
	if expected.ContractSHA256 != actual.ContractSHA256 {
		return fmt.Errorf("contract SHA-256 mismatch: expected %q, got %q", expected.ContractSHA256, actual.ContractSHA256)
	}
	if expected.OperationCount != actual.OperationCount {
		return fmt.Errorf("operation count mismatch: expected %d, got %d", expected.OperationCount, actual.OperationCount)
	}
	if !reflect.DeepEqual(expected.Operations, actual.Operations) {
		return fmt.Errorf("operation structure mismatch")
	}

	return nil
}

func Marshal(value Manifest) ([]byte, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	return append(encoded, '\n'), nil
}

func validateNormalized(value Manifest) error {
	if value.SchemaVersion != schemaVersion {
		return fmt.Errorf("schema_version must be %q, got %q", schemaVersion, value.SchemaVersion)
	}
	if value.OperationCount != len(value.Operations) {
		return fmt.Errorf("operation_count is %d, but operations contains %d entries", value.OperationCount, len(value.Operations))
	}

	operationIDs := make(map[string]struct{}, len(value.Operations))
	endpoints := make(map[string]struct{}, len(value.Operations))
	for index := range value.Operations {
		operation := value.Operations[index]
		if strings.HasPrefix(operation.Path, "/admin") {
			return fmt.Errorf("administrative path is forbidden: %s", operation.Path)
		}
		if _, exists := operationIDs[operation.OperationID]; exists {
			return fmt.Errorf("duplicate operation %q", operation.OperationID)
		}
		operationIDs[operation.OperationID] = struct{}{}

		endpoint := strings.ToUpper(operation.Method) + " " + operation.Path
		if _, exists := endpoints[endpoint]; exists {
			return fmt.Errorf("duplicate operation for endpoint %s", endpoint)
		}
		endpoints[endpoint] = struct{}{}

		if index > 0 && value.Operations[index-1].OperationID > operation.OperationID {
			return fmt.Errorf("operations must be sorted by operation_id")
		}
		if err := validateSortedUnique(operation.OperationID, "scopes", operation.Scopes); err != nil {
			return err
		}
		if err := validateSortedUnique(operation.OperationID, "request_content_types", operation.RequestContentTypes); err != nil {
			return err
		}
		if err := validateSortedUnique(operation.OperationID, "response_statuses", operation.ResponseStatuses); err != nil {
			return err
		}
		if err := validateSortedUnique(operation.OperationID, "capabilities", operation.Capabilities); err != nil {
			return err
		}
	}

	return nil
}

func validateSortedUnique(operationID, field string, values []string) error {
	for index := 1; index < len(values); index++ {
		switch {
		case values[index-1] == values[index]:
			return fmt.Errorf("operation %q %s must not contain duplicates", operationID, field)
		case values[index-1] > values[index]:
			return fmt.Errorf("operation %q %s must be sorted", operationID, field)
		}
	}
	return nil
}
