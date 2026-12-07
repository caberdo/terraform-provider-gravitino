package job

import (
	"context"
	"fmt"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &JobDataSource{}
var _ datasource.DataSourceWithConfigure = &JobDataSource{}

type JobDataSource struct {
	providerbase.DataSource
}

func NewGetDataSource() datasource.DataSource {
	return &JobDataSource{}
}

type JobDataSourceModel struct {
	Metalake           types.String `tfsdk:"metalake"`
	JobID              types.String `tfsdk:"job_id"`
	IncludeOutput      types.Bool   `tfsdk:"include_output"`
	OutputMaxLines     types.Int64  `tfsdk:"output_max_lines"`
	OutputMaxBytes     types.Int64  `tfsdk:"output_max_bytes"`
	JobTemplate        types.String `tfsdk:"job_template"`
	Status             types.String `tfsdk:"status"`
	QueuedAt           types.String `tfsdk:"queued_at"`
	StartedAt          types.String `tfsdk:"started_at"`
	FinishedAt         types.String `tfsdk:"finished_at"`
	RuntimeJobTemplate types.Object `tfsdk:"runtime_job_template"`
	Stdout             types.List   `tfsdk:"stdout"`
	Stderr             types.List   `tfsdk:"stderr"`
	Audit              types.Object `tfsdk:"audit"`
}

func (d *JobDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_job"
}

func (d *JobDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a single job run by its server-generated job id. The captured " +
			"stdout/stderr output is only fetched when include_output is true. Requires " +
			"Gravitino >= 2.0.0 for include_output, output_max_lines, output_max_bytes, " +
			"runtime_job_template, stdout and stderr.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"job_id": schema.StringAttribute{
				Required:    true,
				Description: "The unique identifier of the job run.",
			},
			"include_output": schema.BoolAttribute{
				Optional: true,
				Description: "Whether to also fetch the job's captured stdout/stderr output. Output is " +
					"fetched live from the job executor on every read, so leave this false unless the " +
					"output is needed. When it is false or omitted, no output parameter is sent and " +
					"stdout/stderr stay null. Requires Gravitino >= 2.0.0.",
			},
			"output_max_lines": schema.Int64Attribute{
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				Description: "The maximum number of most recent output lines to return. Only valid when " +
					"include_output is true, and only narrows the server's global cap. Requires " +
					"Gravitino >= 2.0.0.",
			},
			"output_max_bytes": schema.Int64Attribute{
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				Description: "The maximum number of most recent output bytes to return. Only valid when " +
					"include_output is true, and only narrows the server's global cap. Requires " +
					"Gravitino >= 2.0.0.",
			},
			"job_template": schema.StringAttribute{
				Computed:    true,
				Description: "The name of the job template the job runs.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The current status of the job run.",
			},
			"queued_at": schema.StringAttribute{
				Computed:    true,
				Description: "The time the job was queued (RFC3339).",
			},
			"started_at": schema.StringAttribute{
				Computed:    true,
				Description: "The time the job started (RFC3339).",
			},
			"finished_at": schema.StringAttribute{
				Computed:    true,
				Description: "The time the job finished (RFC3339).",
			},
			"runtime_job_template": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: models.JobTemplateAttrTypes,
				Description: "The resolved job template that was actually submitted for execution, with " +
					"placeholders replaced. Always null on Gravitino versions before 2.0.0, which do not " +
					"report it. Requires Gravitino >= 2.0.0.",
			},
			"stdout": schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The captured standard output of the job, as a list of lines. Only populated " +
					"when include_output is true, null otherwise. Requires Gravitino >= 2.0.0.",
			},
			"stderr": schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The captured standard error output of the job, as a list of lines. Only " +
					"populated when include_output is true, null otherwise. Requires Gravitino >= 2.0.0.",
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				Description:    "Audit information for the job run.",
			},
		},
	}
}

func (d *JobDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config JobDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	jobID := config.JobID.ValueString()

	output, ok := outputOptionsFromConfig(d.Client, &config, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := d.Client.GetJob(ctx, config.Metalake.ValueString(), jobID, output)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				fmt.Sprintf("Job %q not found", jobID),
				fmt.Sprintf("No job run with id %q exists in metalake %q.", jobID, config.Metalake.ValueString()),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading job", jobID, err)...)
		return
	}

	setDataSourceStateFromJob(ctx, &resp.Diagnostics, &result.Job, &config)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// outputOptionsFromConfig maps include_output and its caps to the output query
// parameters, and returns nil when the output was not requested. It also owns
// the two validations the schema cannot express: a cap without include_output,
// and the Gravitino 2.0.0 requirement of every output argument.
func outputOptionsFromConfig(c *client.Client, config *JobDataSourceModel, diags *diag.Diagnostics) (*models.JobOutputOptions, bool) {
	maxLines := int64OrZero(config.OutputMaxLines)
	maxBytes := int64OrZero(config.OutputMaxBytes)
	includeOutput := includeOutputRequested(config)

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
func includeOutputRequested(config *JobDataSourceModel) bool {
	return !config.IncludeOutput.IsNull() && !config.IncludeOutput.IsUnknown() &&
		config.IncludeOutput.ValueBool()
}

func setDataSourceStateFromJob(ctx context.Context, diags *diag.Diagnostics, job *models.Job, model *JobDataSourceModel) {
	model.JobID = types.StringValue(job.JobID)
	model.JobTemplate = types.StringValue(job.JobTemplateName)
	model.Status = types.StringValue(job.Status)
	model.QueuedAt = dataSourceTimeToString(job.QueuedAt)
	model.StartedAt = dataSourceTimeToString(job.StartedAt)
	model.FinishedAt = dataSourceTimeToString(job.FinishedAt)

	runtimeTemplate, d := models.JobTemplateToObjectValue(ctx, job.RuntimeJobTemplate)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.RuntimeJobTemplate = runtimeTemplate

	// The configuration decides whether output belongs in state: a read without
	// include_output keeps stdout/stderr null even if a server returned them.
	if includeOutputRequested(model) {
		model.Stdout = models.JobOutputLinesToTF(ctx, job.Stdout, diags)
		model.Stderr = models.JobOutputLinesToTF(ctx, job.Stderr, diags)
	} else {
		model.Stdout = types.ListNull(types.StringType)
		model.Stderr = types.ListNull(types.StringType)
	}
	if diags.HasError() {
		return
	}

	auditObj, d := auditToObjectValueForDS(ctx, job.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.Audit = auditObj
}

func dataSourceTimeToString(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.Format(time.RFC3339))
}
