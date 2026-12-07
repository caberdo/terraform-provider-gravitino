package models

// Schema mirrors the `Schema` component of the Gravitino v1.3.0 OpenAPI spec
// (docs/open-api/schemas.yaml).
type Schema struct {
	Name       string            `json:"name"`
	Comment    string            `json:"comment,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
	Audit      *Audit            `json:"audit,omitempty"`
}

type SchemaResponse struct {
	Code   int    `json:"code"`
	Schema Schema `json:"schema"`
}

// SchemaCreateRequest mirrors `SchemaCreateRequest`: name (required), comment,
// properties, and the Gravitino 2.0.0 secretBindings/secretReferences additions.
type SchemaCreateRequest struct {
	Name             string                     `json:"name"`
	Comment          string                     `json:"comment,omitempty"`
	Properties       map[string]string          `json:"properties,omitempty"`
	SecretBindings   map[string]SecretBinding   `json:"secretBindings,omitempty"`
	SecretReferences map[string]SecretReference `json:"secretReferences,omitempty"`
}

// SchemaUpdateRequest mirrors `SchemaUpdatesRequest`. The spec's
// `SchemaUpdateRequest` oneOf only allows property updates (setProperty,
// removeProperty) and, since Gravitino 2.0.0, setSecretBinding and
// setSecretReference, so there is deliberately no rename/comment update here:
// those schema fields are not updateable through the REST API.
type SchemaUpdateRequest struct {
	Updates []interface{} `json:"updates"`
}

// NewSetSchemaPropertyRequest builds a `SetSchemaPropertyRequest`.
func NewSetSchemaPropertyRequest(property, value string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
		Value    string `json:"value"`
	}{
		Type:     "setProperty",
		Property: property,
		Value:    value,
	}
}

// NewRemoveSchemaPropertyRequest builds a `RemoveSchemaPropertyRequest`.
func NewRemoveSchemaPropertyRequest(property string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
	}{
		Type:     "removeProperty",
		Property: property,
	}
}

// NewSetSchemaSecretBindingRequest builds a `SetSchemaSecretBindingRequest`, the
// Gravitino 2.0.0 update request that writes a plaintext secret through a
// provider and persists a URN as the property value.
func NewSetSchemaSecretBindingRequest(property string, binding SecretBinding) interface{} {
	return struct {
		Type      string `json:"@type"`
		Property  string `json:"property"`
		Provider  string `json:"provider"`
		Plaintext string `json:"plaintext"`
	}{
		Type:      "setSecretBinding",
		Property:  property,
		Provider:  binding.Provider,
		Plaintext: binding.Plaintext,
	}
}

// NewSetSchemaSecretReferenceRequest builds a `SetSchemaSecretReferenceRequest`,
// the Gravitino 2.0.0 update request that points a property at an external
// secret locator.
func NewSetSchemaSecretReferenceRequest(property string, reference SecretReference) interface{} {
	attributes := reference.Attributes
	if attributes == nil {
		attributes = map[string]string{}
	}
	return struct {
		Type       string            `json:"@type"`
		Property   string            `json:"property"`
		Provider   string            `json:"provider"`
		Attributes map[string]string `json:"attributes"`
	}{
		Type:       "setSecretReference",
		Property:   property,
		Provider:   reference.Provider,
		Attributes: attributes,
	}
}
