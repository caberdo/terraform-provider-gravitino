package job

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &JobResource{}
var _ resource.ResourceWithImportState = &JobResource{}
var _ resource.ResourceWithConfigure = &JobResource{}

// JobResource manages a single job run. Gravitino models jobs as job *runs* of a
// job template: POST /jobs/runs starts one and the server assigns the jobId.
// Therefore every configured attribute forces a replacement (a new run) and
// Delete cancels the run rather than deleting it, because the API has no delete.
type JobResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &JobResource{}
}

type JobResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	Metalake           types.String `tfsdk:"metalake"`
	JobTemplate        types.String `tfsdk:"job_template"`
	JobConf            types.Map    `tfsdk:"job_conf"`
	IncludeOutput      types.Bool   `tfsdk:"include_output"`
	OutputMaxLines     types.Int64  `tfsdk:"output_max_lines"`
	OutputMaxBytes     types.Int64  `tfsdk:"output_max_bytes"`
	JobID              types.String `tfsdk:"job_id"`
	Status             types.String `tfsdk:"status"`
	QueuedAt           types.String `tfsdk:"queued_at"`
	StartedAt          types.String `tfsdk:"started_at"`
	FinishedAt         types.String `tfsdk:"finished_at"`
	RuntimeJobTemplate types.Object `tfsdk:"runtime_job_template"`
	Stdout             types.List   `tfsdk:"stdout"`
	Stderr             types.List   `tfsdk:"stderr"`
	Audit              types.Object `tfsdk:"audit"`
}

var AuditAttrTypes = models.AuditAttrTypes

// jobStatuses are the status values defined by the Gravitino Job schema.
var jobStatuses = []string{"queued", "started", "failed", "succeeded", "cancelling", "canceled"}

const (
	cancelPollInterval = 2 * time.Second
	// cancelPollTimeout bounds how long destroy waits for a cancelled job to reach a
	// terminal status. Gravitino only leaves "cancelling" once a job executor collects
	// the cancellation, and without a running executor it never does, so the wait is
	// deliberately short and best effort.
	cancelPollTimeout = 10 * time.Second
)

func (r *JobResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_job"
}

func (r *JobResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a job run in a Gravitino metalake. A job is started by running a job " +
			"template and is identified by the server-generated job id, so changing any configured " +
			"attribute starts a new run. Destroying the resource cancels the run; Gravitino keeps no " +
			"deletable job records.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "Composite identifier in the format 'metalake.job_id'.",
			},
			"metalake": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Description: "The metalake name.",
			},
			"job_template": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Description: "The name of the job template to run.",
			},
			"job_conf": schema.MapAttribute{
				ElementType: types.StringType,
				Optional:    true,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.RequiresReplace(),
				},
				Description: "The job configuration passed to the job run.",
			},
			"include_output": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				Description: "Whether to fetch the job's captured stdout/stderr output into state. The " +
					"output is fetched live from the job executor on every read, so leave this false " +
					"unless it is needed. It does not configure the run: changing it only changes what " +
					"the next read captures. Requires Gravitino >= 2.0.0.",
			},
			"output_max_lines": schema.Int64Attribute{
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				Description: "The maximum number of most recent output lines to keep in state. Only " +
					"valid when include_output is true, and only narrows the server's global cap. " +
					"Requires Gravitino >= 2.0.0.",
			},
			"output_max_bytes": schema.Int64Attribute{
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				Description: "The maximum number of most recent output bytes to keep in state. Only " +
					"valid when include_output is true, and only narrows the server's global cap. " +
					"Requires Gravitino >= 2.0.0.",
			},
			"job_id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "The server-generated unique identifier of the job run.",
			},
			"status": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: fmt.Sprintf("The status of the job run. One of: %s.", strings.Join(jobStatuses, ", ")),
			},
			"queued_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "The time the job was queued (RFC3339).",
			},
			"started_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "The time the job started (RFC3339).",
			},
			"finished_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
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
				Description: "The captured standard output of the job, as a list of lines. Only " +
					"populated when include_output is true, null otherwise. Requires Gravitino >= 2.0.0.",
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
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Description: "Audit information for the job run.",
			},
		},
	}
}

func (r *JobResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan JobResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Running job", map[string]interface{}{
		"metalake": plan.Metalake.ValueString(),
		"template": plan.JobTemplate.ValueString(),
	})

	output, ok := outputOptionsFromConfig(r.Client, &plan, &resp.Diagnostics)
	if !ok {
		return
	}

	runReq := &models.JobRunRequest{
		JobTemplateName: plan.JobTemplate.ValueString(),
		JobConf:         mapFromTF(plan.JobConf),
	}

	result, err := r.Client.RunJob(ctx, plan.Metalake.ValueString(), runReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("running job", plan.JobTemplate.ValueString(), err)...)
		return
	}

	// The run response carries the job object, but the API only captures the
	// output when the request asks for it, so a run that wants stdout/stderr
	// reads the job back once with the output parameters.
	if output != nil {
		result, err = r.Client.GetJob(ctx, plan.Metalake.ValueString(), result.Job.JobID, output)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading job output", result.Job.JobID, err)...)
			return
		}
	}

	setStateFromJob(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Job, &plan)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Ran job", map[string]interface{}{
		"metalake": plan.Metalake.ValueString(),
		"job_id":   plan.JobID.ValueString(),
	})
}

