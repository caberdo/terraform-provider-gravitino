package client

import (
	"context"
	"fmt"
	"net/url"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// Semantic Model request media types. The import endpoint selects its parser
// from the Content-Type header; these are the two formats the provider exposes.
const (
	SemanticModelOssieYAML = "application/yaml"
	SemanticModelOssieJSON = "application/json"
)

// SemanticModelOssieMediaType maps the Terraform-facing format ("yaml" or
// "json") to the Content-Type the Ossie import endpoint parses. An empty or
// unknown format falls back to YAML, the server default.
func SemanticModelOssieMediaType(format string) string {
	if format == "json" {
		return SemanticModelOssieJSON
	}
	return SemanticModelOssieYAML
}

// ListSemanticModels returns the Semantic Model identifiers of a schema.
func (c *Client) ListSemanticModels(ctx context.Context, metalake, catalog, schema string) (*models.SemanticModelListResponse, error) {
	var result models.SemanticModelListResponse
	err := c.Get(ctx, semanticModelsPath(metalake, catalog, schema), &result)
	return &result, err
}

// GetSemanticModel loads the active revision of a Semantic Model.
func (c *Client) GetSemanticModel(ctx context.Context, metalake, catalog, schema, name string) (*models.SemanticModelResponse, error) {
	var result models.SemanticModelResponse
	err := c.Get(ctx, semanticModelPath(metalake, catalog, schema, name), &result)
	return &result, err
}

// CreateSemanticModel creates a Semantic Model from its native definition.
func (c *Client) CreateSemanticModel(ctx context.Context, metalake, catalog, schema string, req *models.SemanticModelCreateRequest) (*models.SemanticModelResponse, error) {
	var result models.SemanticModelResponse
	err := c.Post(ctx, semanticModelsPath(metalake, catalog, schema), req, &result)
	return &result, err
}

// AlterSemanticModel applies a SemanticModelUpdatesRequest atomically.
func (c *Client) AlterSemanticModel(ctx context.Context, metalake, catalog, schema, name string, req *models.SemanticModelUpdatesRequest) (*models.SemanticModelResponse, error) {
	var result models.SemanticModelResponse
	err := c.Put(ctx, semanticModelPath(metalake, catalog, schema, name), req, &result)
	return &result, err
}

// DropSemanticModel drops a Semantic Model. A missing schema or model is a
// successful response with dropped=false.
func (c *Client) DropSemanticModel(ctx context.Context, metalake, catalog, schema, name string) (*models.DropResponse, error) {
	var result models.DropResponse
	err := c.Delete(ctx, semanticModelPath(metalake, catalog, schema, name), &result)
	return &result, err
}

// ImportOssieSemanticModel imports one standalone Ossie document. document is
// passed to the server unchanged and mediaType selects the parser, so a YAML
// document is never re-encoded as JSON.
func (c *Client) ImportOssieSemanticModel(ctx context.Context, metalake, catalog, schema, mediaType string, document []byte) (*models.SemanticModelResponse, error) {
	var result models.SemanticModelResponse
	err := c.postDocument(ctx, semanticModelsPath(metalake, catalog, schema)+"/ossie", mediaType, document, &result)
	return &result, err
}

// ExportOssieSemanticModel exports the active revision as a standalone Ossie
// document. The returned bytes are the server's representation, unmodified.
func (c *Client) ExportOssieSemanticModel(ctx context.Context, metalake, catalog, schema, name, format string) ([]byte, string, error) {
	path := semanticModelPath(metalake, catalog, schema, name) + "/ossie" + ossieFormatQuery(format)
	return c.getDocument(ctx, path)
}

// ExportOssieSemanticModelRevision exports one revision (a positive number or
// "latest") as a standalone Ossie document.
func (c *Client) ExportOssieSemanticModelRevision(ctx context.Context, metalake, catalog, schema, name, revision, format string) ([]byte, string, error) {
	path := semanticModelPath(metalake, catalog, schema, name) + "/revisions/" + url.PathEscape(revision) + "/ossie" + ossieFormatQuery(format)
	return c.getDocument(ctx, path)
}

// ListSemanticModelRevisions returns the retained revision summaries, newest
// first.
func (c *Client) ListSemanticModelRevisions(ctx context.Context, metalake, catalog, schema, name string) (*models.SemanticModelRevisionListResponse, error) {
	path := semanticModelPath(metalake, catalog, schema, name) + "/revisions"
	var result models.SemanticModelRevisionListResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// ListSemanticModelMetrics lists metrics across the published Semantic Models
// of a schema. With details=false the server answers identifiers; with
// details=true it answers complete metric definitions.
func (c *Client) ListSemanticModelMetrics(ctx context.Context, metalake, catalog, schema string, details bool) (*models.SemanticModelMetricListResponse, error) {
	path := catalogCollectionPath(metalake, catalog, schema, "semantic-model-metrics")
	if details {
		path += "?details=true"
	}
	var result models.SemanticModelMetricListResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// ListSemanticModelDatasets lists the datasets that reference a governed table
// or view anywhere in the metalake. objectType is "table" or "view" and
// objectFullName uses catalog.schema.name.
func (c *Client) ListSemanticModelDatasets(ctx context.Context, metalake, objectType, objectFullName string) (*models.IdentifiersResponse, error) {
	path := objectPath(metalake, objectType, objectFullName) + "/semantic-model-datasets"
	var result models.IdentifiersResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// ossieFormatQuery builds the ?format= query of the export endpoints.
func ossieFormatQuery(format string) string {
	if format == "" {
		return ""
	}
	return "?" + url.Values{"format": []string{format}}.Encode()
}

// SemanticModelConflictError renders an actionable diagnostic for the 409 that
// a stale expectedRevision or a concurrent edit produces.
func SemanticModelConflictError(name string, expectedRevision int32, err error) error {
	if !IsConflictError(err) {
		return err
	}
	return fmt.Errorf(
		"the Semantic Model %q changed after revision %d was read: %w. "+
			"Another client published or altered it. Run terraform refresh (or apply again) so the provider "+
			"reads the latest revision, then reapply",
		name, expectedRevision, err,
	)
}
