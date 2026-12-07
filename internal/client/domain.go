package client

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// ListDomains returns every visible top-level domain and subdomain of a
// metalake (GET /metalakes/{metalake}/domains?details=true). Details are always
// requested: the name-only variant does not carry status, parent or backing
// tag, which the provider needs to build state.
func (c *Client) ListDomains(ctx context.Context, metalake string) (*models.DomainListResponse, error) {
	path := collectionPath(metalake, "domains") + "?details=true"
	var result models.DomainListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// CreateDomain creates a draft domain
// (POST /metalakes/{metalake}/domains).
func (c *Client) CreateDomain(ctx context.Context, metalake string, req *models.DomainCreateRequest) (*models.DomainResponse, error) {
	path := collectionPath(metalake, "domains")
	var result models.DomainResponse
	if err := c.Post(ctx, path, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetDomain returns one domain snapshot
// (GET /metalakes/{metalake}/domains/{domain}).
func (c *Client) GetDomain(ctx context.Context, metalake, name string) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name)
	var result models.DomainResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateDomain sends a `DomainUpdatesRequest` to
// PUT /metalakes/{metalake}/domains/{domain}. Only the update request types
// defined by domains.yaml (rename, updateComment, setProperty, removeProperty)
// may be passed in updates.
func (c *Client) UpdateDomain(ctx context.Context, metalake, name string, updates []interface{}) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name)
	var result models.DomainResponse
	if err := c.Put(ctx, path, &models.DomainUpdatesRequest{Updates: updates}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SetDomainStatus publishes or unpublishes a domain
// (PATCH /metalakes/{metalake}/domains/{domain}).
func (c *Client) SetDomainStatus(ctx context.Context, metalake, name, status string) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name)
	var result models.DomainResponse
	if err := c.Patch(ctx, path, &models.DomainSetRequest{Status: status}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SetDomainParent attaches or moves a domain under a top-level parent
// (PUT /metalakes/{metalake}/domains/{domain}/parent).
func (c *Client) SetDomainParent(ctx context.Context, metalake, name, parent string) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name) + "/parent"
	var result models.DomainResponse
	if err := c.Put(ctx, path, &models.DomainParentSetRequest{Parent: parent}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// RemoveDomainParent detaches a domain from its parent
// (DELETE /metalakes/{metalake}/domains/{domain}/parent). The endpoint answers
// with the detached child's snapshot.
func (c *Client) RemoveDomainParent(ctx context.Context, metalake, name string) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name) + "/parent"
	var result models.DomainResponse
	if err := c.Delete(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SetDomainBackingTag binds an existing tag to a domain, or removes the binding
// when tag is nil
// (PUT /metalakes/{metalake}/domains/{domain}/backingTag). The request field
// must be present, so a nil tag is sent as an explicit JSON null.
func (c *Client) SetDomainBackingTag(ctx context.Context, metalake, name string, tag *string) (*models.DomainResponse, error) {
	path := entityPath(metalake, "domains", name) + "/backingTag"
	body := &models.DomainBackingTagSetRequest{}
	if tag != nil {
		body.BackingTag = &models.DomainBackingTag{Name: *tag}
	}
	var result models.DomainResponse
	if err := c.Put(ctx, path, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteDomain deletes a draft domain
// (DELETE /metalakes/{metalake}/domains/{domain}). A published domain must be
// unpublished first; the server answers with `dropped=false` when the domain is
// already absent.
func (c *Client) DeleteDomain(ctx context.Context, metalake, name string) (*models.DropResponse, error) {
	path := entityPath(metalake, "domains", name)
	var result models.DropResponse
	if err := c.Delete(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListDomainMembers lists the objects in a domain's scope, subdomains included
// (GET /metalakes/{metalake}/domains/{domain}/objects).
func (c *Client) ListDomainMembers(ctx context.Context, metalake, name string) (*models.DomainMemberListResponse, error) {
	path := entityPath(metalake, "domains", name) + "/objects"
	var result models.DomainMemberListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListDomainsForObject lists the domains whose scopes contain a leaf metadata
// object, with every applicable relation
// (GET /metalakes/{metalake}/objects/{type}/{fullName}/domains?details=true).
func (c *Client) ListDomainsForObject(ctx context.Context, metalake, objectType, objectFullName string) (*models.DomainListResponse, error) {
	path := objectPath(metalake, objectType, objectFullName) + "/domains?details=true"
	var result models.DomainListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
