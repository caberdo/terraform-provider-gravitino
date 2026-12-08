package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// The ontology API shipped with Gravitino 2.0.0 (ontologies.yaml). The path
// helpers live here rather than in paths.go so this package stays independent of
// the semantic-model package: an ontology mapping is addressed through its
// semantic model, whose name is just a path segment here.

// ontologiesPath builds /metalakes/{metalake}/ontologies.
func ontologiesPath(metalake string) string {
	return collectionPath(metalake, "ontologies")
}

// ontologyPath builds /metalakes/{metalake}/ontologies/{ontology}.
func ontologyPath(metalake, ontology string) string {
	return entityPath(metalake, "ontologies", ontology)
}

// ontologyMappingsPath builds the collection path of the mappings of a semantic
// model.
func ontologyMappingsPath(metalake, catalog, schema, semanticModel string) string {
	return schemaPath(metalake, catalog, schema) + "/semantic-models/" + url.PathEscape(semanticModel) + "/ontology-mappings"
}

// ontologyMappingPath builds the path of one mapping of a semantic model.
func ontologyMappingPath(metalake, catalog, schema, semanticModel, mapping string) string {
	return ontologyMappingsPath(metalake, catalog, schema, semanticModel) + "/" + url.PathEscape(mapping)
}

// ossieMediaType returns the request and response media type of an Ossie
// document format. The API names only yaml and json.
func ossieMediaType(format string) string {
	if format == models.OssieFormatJSON {
		return "application/json"
	}
	return "application/yaml"
}

// requestRaw sends payload verbatim and returns the response body. The Ossie
// import endpoints do not accept the provider's JSON request bodies (a YAML
// document is sent as YAML) and the export endpoints answer with the document
// itself, so they cannot go through the JSON decoding helpers.
func (c *Client) requestRaw(ctx context.Context, method, path string, payload []byte, bodyMediaType, acceptType string, retryable bool) ([]byte, error) {
	resp, err := c.doPayloadRequest(ctx, method, path, payload, retryable, bodyMediaType, acceptType)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return nil, newHTTPError(resp)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s %s response: %w", method, path, err)
	}
	return body, nil
}

