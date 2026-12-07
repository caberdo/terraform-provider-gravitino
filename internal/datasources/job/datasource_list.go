package job

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var AuditAttrTypes = models.AuditAttrTypes

var _ datasource.DataSource = &JobsDataSource{}
var _ datasource.DataSourceWithConfigure = &JobsDataSource{}

type JobsDataSource struct {
	providerbase.DataSource
}

func NewListDataSource() datasource.DataSource {
	return &JobsDataSource{}
}

type JobsDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	JobTemplate   types.String `tfsdk:"job_template"`
	QueuedAfter   types.String `tfsdk:"queued_after"`
	StartedAfter  types.String `tfsdk:"started_after"`
	FinishedAfter types.String `tfsdk:"finished_after"`
	SortBy        types.String `tfsdk:"sort_by"`
	SortOrder     types.String `tfsdk:"sort_order"`
	Jobs          types.List   `tfsdk:"jobs"`
}

var JobItemAttrTypes = map[string]attr.Type{
	"job_id":               types.StringType,
	"job_template":         types.StringType,
	"status":               types.StringType,
	"queued_at":            types.StringType,
	"started_at":           types.StringType,
	"finished_at":          types.StringType,
	"runtime_job_template": types.ObjectType{AttrTypes: models.JobTemplateAttrTypes},
	"audit":                types.ObjectType{AttrTypes: AuditAttrTypes},
}

func (d *JobsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_jobs"
}

func (d *JobsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the job runs of a metalake, optionally filtered by job template and by the " +
			"time the jobs were queued, started or finished, and optionally sorted. Requires " +
			"Gravitino >= 2.0.0 for queued_after, started_after, finished_after, sort_by, sort_order " +
			"and runtime_job_template.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"job_template": schema.StringAttribute{
				Optional: true,
				Description: "Only return job runs of this job template. Sent to the server as the " +
					"jobTemplateName filter on Gravitino >= 2.0.0; on older servers the result is " +
					"filtered client-side.",
			},
			"queued_after": schema.StringAttribute{
				Optional: true,
				Validators: []validator.String{
					rfc3339Validator{},
				},
				Description: "Only return jobs queued at or after this ISO-8601 instant. A job must " +
					"satisfy every supplied time filter. Requires Gravitino >= 2.0.0.",
			},
			"started_after": schema.StringAttribute{
				Optional: true,
				Validators: []validator.String{
					rfc3339Validator{},
				},
				Description: "Only return jobs started at or after this ISO-8601 instant; jobs that have " +
					"not started yet are excluded. A job must satisfy every supplied time filter. " +
					"Requires Gravitino >= 2.0.0.",
			},
			"finished_after": schema.StringAttribute{
				Optional: true,
				Validators: []validator.String{
					rfc3339Validator{},
				},
				Description: "Only return jobs finished at or after this ISO-8601 instant; jobs that have " +
					"not finished yet are excluded. A job must satisfy every supplied time filter. " +
					"Requires Gravitino >= 2.0.0.",
			},
			"sort_by": schema.StringAttribute{
				Optional: true,
				Validators: []validator.String{
					stringvalidator.OneOf(models.JobSortFields...),
				},
				Description: fmt.Sprintf("The field to sort the returned jobs by. One of: %s. Jobs with no "+
					"value for the selected field always sort last. Defaults to queuedAt. Requires "+
					"Gravitino >= 2.0.0.", strings.Join(models.JobSortFields, ", ")),
			},
			"sort_order": schema.StringAttribute{
				Optional: true,
				Validators: []validator.String{
					stringvalidator.OneOf(models.JobSortOrders...),
				},
				Description: fmt.Sprintf("The sort order. One of: %s. Defaults to desc. Requires "+
					"Gravitino >= 2.0.0.", strings.Join(models.JobSortOrders, ", ")),
			},
			"jobs": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"job_id": schema.StringAttribute{
							Computed:    true,
							Description: "The unique identifier of the job run.",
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
							Description: "The resolved job template that was actually submitted for " +
								"execution, with placeholders replaced. Always null on Gravitino " +
								"versions before 2.0.0, which do not report it. Requires Gravitino >= 2.0.0.",
						},
						"audit": schema.ObjectAttribute{
							Computed:       true,
							AttributeTypes: AuditAttrTypes,
							Description:    "Audit information for the job run.",
						},
					},
				},
			},
		},
	}
}

