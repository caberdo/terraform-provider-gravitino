package models

// Fileset mirrors the `Fileset` component of the Gravitino v1.3.0 OpenAPI spec
// (docs/open-api/filesets.yaml).
type Fileset struct {
	Name            string            `json:"name"`
	Comment         string            `json:"comment,omitempty"`
	Type            string            `json:"type,omitempty"`
	StorageLocation string            `json:"storageLocation,omitempty"`
	Properties      map[string]string `json:"properties,omitempty"`
	Audit           *Audit            `json:"audit,omitempty"`
}

type FilesetResponse struct {
	Code    int     `json:"code"`
	Fileset Fileset `json:"fileset"`
}

// FilesetCreateRequest mirrors `FilesetCreateRequest`: name (required), type,
// comment, storageLocation, storageLocations, properties and the Gravitino
// 2.0.0 secretBindings/secretReferences additions.
//
// `storageLocations` is intentionally not modelled: the spec's `Fileset`
// response does not return it, so it could never be reconciled into Terraform
// state and is therefore not exposed by the provider.
type FilesetCreateRequest struct {
	Name             string                     `json:"name"`
	Comment          string                     `json:"comment,omitempty"`
	Type             string                     `json:"type,omitempty"`
	StorageLocation  string                     `json:"storageLocation,omitempty"`
	Properties       map[string]string          `json:"properties,omitempty"`
	SecretBindings   map[string]SecretBinding   `json:"secretBindings,omitempty"`
	SecretReferences map[string]SecretReference `json:"secretReferences,omitempty"`
}

// FilesetUpdateRequest mirrors `FilesetUpdatesRequest`.
type FilesetUpdateRequest struct {
	Updates []interface{} `json:"updates"`
}

// NewRenameFilesetRequest builds a `RenameFilesetRequest`.
func NewRenameFilesetRequest(newName string) interface{} {
	return struct {
		Type    string `json:"@type"`
		NewName string `json:"newName"`
	}{Type: "rename", NewName: newName}
}

// NewUpdateFilesetCommentRequest builds an `UpdateFilesetCommentRequest`.
func NewUpdateFilesetCommentRequest(newComment string) interface{} {
	return struct {
		Type       string `json:"@type"`
		NewComment string `json:"newComment"`
	}{Type: "updateComment", NewComment: newComment}
}

// NewRemoveFilesetCommentRequest builds a `RemoveFilesetCommentRequest`.
func NewRemoveFilesetCommentRequest() interface{} {
	return struct {
		Type string `json:"@type"`
	}{Type: "removeComment"}
}

// NewUpdateFilesetTypeRequest builds an `UpdateFilesetTypeRequest`, the
// `updateType` request Gravitino 2.0.0 added to change a fileset between managed
// and external without changing its identity, storage locations or files.
func NewUpdateFilesetTypeRequest(newType string) interface{} {
	return struct {
		Type    string `json:"@type"`
		NewType string `json:"newType"`
	}{Type: "updateType", NewType: newType}
}

// NewSetFilesetPropertyRequest builds a `SetFilesetPropertyRequest`.
func NewSetFilesetPropertyRequest(property, value string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
		Value    string `json:"value"`
	}{Type: "setProperty", Property: property, Value: value}
}

// NewRemoveFilesetPropertyRequest builds a `RemoveFilesetPropertyRequest`.
func NewRemoveFilesetPropertyRequest(property string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
	}{Type: "removeProperty", Property: property}
}

// NewSetFilesetSecretBindingRequest builds a `SetFilesetSecretBindingRequest`,
// the Gravitino 2.0.0 update request that writes a plaintext secret through a
// provider and persists a URN as the property value.
func NewSetFilesetSecretBindingRequest(property string, binding SecretBinding) interface{} {
	return struct {
		Type      string `json:"@type"`
		Property  string `json:"property"`
		Provider  string `json:"provider"`
		Plaintext string `json:"plaintext"`
	}{Type: "setSecretBinding", Property: property, Provider: binding.Provider, Plaintext: binding.Plaintext}
}

// NewSetFilesetSecretReferenceRequest builds a
// `SetFilesetSecretReferenceRequest`, the Gravitino 2.0.0 update request that
// points a property at an external secret locator.
func NewSetFilesetSecretReferenceRequest(property string, reference SecretReference) interface{} {
	attributes := reference.Attributes
	if attributes == nil {
		attributes = map[string]string{}
	}
	return struct {
		Type       string            `json:"@type"`
		Property   string            `json:"property"`
		Provider   string            `json:"provider"`
		Attributes map[string]string `json:"attributes"`
	}{Type: "setSecretReference", Property: property, Provider: reference.Provider, Attributes: attributes}
}