func (r *JobResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state JobResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading job", map[string]interface{}{
		"metalake": state.Metalake.ValueString(),
		"job_id":   state.JobID.ValueString(),
	})

	// An imported job has no recorded output preference yet; false keeps the
	// read identical to the pre-2.0.0 call and gives the next plan a known value.
	if state.IncludeOutput.IsNull() || state.IncludeOutput.IsUnknown() {
		state.IncludeOutput = types.BoolValue(false)
	}

	output, ok := outputOptionsFromConfig(r.Client, &state, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := r.Client.GetJob(ctx, state.Metalake.ValueString(), state.JobID.ValueString(), output)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading job", state.JobID.ValueString(), err)...)
		return
	}

	setStateFromJob(ctx, &resp.Diagnostics, state.Metalake.ValueString(), &result.Job, &state)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read job", map[string]interface{}{"job_id": state.JobID.ValueString()})
}

// Update only runs for the output preferences: every attribute that configures
// the run itself carries RequiresReplace. A job run is immutable, so an update
// re-reads the job with the planned output settings instead of mutating it.
func (r *JobResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state JobResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Metalake.Equal(state.Metalake) || !plan.JobTemplate.Equal(state.JobTemplate) ||
		!plan.JobConf.Equal(state.JobConf) {
		resp.Diagnostics.AddError(
			"Job update not supported",
			"A Gravitino job run is immutable. Changing job_template, job_conf or metalake starts a new job run.",
		)
		return
	}

	output, ok := outputOptionsFromConfig(r.Client, &plan, &resp.Diagnostics)
	if !ok {
		return
	}

	tflog.Debug(ctx, "Refreshing job output", map[string]interface{}{
		"metalake": plan.Metalake.ValueString(),
		"job_id":   plan.JobID.ValueString(),
	})

	result, err := r.Client.GetJob(ctx, plan.Metalake.ValueString(), plan.JobID.ValueString(), output)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("updating job", plan.JobID.ValueString(), err)...)
		return
	}

	setStateFromJob(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Job, &plan)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Refreshed job output", map[string]interface{}{"job_id": plan.JobID.ValueString()})
}

func (r *JobResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state JobResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := state.Metalake.ValueString()
	jobID := state.JobID.ValueString()

	tflog.Debug(ctx, "Cancelling job", map[string]interface{}{"metalake": metalake, "job_id": jobID})

	current, err := r.Client.GetJob(ctx, metalake, jobID, nil)
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: nothing to cancel.
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting job", jobID, err)...)
		return
	}

	// Cancelling a finished job is rejected by the server, so only interrupt
	// jobs that can still make progress.
	if !jobIsTerminal(current.Job.Status) {
		if _, err := r.Client.CancelJob(ctx, metalake, jobID); err != nil && !client.IsNotFoundError(err) {
			resp.Diagnostics.Append(client.NewResourceError("cancelling job", jobID, err)...)
			return
		}
		// Gravitino refuses to delete a job template while it still has active
		// jobs, and a cancelled job only becomes terminal once the job executor
		// has stopped it. Wait (bounded) so that destroying a template after its
		// jobs is deterministic whenever an executor is doing its work; if the
		// job stays active we continue anyway and let the template delete report
		// the server's own InUseException.
		waitForTerminalJob(ctx, r.Client, metalake, jobID)
	}

	tflog.Debug(ctx, "Cancelled job", map[string]interface{}{"metalake": metalake, "job_id": jobID})
}

// waitForTerminalJob polls until the job reaches a terminal status, the context is
// cancelled, or cancelPollTimeout elapses.
func waitForTerminalJob(ctx context.Context, c *client.Client, metalake, jobID string) {
	deadline := time.Now().Add(cancelPollTimeout)

	ticker := time.NewTicker(cancelPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Now().After(deadline) {
				return
			}
			current, err := c.GetJob(ctx, metalake, jobID, nil)
			if err != nil {
				return
			}
			if jobIsTerminal(current.Job.Status) {
				return
			}
		}
	}
}

func (r *JobResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	idx := strings.LastIndex(req.ID, ".")
	if idx == -1 || idx == 0 || idx == len(req.ID)-1 {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected 'metalake.job_id', got: %s", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), req.ID[:idx])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("job_id"), req.ID[idx+1:])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// jobIsTerminal reports whether a status is final, so cancelling is meaningless.
func jobIsTerminal(status string) bool {
	switch status {
	case "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

// setStateFromJob writes every schema attribute from an API response so no
// attribute is ever left unknown after apply.
func setStateFromJob(ctx context.Context, diags *diag.Diagnostics, metalake string, job *models.Job, model *JobResourceModel) {
	model.Metalake = types.StringValue(metalake)
	model.JobID = types.StringValue(job.JobID)
	model.JobTemplate = types.StringValue(job.JobTemplateName)
	model.Status = types.StringValue(job.Status)
	model.ID = types.StringValue(metalake + "." + job.JobID)
	model.QueuedAt = timeToString(job.QueuedAt)
	model.StartedAt = timeToString(job.StartedAt)
	model.FinishedAt = timeToString(job.FinishedAt)

	runtimeTemplate, d := models.JobTemplateToObjectValue(ctx, job.RuntimeJobTemplate)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.RuntimeJobTemplate = runtimeTemplate

	// The plan decides whether output belongs in state: a run without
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

	auditObj, d := auditToObjectValue(ctx, job.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.Audit = auditObj
}

func timeToString(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.Format(time.RFC3339))
}

func auditToObjectValue(_ context.Context, audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(context.Background(), audit)
}

func mapFromTF(m types.Map) map[string]string {
	result := make(map[string]string)
	if m.IsNull() || m.IsUnknown() {
		return result
	}
	for k, v := range m.Elements() {
		if strVal, ok := v.(types.String); ok {
			result[k] = strVal.ValueString()
		}
	}
	return result
}
