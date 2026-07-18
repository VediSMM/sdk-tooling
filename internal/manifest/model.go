package manifest

type Manifest struct {
	SchemaVersion   string      `json:"schema_version"`
	ContractVersion string      `json:"contract_version"`
	ContractSHA256  string      `json:"contract_sha256"`
	OperationCount  int         `json:"operation_count"`
	Operations      []Operation `json:"operations"`
}

type Operation struct {
	OperationID         string   `json:"operation_id"`
	Method              string   `json:"method"`
	Path                string   `json:"path"`
	Tag                 string   `json:"tag"`
	Authenticated       bool     `json:"authenticated"`
	Scopes              []string `json:"scopes"`
	RequestContentTypes []string `json:"request_content_types"`
	ResponseStatuses    []string `json:"response_statuses"`
	Capabilities        []string `json:"capabilities"`
}
