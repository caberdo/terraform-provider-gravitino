package policy

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &PolicyResource{}
var _ resource.ResourceWithImportState = &PolicyResource{}
var _ resource.ResourceWithConfigure = &PolicyResource{}

type PolicyResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &PolicyResource{}
}

type PolicyResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	Metalake             types.String `tfsdk:"metalake"`
	Name                 types.String `tfsdk:"name"`
	Comment              types.String `tfsdk:"comment"`
	PolicyType           types.String `tfsdk:"policy_type"`
	Enabled              types.Bool   `tfsdk:"enabled"`
	SupportedObjectTypes types.Set    `tfsdk:"supported_object_types"`
	Properties           types.Map    `tfsdk:"properties"`
	CustomRules          types.Map    `tfsdk:"custom_rules"`
	Audit                types.Object `tfsdk:"audit"`

	IcebergCompaction         types.Object `tfsdk:"iceberg_compaction"`
	IcebergOrphanFileRemoval  types.Object `tfsdk:"iceberg_orphan_file_removal"`
	IcebergRewriteManifests   types.Object `tfsdk:"iceberg_rewrite_manifests"`
	IcebergSnapshotExpiration types.Object `tfsdk:"iceberg_snapshot_expiration"`
	RowFilter                 types.Object `tfsdk:"row_filter"`
	ColumnMask                types.Object `tfsdk:"column_mask"`
	AccessControl             types.Object `tfsdk:"access_control"`
}

// nullContent sets every built-in content block to null. Conversion helpers
// use it to reset blocks that do not belong to the selected policy type, so no
// stale value survives an update.
func (m *PolicyResourceModel) nullContent() {
	m.IcebergCompaction = types.ObjectNull(models.PolicyIcebergCompactionAttrTypes())
	m.IcebergOrphanFileRemoval = types.ObjectNull(models.PolicyIcebergOrphanFileRemovalAttrTypes())
	m.IcebergRewriteManifests = types.ObjectNull(models.PolicyIcebergRewriteManifestsAttrTypes())
	m.IcebergSnapshotExpiration = types.ObjectNull(models.PolicyIcebergSnapshotExpirationAttrTypes())
	m.RowFilter = types.ObjectNull(models.PolicyRowFilterAttrTypes())
	m.ColumnMask = types.ObjectNull(models.PolicyColumnMaskAttrTypes())
	m.AccessControl = types.ObjectNull(models.PolicyAccessControlAttrTypes())
}

var AuditAttrTypes = models.AuditAttrTypes

func (r *PolicyResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_policy"
}

func (r *PolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino policy. `policy_type = \"custom\"` works on every supported server; the " +
			"built-in `system_*` types were added by Gravitino 2.0.0 and fail with an explicit version diagnostic on an " +
			"older server. A built-in policy sets exactly the content block that matches its `policy_type`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "name"),
				},
				Description: "Composite identifier in the format 'metalake.policy_name'.",
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The policy name. Renaming is performed in-place via the API's rename update.",
			},
			"comment": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "A comment or description for the policy.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"policy_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("custom"),
				Description: "The policy type: `custom` or one of the built-in `system_*` types (" + strings.Join(models.PolicyBuiltInTypes, ", ") + "). Known values are matched case-insensitively and sent to the server in their canonical lower-case form; the configured spelling is kept in state. The built-in types require Gravitino >= 2.0.0. Changing the canonical type requires creating a new policy.",
				Validators: []validator.String{
					stringvalidator.OneOfCaseInsensitive(models.PolicyTypes...),
				},
				PlanModifiers: []planmodifier.String{
					models.PolicyTypeRequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the policy is enabled. Toggled through the API's setPolicy (PATCH) endpoint.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"supported_object_types": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: fmt.Sprintf("The object types this policy supports; required for `custom` and not used by the built-in types. One or more of: %s. VIEW and FUNCTION require Gravitino >= 1.3.1 and SEMANTIC_MODEL and ONTOLOGY require Gravitino >= 2.0.0; they are rejected at create/update time on older servers. On Gravitino 2.0.0 the field is declarative only: it is not enforced, does not filter which objects a policy applies to, and object policy lookup ignores it. Updated in-place through the API's updateContent request.", strings.Join(models.PolicyObjectTypes, ", ")),
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(
						stringvalidator.OneOf(models.PolicyObjectTypes...),
					),
				},
			},
			"properties": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "A map of key-value properties for the policy.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"custom_rules": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "A map of custom rules for the policy. The API accepts any JSON value per rule; non-string server values are rendered as their JSON encoding (e.g. the number 123 as \"123\").",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				// No UseStateForUnknown: the server updates the audit fields on
				// every modify, so the value must be known only after apply.
				Description: "Audit information for the policy.",
			},
		},
		Blocks: policyContentBlocks(),
	}
}

