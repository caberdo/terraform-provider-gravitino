package client

import (
	"context"
	"fmt"
	"net/url"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

func (c *Client) AddIdpUser(ctx context.Context, req *models.IdpAddUserRequest) (*models.IdpUserResponse, error) {
	var result models.IdpUserResponse
	if err := c.Post(ctx, "/idp/users", req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetIdpUser(ctx context.Context, user string) (*models.IdpUserResponse, error) {
	path := fmt.Sprintf("/idp/users/%s", url.PathEscape(user))
	var result models.IdpUserResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ChangeIdpUserPassword changes a built-in IDP user's password. Gravitino 2.0.0
// moved the operation from PUT /idp/users/{user} with a `password` body to
// PUT /idp/users/{user}/password with `newPassword` (and an optional
// `oldPassword` for a self-service change), so the request follows the detected
// server version. OldPassword is ignored by the pre-2.0.0 endpoint, which cannot
// verify it.
//
// AtLeast treats an unknown version as current, so a blocked version probe
// selects the 2.0.0 form, matching the permissive existence gates.
func (c *Client) ChangeIdpUserPassword(ctx context.Context, user, newPassword, oldPassword string) (*models.IdpUserResponse, error) {
	var result models.IdpUserResponse
	if c.AtLeast(2, 0, 0) {
		path := fmt.Sprintf("/idp/users/%s/password", url.PathEscape(user))
		req := &models.IdpChangePasswordV2Request{NewPassword: newPassword, OldPassword: oldPassword}
		if err := c.Put(ctx, path, req, &result); err != nil {
			return nil, err
		}
		return &result, nil
	}

	path := fmt.Sprintf("/idp/users/%s", url.PathEscape(user))
	req := &models.IdpChangePasswordRequest{Password: newPassword}
	if err := c.Put(ctx, path, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SetIdpUserEnabled implements PUT /idp/users/{user}/enabled, which Gravitino
// 2.0.0 added. The resource gates the call on the server version; the client
// only shapes the request.
func (c *Client) SetIdpUserEnabled(ctx context.Context, user string, enabled bool) (*models.IdpUserResponse, error) {
	path := fmt.Sprintf("/idp/users/%s/enabled", url.PathEscape(user))
	var result models.IdpUserResponse
	if err := c.Put(ctx, path, &models.IdpUpdateUserEnabledRequest{Enabled: enabled}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) RemoveIdpUser(ctx context.Context, user string) (*models.DropResponse, error) {
	path := fmt.Sprintf("/idp/users/%s", url.PathEscape(user))
	var result models.DropResponse
	if err := c.Delete(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) AddIdpGroup(ctx context.Context, req *models.IdpAddGroupRequest) (*models.IdpGroupResponse, error) {
	var result models.IdpGroupResponse
	if err := c.Post(ctx, "/idp/groups", req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetIdpGroup(ctx context.Context, group string) (*models.IdpGroupResponse, error) {
	path := fmt.Sprintf("/idp/groups/%s", url.PathEscape(group))
	var result models.IdpGroupResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ChangeIdpGroupMembership implements PUT /idp/groups/{group}/users. It is the
// only way to add or remove members of a built-in IDP group.
func (c *Client) ChangeIdpGroupMembership(ctx context.Context, group string, req *models.IdpGroupMembershipChangeRequest) (*models.IdpGroupResponse, error) {
	path := fmt.Sprintf("/idp/groups/%s/users", url.PathEscape(group))
	var result models.IdpGroupResponse
	if err := c.Put(ctx, path, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) RemoveIdpGroup(ctx context.Context, group string, force bool) (*models.DropResponse, error) {
	path := fmt.Sprintf("/idp/groups/%s?force=%t", url.PathEscape(group), force)
	var result models.DropResponse
	if err := c.Delete(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
