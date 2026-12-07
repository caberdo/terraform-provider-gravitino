package job

import (
	"github.com/gravitino/terraform-provider-gravitino/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// checkOutputSupported rejects the output arguments on a server that predates
// Gravitino 2.0.0, which introduced the includeOutput/outputMaxLines/
// outputMaxBytes query parameters of GET /jobs/runs/{jobId}. An unknown version
// stays permissive, matching client.AtLeast, so a blocked version endpoint does
// not deny a data source the server may serve.
func checkOutputSupported(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0,
		"the include_output, output_max_lines and output_max_bytes arguments of the gravitino_job data source"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

// checkJobFiltersSupported rejects the list filters and sort on a server that
// predates Gravitino 2.0.0, which introduced them for the job run list. The
// job_template filter is not gated: it also works as a client-side filter on
// older servers. An unknown version stays permissive, matching client.AtLeast.
func checkJobFiltersSupported(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0,
		"the queued_after, started_after, finished_after, sort_by and sort_order arguments of the gravitino_jobs data source"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}
