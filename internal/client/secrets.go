package client

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

func (c *Client) GetSecrets(ctx context.Context, metalake, objType, objFullName string) (*models.SecretsResponse, error) {
	path := objectPath(metalake, objType, objFullName) + "/secrets"
	var result models.SecretsResponse
	if err := c.Get(ctx, path, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListSecretProviders lists the process-global secrets-provider registry, scoped
// by the metalake for authorization:
//
//	GET /metalakes/{metalake}/secrets/providers
//
// Added in Gravitino 2.0.0, which shipped the secrets API.
func (c *Client) ListSecretProviders(ctx context.Context, metalake string) (*models.SecretProviderListResponse, error) {
	var result models.SecretProviderListResponse
	if err := c.Get(ctx, metalakePath(metalake)+"/secrets/providers", &result); err != nil {
		return nil, err
	}
	return &result, nil
}