func (r *PolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating policy", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})

	if !r.validatePolicy(ctx, &plan, &resp.Diagnostics) {
		return
	}

	createReq, contentDiags := buildPolicyCreateRequest(ctx, plan)
	resp.Diagnostics.Append(contentDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.Client.CreatePolicy(ctx, plan.Metalake.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating policy", plan.Name.ValueString(), err)...)
		return
	}

	setStateFromPolicy(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Policy, &plan)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created policy", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})
}

func (r *PolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading policy", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	result, err := r.Client.GetPolicy(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading policy", state.Name.ValueString(), err)...)
		return
	}

	setStateFromPolicy(ctx, &resp.Diagnostics, state.Metalake.ValueString(), &result.Policy, &state)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read policy", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

func (r *PolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state PolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := plan.Metalake.ValueString()
	currentName := state.Name.ValueString()
	enabled := plan.Enabled

	tflog.Debug(ctx, "Updating policy", map[string]interface{}{"metalake": metalake, "name": currentName})

	if !r.validatePolicy(ctx, &plan, &resp.Diagnostics) {
		return
	}

	// Unknown plan values (computed attributes that the plan could not resolve)
	// must never be turned into an update request.
	nameChanged := !plan.Name.IsUnknown() && !plan.Name.Equal(state.Name)
	commentChanged := !plan.Comment.IsUnknown() && !plan.Comment.Equal(state.Comment)
	contentChanged := plan.contentKnown(ctx) && !plan.PolicyType.IsUnknown() && !policyContentEqual(ctx, plan, state)
	enabledChanged := !plan.Enabled.IsUnknown() && !plan.Enabled.Equal(state.Enabled)

	var updatedPolicy *models.Policy

	if nameChanged || commentChanged || contentChanged {
		updates := make([]interface{}, 0, 3)
		if nameChanged {
			updates = append(updates, models.NewRenamePolicyRequest(plan.Name.ValueString()))
		}
		if commentChanged {
			updates = append(updates, models.NewUpdatePolicyCommentRequest(plan.Comment.ValueString()))
		}
		if contentChanged {
			content, diags := policyContentFromTF(ctx, plan)
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
			updates = append(updates, models.NewUpdatePolicyContentRequest(plan.PolicyType.ValueString(), content))
		}

		result, err := r.Client.UpdatePolicy(ctx, metalake, currentName, updates)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating policy", currentName, err)...)
			return
		}

		if nameChanged {
			currentName = plan.Name.ValueString()
		}
		updatedPolicy = &result.Policy
	}

	if enabledChanged {
		if _, err := r.Client.SetPolicyEnabled(ctx, metalake, currentName, plan.Enabled.ValueBool()); err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating policy enabled state", currentName, err)...)
			return
		}
	}

	if updatedPolicy != nil {
		setStateFromPolicy(ctx, &resp.Diagnostics, metalake, updatedPolicy, &plan)
	} else {
		// Nothing was sent to the server: every computed value must still be
		// known, so fall back to the values recorded in state.
		stateToModel(&plan, &state)
	}

	// The enable state applied above (or the unchanged planned value) is
	// authoritative; the alterPolicy response does not carry it.
	if !enabled.IsUnknown() {
		plan.Enabled = enabled
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated policy", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})
}

