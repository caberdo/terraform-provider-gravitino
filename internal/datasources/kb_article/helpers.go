package kb_article

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// stringSetValue encodes a string slice as a known set.
func stringSetValue(values []string) types.Set {
	if values == nil {
		values = []string{}
	}
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

// stringOrNull maps an optional response string to state.
func stringOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

// stringMapValue encodes a property map as a known map.
func stringMapValue(ctx context.Context, values map[string]string, diags *diag.Diagnostics) types.Map {
	value, valueDiags := types.MapValueFrom(ctx, types.StringType, values)
	diags.Append(valueDiags...)
	return value
}

// auditValue encodes the shared audit block.
func auditValue(ctx context.Context, audit *models.Audit, diags *diag.Diagnostics) types.Object {
	value, valueDiags := models.AuditToObjectValue(ctx, audit)
	diags.Append(valueDiags...)
	return value
}
