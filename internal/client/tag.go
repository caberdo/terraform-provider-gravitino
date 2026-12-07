package client

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

func (c *Client) ListTagsDetailed(ctx context.Context, metalake string) (*models.TagListResponse, error) {
	var result models.TagListResponse
	err := c.Get(ctx, collectionPath(metalake, "tags")+"?details=true", &result)
	return &result, err
}

func (c *Client) GetTag(ctx context.Context, metalake, name string) (*models.TagResponse, error) {
	var result models.TagResponse
	err := c.Get(ctx, entityPath(metalake, "tags", name), &result)
	return &result, err
}

func (c *Client) CreateTag(ctx context.Context, metalake string, req *models.TagCreateRequest) (*models.TagResponse, error) {
	var result models.TagResponse
	err := c.Post(ctx, collectionPath(metalake, "tags"), req, &result)
	return &result, err
}

func (c *Client) UpdateTag(ctx context.Context, metalake, name string, updates []interface{}) (*models.TagResponse, error) {
	var result models.TagResponse
	path := entityPath(metalake, "tags", name)
	err := c.Put(ctx, path, &models.TagUpdateRequest{Updates: updates}, &result)
	return &result, err
}

func (c *Client) DeleteTag(ctx context.Context, metalake, name string) (*models.DropResponse, error) {
	path := entityPath(metalake, "tags", name)
	var result models.DropResponse
	err := c.Delete(ctx, path, &result)
	return &result, err
}

// ListTagsForObject returns the tags associated with a metadata object
// (GET /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/tags?details=true).
func (c *Client) ListTagsForObject(ctx context.Context, metalake, metadataObjectType, metadataObjectFullName string) (*models.TagListResponse, error) {
	path := objectPath(metalake, metadataObjectType, metadataObjectFullName) + "/tags?details=true"
	var result models.TagListResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// AssociateTags associates and disassociates tags with a metadata object
// (POST /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/tags).
// The response contains the tag names associated with the object. It sends the
// v1 request shape (tag names only) with Content-Type application/json, which
// every supported Gravitino server accepts.
func (c *Client) AssociateTags(ctx context.Context, metalake, metadataObjectType, metadataObjectFullName string, req *models.TagsAssociateRequest) (*models.TagNameListResponse, error) {
	path := objectPath(metalake, metadataObjectType, metadataObjectFullName) + "/tags"
	var result models.TagNameListResponse
	err := c.Post(ctx, path, req, &result)
	return &result, err
}

// AssociateTagValues associates and disassociates value-bearing tag assignments
// with a metadata object (POST .../tags with Content-Type
// application/vnd.gravitino.v2+json). Gravitino dispatches on that media type,
// which only exists from 2.0.0; the caller gates it with
// CheckMinimumVersion. The v1 request shape stays available through
// AssociateTags.
func (c *Client) AssociateTagValues(ctx context.Context, metalake, metadataObjectType, metadataObjectFullName string, req *models.TagValuesAssociateRequest) (*models.TagNameListResponse, error) {
	path := objectPath(metalake, metadataObjectType, metadataObjectFullName) + "/tags"
	var result models.TagNameListResponse
	err := c.postWithMediaType(ctx, path, tagValuesMediaType, req, &result)
	return &result, err
}

// ListObjectsForTag returns the metadata objects associated with a tag
// (GET /metalakes/{metalake}/tags/{tag}/objects).
func (c *Client) ListObjectsForTag(ctx context.Context, metalake, tag string) (*models.MetadataObjectListResponse, error) {
	path := entityPath(metalake, "tags", tag) + "/objects"
	var result models.MetadataObjectListResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}
