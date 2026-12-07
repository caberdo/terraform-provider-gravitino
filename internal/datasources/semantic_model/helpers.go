package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the Semantic Model API. An unknown version stays permissive,
// matching client.AtLeast.
func checkServerVersion(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0, "the gravitino_semantic_model data sources"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

// stringOrNull maps an optional API string to a framework value: the empty
// string is the API's "absent" for these fields.
func stringOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

// stringMapValue encodes a string map, returning a null map when it is empty.
func stringMapValue(ctx context.Context, values map[string]string, diags *diag.Diagnostics) types.Map {
	if len(values) == 0 {
		return types.MapNull(types.StringType)
	}
	value, valueDiags := types.MapValueFrom(ctx, types.StringType, values)
	diags.Append(valueDiags...)
	return value
}

// auditValue converts an API audit block.
func auditValue(ctx context.Context, audit *models.Audit, diags *diag.Diagnostics) types.Object {
	value, valueDiags := models.AuditToObjectValue(ctx, audit)
	diags.Append(valueDiags...)
	return value
}
