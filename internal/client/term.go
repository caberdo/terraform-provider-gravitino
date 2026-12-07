package client

import (
	"context"
	"net/url"
	"strconv"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// TermListOptions are the query parameters of GET /metalakes/{metalake}/terms.
// Details makes the server return term definitions and relations instead of
// names; Domain, NameContains, Status and Match narrow the result.
type TermListOptions struct {
	Details      bool
	Domain       string
	NameContains string
	Status       string
	Match        []string
}

// ListTerms lists the glossary terms of a metalake
// (GET /metalakes/{metalake}/terms).
func (c *Client) ListTerms(ctx context.Context, metalake string, opts TermListOptions) (*models.TermListResponse, error) {
	query := url.Values{}
	if opts.Details {
		query.Set("details", "true")
	}
	if opts.Domain != "" {
		query.Set("domain", opts.Domain)
	}
	if opts.NameContains != "" {
		query.Set("nameContains", opts.NameContains)
	}
	if opts.Status != "" {
		query.Set("status", opts.Status)
	}
	for _, word := range opts.Match {
		query.Add("match", word)
	}

	path := collectionPath(metalake, "terms")
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	var result models.TermListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetTerm reads one glossary term (GET /metalakes/{metalake}/terms/{term}).
func (c *Client) GetTerm(ctx context.Context, metalake, name string) (*models.TermResponse, error) {
	path := entityPath(metalake, "terms", name)
	var result models.TermResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateTerm creates a glossary term (POST /metalakes/{metalake}/terms).
func (c *Client) CreateTerm(ctx context.Context, metalake string, req *models.TermCreateRequest) (*models.TermResponse, error) {
	path := collectionPath(metalake, "terms")
	var result models.TermResponse
	if err := c.Post(ctx, path, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateTerm applies all edits in one transaction
// (PUT /metalakes/{metalake}/terms/{term}).
func (c *Client) UpdateTerm(ctx context.Context, metalake, name string, req *models.TermUpdatesRequest) (*models.TermResponse, error) {
	path := entityPath(metalake, "terms", name)
	var result models.TermResponse
	if err := c.Put(ctx, path, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteTerm drops a glossary term (DELETE /metalakes/{metalake}/terms/{term}).
func (c *Client) DeleteTerm(ctx context.Context, metalake, name string) (*models.DropResponse, error) {
	path := entityPath(metalake, "terms", name)
	var result models.DropResponse
	if err := c.Delete(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListTermRevisions returns the visible business revision IDs of a term,
// newest first (GET /metalakes/{metalake}/terms/{term}/revisions).
func (c *Client) ListTermRevisions(ctx context.Context, metalake, name string) (*models.TermRevisionListResponse, error) {
	path := entityPath(metalake, "terms", name) + "/revisions"
	var result models.TermRevisionListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetTermRevision reads one saved revision of a term
// (GET /metalakes/{metalake}/terms/{term}/revisions/{revision}).
func (c *Client) GetTermRevision(ctx context.Context, metalake, name string, revision int64) (*models.TermResponse, error) {
	path := entityPath(metalake, "terms", name) + "/revisions/" + strconv.FormatInt(revision, 10)
	var result models.TermResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetTermHierarchy returns the reachable broader ancestors or narrower
// descendants of a term (GET /metalakes/{metalake}/terms/{term}/hierarchy). An
// empty direction uses the endpoint's NARROWER default.
func (c *Client) GetTermHierarchy(ctx context.Context, metalake, name, direction, status string) (*models.TermListResponse, error) {
	query := url.Values{}
	if direction != "" {
		query.Set("direction", direction)
	}
	if status != "" {
		query.Set("status", status)
	}

	path := entityPath(metalake, "terms", name) + "/hierarchy"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	var result models.TermListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListTermBindings lists the visible metadata-object and metric bindings of a
// term (GET /metalakes/{metalake}/terms/{term}/objects).
func (c *Client) ListTermBindings(ctx context.Context, metalake, name, kind string, types []string, status string) (*models.TermBindingListResponse, error) {
	query := url.Values{}
	if kind != "" {
		query.Set("kind", kind)
	}
	for _, objectType := range types {
		query.Add("types", objectType)
	}
	if status != "" {
		query.Set("status", status)
	}

	path := entityPath(metalake, "terms", name) + "/objects"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	var result models.TermBindingListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