func (r *PolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting policy", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	_, err := r.Client.DeletePolicy(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: deletion is idempotent.
			tflog.Debug(ctx, "Policy already deleted", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting policy", state.Name.ValueString(), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted policy", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

func (r *PolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 2, "metalake.policy_name")
	if !ok {
		return
	}

	metalake, name := parts[0], parts[1]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func buildPolicyCreateRequest(ctx context.Context, model PolicyResourceModel) (*models.PolicyCreateRequest, diag.Diagnostics) {
	content, diags := policyContentFromTF(ctx, model)
	return &models.PolicyCreateRequest{
		Name:       model.Name.ValueString(),
		Comment:    model.Comment.ValueString(),
		PolicyType: models.CanonicalPolicyType(model.PolicyType.ValueString()),
		Enabled:    model.Enabled.ValueBool(),
		Content:    content,
	}, diags
}

// policyContentFromTF converts the content of the selected policy type into
// the API model. Only the matching member is set, so the request marshaler can
// never send content that belongs to another type.
func policyContentFromTF(ctx context.Context, model PolicyResourceModel) (*models.PolicyContent, diag.Diagnostics) {
	switch models.CanonicalPolicyType(model.PolicyType.ValueString()) {
	case "system_iceberg_compaction":
		content, diags := models.PolicyIcebergCompactionFromTFSDK(ctx, model.IcebergCompaction)
		return &models.PolicyContent{IcebergCompaction: content}, diags
	case "system_iceberg_orphan_file_removal":
		content, diags := models.PolicyIcebergOrphanFileRemovalFromTFSDK(ctx, model.IcebergOrphanFileRemoval)
		return &models.PolicyContent{IcebergOrphanFileRemoval: content}, diags
	case "system_iceberg_rewrite_manifests":
		content, diags := models.PolicyIcebergRewriteManifestsFromTFSDK(ctx, model.IcebergRewriteManifests)
		return &models.PolicyContent{IcebergRewriteManifests: content}, diags
	case "system_iceberg_snapshot_expiration":
		content, diags := models.PolicyIcebergSnapshotExpirationFromTFSDK(ctx, model.IcebergSnapshotExpiration)
		return &models.PolicyContent{IcebergSnapshotExpiration: content}, diags
	case "system_row_filter":
		content, diags := models.PolicyRowFilterFromTFSDK(ctx, model.RowFilter)
		return &models.PolicyContent{RowFilter: content}, diags
	case "system_column_mask":
		content, diags := models.PolicyColumnMaskFromTFSDK(ctx, model.ColumnMask)
		return &models.PolicyContent{ColumnMask: content}, diags
	case "system_access_control":
		content, diags := models.PolicyAccessControlFromTFSDK(ctx, model.AccessControl)
		return &models.PolicyContent{AccessControl: content}, diags
	default:
		return &models.PolicyContent{
			SupportedObjectTypes: listFromTF(model.SupportedObjectTypes),
			Properties:           mapFromTF(model.Properties),
			CustomRules:          mapFromTF(model.CustomRules),
		}, nil
	}
}

// validatePolicy runs the client-side validation shared by Create and Update:
// the content must match the policy type, its trigger modes and options must
// be consistent, and the configured server must support a built-in type and
// the version-restricted supported_object_types values.
func (r *PolicyResource) validatePolicy(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) bool {
	if !validatePolicyContent(ctx, model, diags) {
		return false
	}

	if err := r.Client.CheckPolicyTypeSupported(ctx, model.PolicyType.ValueString()); err != nil {
		diags.AddAttributeError(
			path.Root("policy_type"),
			"Unsupported policy_type value",
			err.Error(),
		)
		return false
	}

	return r.checkObjectTypesSupported(ctx, listFromTF(model.SupportedObjectTypes), diags)
}

// checkObjectTypesSupported rejects supportedObjectTypes values that the
// configured Gravitino server cannot store (VIEW/FUNCTION before 1.3.1,
// SEMANTIC_MODEL/ONTOLOGY before 2.0.0), so an older server produces a clear
// diagnostic instead of an opaque API 400. The client verifies the server
// version (GET /api/version) only when a version-restricted value is present.
// Reports whether the values may be sent.
func (r *PolicyResource) checkObjectTypesSupported(ctx context.Context, objectTypes []string, diags *diag.Diagnostics) bool {
	if err := r.Client.CheckPolicyObjectTypesSupported(ctx, objectTypes); err != nil {
		diags.AddAttributeError(
			path.Root("supported_object_types"),
			"Unsupported supported_object_types value",
			err.Error(),
		)
		return false
	}
	return true
}

// contentKnown reports whether every content input is resolved in the plan.
func (m PolicyResourceModel) contentKnown(_ context.Context) bool {
	if m.SupportedObjectTypes.IsUnknown() || m.Properties.IsUnknown() || m.CustomRules.IsUnknown() {
		return false
	}
	for _, block := range m.contentBlocks() {
		if block.object.IsUnknown() {
			return false
		}
	}
	return true
}

// policyContentEqual compares the canonical API payload of the plan and the
// state. The content of a policy is replaced as a whole, so a byte comparison of
// the type-selected payload is exactly the update the API would receive.
func policyContentEqual(ctx context.Context, plan, state PolicyResourceModel) bool {
	planContent, planDiags := policyContentFromTF(ctx, plan)
	stateContent, stateDiags := policyContentFromTF(ctx, state)
	if planDiags.HasError() || stateDiags.HasError() {
		return false
	}

	planJSON, planErr := planContent.MarshalForType(plan.PolicyType.ValueString())
	stateJSON, stateErr := stateContent.MarshalForType(state.PolicyType.ValueString())
	return planErr == nil && stateErr == nil && bytes.Equal(planJSON, stateJSON)
}

// contentBlockRef names one built-in content block and its policy type.
type contentBlockRef struct {
	policyType string
	name       string
	object     types.Object
}

func (m PolicyResourceModel) contentBlocks() []contentBlockRef {
	return []contentBlockRef{
		{"system_iceberg_compaction", "iceberg_compaction", m.IcebergCompaction},
		{"system_iceberg_orphan_file_removal", "iceberg_orphan_file_removal", m.IcebergOrphanFileRemoval},
		{"system_iceberg_rewrite_manifests", "iceberg_rewrite_manifests", m.IcebergRewriteManifests},
		{"system_iceberg_snapshot_expiration", "iceberg_snapshot_expiration", m.IcebergSnapshotExpiration},
		{"system_row_filter", "row_filter", m.RowFilter},
		{"system_column_mask", "column_mask", m.ColumnMask},
		{"system_access_control", "access_control", m.AccessControl},
	}
}

func setStateFromPolicy(ctx context.Context, diags *diag.Diagnostics, metalake string, policy *models.Policy, model *PolicyResourceModel) {
	if policy != nil {
		model.Name = types.StringValue(policy.Name)
		model.Comment = types.StringValue(policy.Comment)
		model.PolicyType = preservedPolicyType(model.PolicyType, policy.PolicyType)
		model.Enabled = types.BoolValue(policy.Enabled)
		model.ID = types.StringValue(metalake + "." + policy.Name)

		// Every content block is reset first, so a policy whose type changed or
		// whose content is partial cannot keep a stale value.
		model.nullContent()

		switch models.CanonicalPolicyType(policy.PolicyType) {
		case "custom":
			if policy.Content != nil {
				typesSet, d := types.SetValueFrom(ctx, types.StringType, models.NormalizePolicyObjectTypes(policy.Content.SupportedObjectTypes))
				diags.Append(d...)
				if !diags.HasError() {
					model.SupportedObjectTypes = typesSet
				}

				props, d := reconcileStringMap(ctx, model.Properties, policy.Content.Properties)
				diags.Append(d...)
				if !diags.HasError() {
					model.Properties = props
				}

				rules, d := reconcileStringMap(ctx, model.CustomRules, policy.Content.CustomRules)
				diags.Append(d...)
				if !diags.HasError() {
					model.CustomRules = rules
				}
			}
		default:
			// A built-in policy has no CustomPolicyContent fields.
			model.SupportedObjectTypes = types.SetNull(types.StringType)
			model.Properties = types.MapNull(types.StringType)
			model.CustomRules = types.MapNull(types.StringType)

			if policy.Content != nil {
				setBuiltInContent(ctx, diags, policy, model)
			}
		}

		auditObj, d := auditToObjectValue(ctx, policy.Audit)
		diags.Append(d...)
		if !diags.HasError() {
			model.Audit = auditObj
		}
	} else {
		model.ID = types.StringValue(metalake + "." + model.Name.ValueString())
	}

	model.Metalake = types.StringValue(metalake)

	// A response that omitted a section must not leave a computed attribute
	// unknown in state.
	if model.Comment.IsUnknown() {
		model.Comment = types.StringNull()
	}
	if model.PolicyType.IsUnknown() {
		model.PolicyType = types.StringNull()
	}
	if model.Enabled.IsUnknown() {
		model.Enabled = types.BoolNull()
	}
	if model.SupportedObjectTypes.IsUnknown() {
		model.SupportedObjectTypes = types.SetNull(types.StringType)
	}
	if model.Properties.IsUnknown() {
		model.Properties = types.MapNull(types.StringType)
	}
	if model.CustomRules.IsUnknown() {
		model.CustomRules = types.MapNull(types.StringType)
	}
	if model.IcebergCompaction.IsUnknown() {
		model.IcebergCompaction = types.ObjectNull(models.PolicyIcebergCompactionAttrTypes())
	}
	if model.IcebergOrphanFileRemoval.IsUnknown() {
		model.IcebergOrphanFileRemoval = types.ObjectNull(models.PolicyIcebergOrphanFileRemovalAttrTypes())
	}
	if model.IcebergRewriteManifests.IsUnknown() {
		model.IcebergRewriteManifests = types.ObjectNull(models.PolicyIcebergRewriteManifestsAttrTypes())
	}
	if model.IcebergSnapshotExpiration.IsUnknown() {
		model.IcebergSnapshotExpiration = types.ObjectNull(models.PolicyIcebergSnapshotExpirationAttrTypes())
	}
	if model.RowFilter.IsUnknown() {
		model.RowFilter = types.ObjectNull(models.PolicyRowFilterAttrTypes())
	}
	if model.ColumnMask.IsUnknown() {
		model.ColumnMask = types.ObjectNull(models.PolicyColumnMaskAttrTypes())
	}
	if model.AccessControl.IsUnknown() {
		model.AccessControl = types.ObjectNull(models.PolicyAccessControlAttrTypes())
	}
	if model.Audit.IsUnknown() {
		model.Audit = types.ObjectNull(AuditAttrTypes)
	}
}

// preservedPolicyType keeps the spelling already tracked in the plan or state
// when it names the same policy type as the server. policies.yaml matches
// known values case-insensitively but returns the canonical lower-case form;
// keeping the configured spelling avoids a case-only diff (and a replacement)
// without claiming a server value that differs from the response.
func preservedPolicyType(tracked types.String, serverPolicyType string) types.String {
	canonical := models.CanonicalPolicyType(serverPolicyType)
	if !tracked.IsNull() && !tracked.IsUnknown() && strings.EqualFold(tracked.ValueString(), canonical) {
		return types.StringValue(tracked.ValueString())
	}
	return types.StringValue(canonical)
}

// setBuiltInContent converts the content member selected by the server's// policy type into its Terraform block.
func setBuiltInContent(ctx context.Context, diags *diag.Diagnostics, policy *models.Policy, model *PolicyResourceModel) {
	switch models.CanonicalPolicyType(policy.PolicyType) {
	case "system_iceberg_compaction":
		block, d := models.PolicyIcebergCompactionToTFSDK(ctx, policy.Content.IcebergCompaction, model.IcebergCompaction)
		diags.Append(d...)
		if !diags.HasError() {
			model.IcebergCompaction = block
		}
	case "system_iceberg_orphan_file_removal":
		block, d := models.PolicyIcebergOrphanFileRemovalToTFSDK(ctx, policy.Content.IcebergOrphanFileRemoval, model.IcebergOrphanFileRemoval)
		diags.Append(d...)
		if !diags.HasError() {
			model.IcebergOrphanFileRemoval = block
		}
	case "system_iceberg_rewrite_manifests":
		block, d := models.PolicyIcebergRewriteManifestsToTFSDK(ctx, policy.Content.IcebergRewriteManifests, model.IcebergRewriteManifests)
		diags.Append(d...)
		if !diags.HasError() {
			model.IcebergRewriteManifests = block
		}
	case "system_iceberg_snapshot_expiration":
		block, d := models.PolicyIcebergSnapshotExpirationToTFSDK(ctx, policy.Content.IcebergSnapshotExpiration, model.IcebergSnapshotExpiration)
		diags.Append(d...)
		if !diags.HasError() {
			model.IcebergSnapshotExpiration = block
		}
	case "system_row_filter":
		block, d := models.PolicyRowFilterToTFSDK(ctx, policy.Content.RowFilter, model.RowFilter)
		diags.Append(d...)
		if !diags.HasError() {
			model.RowFilter = block
		}
	case "system_column_mask":
		block, d := models.PolicyColumnMaskToTFSDK(ctx, policy.Content.ColumnMask, model.ColumnMask)
		diags.Append(d...)
		if !diags.HasError() {
			model.ColumnMask = block
		}
	case "system_access_control":
		block, d := models.PolicyAccessControlToTFSDK(ctx, policy.Content.AccessControl, model.AccessControl)
		diags.Append(d...)
		if !diags.HasError() {
			model.AccessControl = block
		}
	}
}

// stateToModel fills computed values that were not provided by an API response
// (for example on an Update that sent nothing) with the values recorded in
// state, so that no computed attribute is left unknown.
func stateToModel(model, state *PolicyResourceModel) {
	metalake := state.Metalake.ValueString()

	model.Metalake = state.Metalake
	model.ID = types.StringValue(metalake + "." + model.Name.ValueString())

	if model.Comment.IsUnknown() {
		model.Comment = state.Comment
	}
	if model.PolicyType.IsUnknown() {
		model.PolicyType = state.PolicyType
	}
	if model.Enabled.IsUnknown() {
		model.Enabled = state.Enabled
	}
	if model.SupportedObjectTypes.IsUnknown() {
		model.SupportedObjectTypes = state.SupportedObjectTypes
	}
	if model.Properties.IsUnknown() {
		model.Properties = state.Properties
	}
	if model.CustomRules.IsUnknown() {
		model.CustomRules = state.CustomRules
	}
	if model.IcebergCompaction.IsUnknown() {
		model.IcebergCompaction = state.IcebergCompaction
	}
	if model.IcebergOrphanFileRemoval.IsUnknown() {
		model.IcebergOrphanFileRemoval = state.IcebergOrphanFileRemoval
	}
	if model.IcebergRewriteManifests.IsUnknown() {
		model.IcebergRewriteManifests = state.IcebergRewriteManifests
	}
	if model.IcebergSnapshotExpiration.IsUnknown() {
		model.IcebergSnapshotExpiration = state.IcebergSnapshotExpiration
	}
	if model.RowFilter.IsUnknown() {
		model.RowFilter = state.RowFilter
	}
	if model.ColumnMask.IsUnknown() {
		model.ColumnMask = state.ColumnMask
	}
	if model.AccessControl.IsUnknown() {
		model.AccessControl = state.AccessControl
	}
	if model.Audit.IsUnknown() {
		model.Audit = state.Audit
	}
}

// reconcileStringMap keeps exactly the keys already tracked by the plan/state
// value of an Optional+Computed map. Server-only keys must not be added to a
// map the configuration manages (they would produce an inconsistent result
// after apply and a perpetual diff), the value of a tracked key follows the
// server, and null/empty semantics are preserved: a configured empty map stays
// empty, a null map stays null.
//
// A map that is not tracked yet (unknown in the plan, or null right after an
// import) takes the server's map as-is, so that a refresh records what actually
// exists.
func reconcileStringMap(ctx context.Context, tracked types.Map, server map[string]string) (types.Map, diag.Diagnostics) {
	if tracked.IsUnknown() || tracked.IsNull() {
		return types.MapValueFrom(ctx, types.StringType, server)
	}

	elements := tracked.Elements()
	reconciled := make(map[string]attr.Value, len(elements))
	for key, planned := range elements {
		if value, ok := server[key]; ok {
			reconciled[key] = types.StringValue(value)
			continue
		}
		reconciled[key] = planned
	}

	return types.MapValueMust(types.StringType, reconciled), nil
}

func auditToObjectValue(ctx context.Context, audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(ctx, audit)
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

func listFromTF(l types.Set) []string {
	return tfutil.SetToStrings(l)
}
