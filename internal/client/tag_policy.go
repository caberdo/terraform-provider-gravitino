package client

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// ListPoliciesForTag returns the policies associated with a tag
// (GET /metalakes/{metalake}/tags/{tag}/policies?details=true, Gravitino >=
// 2.0.0). It asks for details so each association carries its selector; a
// server that ignores `details=true` answers with a plain name list, which the
// response type also decodes.
func (c *Client) ListPoliciesForTag(ctx context.Context, metalake, tag string) (*models.PolicyForTagAssociationListResponse, error) {
	path := tagPoliciesPath(metalake, tag) + "?details=true"
	var result models.PolicyForTagAssociationListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// AssociatePolicyWithTag attaches a policy to a tag with a selector
// (POST /metalakes/{metalake}/tags/{tag}/policies/{policy}, Gravitino >= 2.0.0).
// A 409 means the pair is already associated; the caller resolves it with
// ListPoliciesForTag instead of treating it as a failure.
func (c *Client) AssociatePolicyWithTag(ctx context.Context, metalake, tag, policy string, req *models.PolicyTagAddRequest) (*models.PolicyTagAssociationResponse, error) {
	var result models.PolicyTagAssociationResponse
	if err := c.Post(ctx, tagPolicyPath(metalake, tag, policy), req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// RemovePolicyFromTag detaches a policy from a tag
// (DELETE /metalakes/{metalake}/tags/{tag}/policies/{policy}, Gravitino >=
// 2.0.0). The endpoint answers 204 with no body; a 404 means the association is
// already gone.
func (c *Client) RemovePolicyFromTag(ctx context.Context, metalake, tag, policy string) error {
	var result models.BaseResponse
	return c.Delete(ctx, tagPolicyPath(metalake, tag, policy), &result)
}

// ListTagsForPolicy returns the tags that select a policy
// (GET /metalakes/{metalake}/policies/{policy}/tags?details=true, Gravitino >=
// 2.0.0). As with ListPoliciesForTag, the response type decodes both the
// detailed association list and the plain name list.
func (c *Client) ListTagsForPolicy(ctx context.Context, metalake, policy string) (*models.TagForPolicyAssociationListResponse, error) {
	path := policyTagsPath(metalake, policy) + "?details=true"
	var result models.TagForPolicyAssociationListResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
