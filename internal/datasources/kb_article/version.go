package kb_article

import (
	"github.com/gravitino/terraform-provider-gravitino/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the knowledge base API. An unknown version stays permissive,
// matching client.AtLeast.
func checkServerVersion(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0, "the gravitino_kb_article data sources"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}