func (d *JobsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config JobsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := config.Metalake.ValueString()

	opts, ok := jobListOptionsFromConfig(d.Client, &config, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := d.Client.ListJobs(ctx, metalake, opts)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing jobs", metalake, err)...)
		return
	}

	// The server applies jobTemplateName itself from 2.0.0 on. The filter is
	// still applied client-side so a server that ignores or does not know the
	// parameter keeps returning the same result.
	filter := ""
	if !config.JobTemplate.IsNull() && !config.JobTemplate.IsUnknown() {
		filter = config.JobTemplate.ValueString()
	}

	items := make([]attr.Value, 0, len(result.Jobs))
	for i := range result.Jobs {
		job := &result.Jobs[i]
		if filter != "" && job.JobTemplateName != filter {
			continue
		}

		item, itemDiags := jobToItemModel(ctx, job)
		resp.Diagnostics.Append(itemDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, item)
	}

	jobsList, listDiags := types.ListValue(types.ObjectType{AttrTypes: JobItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Jobs = jobsList

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// jobListOptionsFromConfig maps the optional arguments to the list query
// parameters. The five filters and sort fields exist from Gravitino 2.0.0 on and
// fail with a version diagnostic on an older server; jobTemplateName is only
// sent when the server understands it, so the existing client-side job_template
// filter keeps working against Gravitino 1.x.
func jobListOptionsFromConfig(c *client.Client, config *JobsDataSourceModel, diags *diag.Diagnostics) (*models.JobListOptions, bool) {
	opts := &models.JobListOptions{
		QueuedAfter:   stringOrEmpty(config.QueuedAfter),
		StartedAfter:  stringOrEmpty(config.StartedAfter),
		FinishedAfter: stringOrEmpty(config.FinishedAfter),
		SortBy:        stringOrEmpty(config.SortBy),
		SortOrder:     stringOrEmpty(config.SortOrder),
	}

	restricted := opts.QueuedAfter != "" || opts.StartedAfter != "" ||
		opts.FinishedAfter != "" || opts.SortBy != "" || opts.SortOrder != ""
	if restricted && !checkJobFiltersSupported(c, diags) {
		return nil, false
	}

	if c.AtLeast(2, 0, 0) {
		opts.JobTemplateName = stringOrEmpty(config.JobTemplate)
	}

	return opts, true
}

func stringOrEmpty(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

func jobToItemModel(ctx context.Context, job *models.Job) (basetypes.ObjectValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	auditObj, d := auditToObjectValueForDS(ctx, job.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return basetypes.ObjectValue{}, diags
	}

	runtimeTemplate, d := models.JobTemplateToObjectValue(ctx, job.RuntimeJobTemplate)
	diags.Append(d...)
	if diags.HasError() {
		return basetypes.ObjectValue{}, diags
	}

	attrs := map[string]attr.Value{
		"job_id":               types.StringValue(job.JobID),
		"job_template":         types.StringValue(job.JobTemplateName),
		"status":               types.StringValue(job.Status),
		"queued_at":            dataSourceTimeToString(job.QueuedAt),
		"started_at":           dataSourceTimeToString(job.StartedAt),
		"finished_at":          dataSourceTimeToString(job.FinishedAt),
		"runtime_job_template": runtimeTemplate,
		"audit":                auditObj,
	}

	obj, d := types.ObjectValue(JobItemAttrTypes, attrs)
	diags.Append(d...)
	return obj, diags
}

func auditToObjectValueForDS(_ context.Context, audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(context.Background(), audit)
}