// ListOntologies returns every visible ontology name
// (GET /metalakes/{metalake}/ontologies).
func (c *Client) ListOntologies(ctx context.Context, metalake string) (*models.OntologyNamesResponse, error) {
	var result models.OntologyNamesResponse
	if err := c.Get(ctx, ontologiesPath(metalake), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateOntology creates an ontology from its native definition
// (POST /metalakes/{metalake}/ontologies).
func (c *Client) CreateOntology(ctx context.Context, metalake string, req *models.OntologyCreateRequest) (*models.OntologyResponse, error) {
	var result models.OntologyResponse
	if err := c.Post(ctx, ontologiesPath(metalake), req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetOntology returns one ontology snapshot
// (GET /metalakes/{metalake}/ontologies/{ontology}).
func (c *Client) GetOntology(ctx context.Context, metalake, name string) (*models.OntologyResponse, error) {
	var result models.OntologyResponse
	if err := c.Get(ctx, ontologyPath(metalake, name), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateOntology sends an `OntologyUpdatesRequest`
// (PUT /metalakes/{metalake}/ontologies/{ontology}). Only the update types
// ontologies.yaml defines (rename, updateComment, setProperty, removeProperty,
// replaceDefinition) may be passed in updates.
func (c *Client) UpdateOntology(ctx context.Context, metalake, name string, updates []interface{}) (*models.OntologyResponse, error) {
	var result models.OntologyResponse
	body := &models.OntologyUpdatesRequest{Updates: updates}
	if err := c.Put(ctx, ontologyPath(metalake, name), body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteOntology drops an ontology
// (DELETE /metalakes/{metalake}/ontologies/{ontology}). The server answers with
// `dropped=false` when the ontology is already absent.
func (c *Client) DeleteOntology(ctx context.Context, metalake, name string) (*models.DropResponse, error) {
	var result models.DropResponse
	if err := c.Delete(ctx, ontologyPath(metalake, name), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ImportOntology creates an ontology from a standalone Ossie document
// (POST /metalakes/{metalake}/ontologies/ossie). The document is sent verbatim,
// so a YAML or JSON document is never re-encoded.
func (c *Client) ImportOntology(ctx context.Context, metalake, format string, document []byte) (*models.OntologyResponse, error) {
	path := ontologiesPath(metalake) + "/ossie"
	body, err := c.requestRaw(ctx, http.MethodPost, path, document, ossieMediaType(format), contentType, false)
	if err != nil {
		return nil, err
	}
	var result models.OntologyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to decode POST %s response: %w", path, err)
	}
	return &result, nil
}

// ExportOntology returns the latest ontology as a standalone Ossie document
// (GET /metalakes/{metalake}/ontologies/{ontology}/ossie). The response body is
// returned verbatim.
func (c *Client) ExportOntology(ctx context.Context, metalake, name, format string) (string, error) {
	path := ontologyPath(metalake, name) + "/ossie?format=" + url.QueryEscape(format)
	body, err := c.requestRaw(ctx, http.MethodGet, path, nil, "", ossieMediaType(format), true)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// ListOntologyMappingsByOntology lists the mappings that reference an ontology
// (GET /metalakes/{metalake}/ontologies/{ontology}/mappings). Each identifier
// carries the metalake, catalog, schema and semantic model in its namespace.
func (c *Client) ListOntologyMappingsByOntology(ctx context.Context, metalake, ontology string) (*models.IdentifiersResponse, error) {
	path := ontologyPath(metalake, ontology) + "/mappings"
	var result models.IdentifiersResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListOntologyMappings lists the mappings of a semantic model
// (GET .../semantic-models/{semanticModel}/ontology-mappings).
func (c *Client) ListOntologyMappings(ctx context.Context, metalake, catalog, schema, semanticModel string) (*models.IdentifiersResponse, error) {
	var result models.IdentifiersResponse
	if err := c.Get(ctx, ontologyMappingsPath(metalake, catalog, schema, semanticModel), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateOntologyMapping creates a mapping under a semantic model
// (POST .../semantic-models/{semanticModel}/ontology-mappings).
func (c *Client) CreateOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel string, req *models.OntologyMappingCreateRequest) (*models.OntologyMappingResponse, error) {
	var result models.OntologyMappingResponse
	if err := c.Post(ctx, ontologyMappingsPath(metalake, catalog, schema, semanticModel), req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetOntologyMapping returns one mapping snapshot
// (GET .../semantic-models/{semanticModel}/ontology-mappings/{mapping}).
func (c *Client) GetOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel, name string) (*models.OntologyMappingResponse, error) {
	var result models.OntologyMappingResponse
	if err := c.Get(ctx, ontologyMappingPath(metalake, catalog, schema, semanticModel, name), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateOntologyMapping sends an `OntologyMappingUpdatesRequest`
// (PUT .../semantic-models/{semanticModel}/ontology-mappings/{mapping}).
func (c *Client) UpdateOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel, name string, updates []interface{}) (*models.OntologyMappingResponse, error) {
	var result models.OntologyMappingResponse
	body := &models.OntologyMappingUpdatesRequest{Updates: updates}
	if err := c.Put(ctx, ontologyMappingPath(metalake, catalog, schema, semanticModel, name), body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteOntologyMapping drops a mapping
// (DELETE .../semantic-models/{semanticModel}/ontology-mappings/{mapping}).
func (c *Client) DeleteOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel, name string) (*models.DropResponse, error) {
	var result models.DropResponse
	if err := c.Delete(ctx, ontologyMappingPath(metalake, catalog, schema, semanticModel, name), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ImportOntologyMapping creates a mapping from a standalone Ossie document
// (POST .../semantic-models/{semanticModel}/ontology-mappings/ossie). The
// document is sent verbatim.
func (c *Client) ImportOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel, format string, document []byte) (*models.OntologyMappingResponse, error) {
	path := ontologyMappingsPath(metalake, catalog, schema, semanticModel) + "/ossie"
	body, err := c.requestRaw(ctx, http.MethodPost, path, document, ossieMediaType(format), contentType, false)
	if err != nil {
		return nil, err
	}
	var result models.OntologyMappingResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to decode POST %s response: %w", path, err)
	}
	return &result, nil
}

// ExportOntologyMapping returns the latest mapping as a standalone Ossie
// document (GET .../semantic-models/{semanticModel}/ontology-mappings/{mapping}/ossie).
func (c *Client) ExportOntologyMapping(ctx context.Context, metalake, catalog, schema, semanticModel, name, format string) (string, error) {
	path := ontologyMappingPath(metalake, catalog, schema, semanticModel, name) + "/ossie?format=" + url.QueryEscape(format)
	body, err := c.requestRaw(ctx, http.MethodGet, path, nil, "", ossieMediaType(format), true)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
