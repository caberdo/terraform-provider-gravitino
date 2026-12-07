package job

import (
	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// checkOutputSupported rejects the output arguments on a server that predates
// Gravitino 2.0.0, which introduced the includeOutput/outputMaxLines/
// outputMaxBytes query parameters of GET /jobs/runs/{jobId}. An unknown version
// stays permissive, matching client.AtLeast, so a blocked version endpoint does
// not deny a resource the server may serve.
func checkOutputSupported(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0,
		"the include_output, output_max_lines and output_max_bytes arguments of the gravitino_job resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

// outputOptionsFromConfig maps include_output and its caps to the output query
// parameters, and returns nil when the output was not requested so no output
// parameter is sent at all. It also owns the two validations the schema cannot
// express: a cap without include_output, and the Gravitino 2.0.0 requirement of
// every output argument.
func outputOptionsFromConfig(c *client.Client, model *JobResourceModel, diags *diag.Diagnostics) (*models.JobOutputOptions, bool) {
	maxLines := int64OrZero(model.OutputMaxLines)
	maxBytes := int64OrZero(model.OutputMaxBytes)
	includeOutput := includeOutputRequested(model)

	if !includeOutput && maxLines > 0 {
		diags.AddAttributeError(path.Root("output_max_lines"), "include_output must be true",
			"output_max_lines only narrows the output that include_output = true fetches.")
		return nil, false
	}
	if !includeOutput && maxBytes > 0 {
		diags.AddAttributeError(path.Root("output_max_bytes"), "include_output must be true",
			"output_max_bytes only narrows the output that include_output = true fetches.")
		return nil, false
	}

	if includeOutput || maxLines > 0 || maxBytes > 0 {
		if !checkOutputSupported(c, diags) {
			return nil, false
		}
	}

	if !includeOutput {
		return nil, true
	}

	return &models.JobOutputOptions{MaxLines: maxLines, MaxBytes: maxBytes}, true
}

func int64OrZero(value types.Int64) int64 {
	if value.IsNull() || value.IsUnknown() {
		return 0
	}
	return value.ValueInt64()
}

// includeOutputRequested reports whether the configuration asked for the job's
// captured output. Null and unknown both mean "not requested".
func includeOutputRequested(model *JobResourceModel) bool {
	return !model.IncludeOutput.IsNull() && !model.IncludeOutput.IsUnknown() &&
		model.IncludeOutput.ValueBool()
}
