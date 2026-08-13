package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const parameterReferencePrefix = "#/components/parameters/"

var scopePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*:(?:read|write|publish)$`)

type Document struct {
	OpenAPI    string                                `json:"openapi"`
	Info       Info                                  `json:"info"`
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components Components                            `json:"components"`
}

type Info struct {
	Version string `json:"version"`
}

type Components struct {
	Parameters map[string]Parameter `json:"parameters"`
	Schemas    map[string]Schema    `json:"schemas"`
}

type Schema map[string]any

type Parameter struct {
	Ref      string `json:"$ref,omitempty"`
	Name     string `json:"name,omitempty"`
	In       string `json:"in,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type MediaType struct {
	Schema map[string]any `json:"schema,omitempty"`
}

type RequestBody struct {
	Required bool                 `json:"required"`
	Content  map[string]MediaType `json:"content"`
}

type Response struct {
	Ref     string                     `json:"$ref,omitempty"`
	Headers map[string]json.RawMessage `json:"headers,omitempty"`
	Content map[string]MediaType       `json:"content,omitempty"`
}

type Operation struct {
	Tags           []string              `json:"tags"`
	OperationID    string                `json:"operationId"`
	Security       []map[string][]string `json:"security"`
	RequiredScopes []string              `json:"x-required-scopes,omitempty"`
	Parameters     []Parameter           `json:"parameters"`
	RequestBody    *RequestBody          `json:"requestBody,omitempty"`
	Responses      map[string]Response   `json:"responses"`
}

func (o *Operation) UnmarshalJSON(data []byte) error {
	type operation Operation

	var decoded operation
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	rawScopes, present := fields["x-required-scopes"]
	if !present {
		*o = Operation(decoded)
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(rawScopes), []byte("null")) {
		return fmt.Errorf("x-required-scopes must be a non-empty array of exact scopes")
	}

	var scopes []string
	if err := json.Unmarshal(rawScopes, &scopes); err != nil {
		return fmt.Errorf("x-required-scopes must be a non-empty string array: %w", err)
	}
	if len(scopes) == 0 {
		return fmt.Errorf("x-required-scopes must be a non-empty array")
	}
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if !scopePattern.MatchString(scope) {
			return fmt.Errorf("x-required-scopes contains unknown or malformed scope %q", scope)
		}
		if _, duplicate := seen[scope]; duplicate {
			return fmt.Errorf("x-required-scopes contains duplicate scope %q", scope)
		}
		seen[scope] = struct{}{}
	}

	decoded.RequiredScopes = scopes
	*o = Operation(decoded)
	return nil
}

func Load(path string) (Document, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Document{}, nil, fmt.Errorf("read OpenAPI document: %w", err)
	}

	var document Document
	if err := json.Unmarshal(raw, &document); err != nil {
		return Document{}, nil, fmt.Errorf("decode OpenAPI document: %w", err)
	}

	if document.OpenAPI != "3.1.0" {
		return Document{}, nil, fmt.Errorf("unsupported OpenAPI version %q", document.OpenAPI)
	}

	return document, raw, nil
}

func (d Document) ResolveParameter(parameter Parameter) (Parameter, error) {
	return d.resolveParameter(parameter, make(map[string]struct{}))
}

func (d Document) resolveParameter(parameter Parameter, visited map[string]struct{}) (Parameter, error) {
	if parameter.Ref == "" {
		return parameter, nil
	}

	if !strings.HasPrefix(parameter.Ref, parameterReferencePrefix) {
		return Parameter{}, fmt.Errorf("unsupported parameter reference %q", parameter.Ref)
	}

	name := strings.TrimPrefix(parameter.Ref, parameterReferencePrefix)
	if name == "" || strings.Contains(name, "/") {
		return Parameter{}, fmt.Errorf("unsupported parameter reference %q", parameter.Ref)
	}
	if _, seen := visited[parameter.Ref]; seen {
		return Parameter{}, fmt.Errorf("cyclic parameter reference %q", parameter.Ref)
	}
	visited[parameter.Ref] = struct{}{}

	resolved, ok := d.Components.Parameters[name]
	if !ok {
		return Parameter{}, fmt.Errorf("parameter reference %q does not exist", parameter.Ref)
	}

	return d.resolveParameter(resolved, visited)
}
