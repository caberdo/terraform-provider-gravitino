package tag

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"
)

var _ resource.Resource = &TagResource{}
var _ resource.ResourceWithImportState = &TagResource{}
var _ resource.ResourceWithConfigure = &TagResource{}

type TagResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &TagResource{}
}

type TagResourceModel struct {
	ID               types.String `tfsdk:"id"`
	Metalake         types.String `tfsdk:"metalake"`
	Name             types.String `tfsdk:"name"`
	Comment          types.String `tfsdk:"comment"`
	Properties       types.Map    `tfsdk:"properties"`
	Audit            types.Object `tfsdk:"audit"`
	Inherited        types.Bool   `tfsdk:"inherited"`
	AllowedValues    types.Set    `tfsdk:"allowed_values"`
	AssignmentValues types.Set    `tfsdk:"assignment_values"`
}

var AuditAttrTypes = models.AuditAttrTypes

func (r *TagResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_tag"
}

func (r *TagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				// The id embeds the tag name, which a rename update changes in
				// place; CompoundID marks it unknown in that case.
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "name"),
				},
				Description: "Composite identifier in the format 'metalake.tag_name'. It changes when the tag is renamed.",
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Changing this forces a new tag to be created (Gravitino tags cannot be moved between metalakes).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The tag name. Renaming the tag is applied in place via Gravitino's rename update.",
			},
			"comment": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "A comment or description for the tag. Set it to an empty string to clear an existing comment; omitting the attribute leaves the server value untouched.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"properties": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "A map of key-value properties for the tag. Removing a property from the map removes it on the server; only keys that appear in this map are written to state. Omit the attribute to keep the current properties, or set it to {} to remove all of them.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				Description:    "Audit information for the tag. Gravitino rewrites lastModifier/lastModifiedTime on every update, so this stays unknown in the plan and is written on every read.",
			},
			"inherited": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the tag is inherited from a parent metadata object. Null when the server does not report it.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"allowed_values": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "The values this tag may be assigned with. Omit the attribute when creating the tag to allow any value; set it to [] to allow the tag only without a value. " +
					"Create-only: Gravitino's tag update API has no allowedValues change, so changing this attribute on an existing tag fails with an explicit diagnostic, and omitting it later keeps the value already in state. " +
					"Destroy and recreate the tag to change it (which also drops its existing associations). Requires Gravitino >= 2.0.0: on an older server it must be omitted, " +
					"is reported as null and the tag accepts any value.",
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.LengthAtMost(256)),
				},
			},
			"assignment_values": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The values assigned to the tag in the current metadata object context, as reported by the server. Null when the server reports no assignment context " +
					"(a tag read on its own). Always null on Gravitino versions before 2.0.0, which have no tag values.",
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *TagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating tag", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})

	if !r.checkAllowedValuesSupported(plan.AllowedValues, &resp.Diagnostics) {
		return
	}

	createReq := &models.TagCreateRequest{
		Name:          plan.Name.ValueString(),
		Comment:       plan.Comment.ValueString(),
		Properties:    mapFromTF(plan.Properties),
		AllowedValues: allowedValuesRequest(plan.AllowedValues),
	}

	result, err := r.Client.CreateTag(ctx, plan.Metalake.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating tag", plan.Name.ValueString(), err)...)
		return
	}

	setStateFromTag(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Tag, &plan)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created tag", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})
}

func (r *TagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading tag", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	result, err := r.Client.GetTag(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading tag", state.Name.ValueString(), err)...)
		return
	}

	setStateFromTag(ctx, &resp.Diagnostics, state.Metalake.ValueString(), &result.Tag, &state)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *TagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state TagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating tag", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	// allowed_values is create-only: tags.yaml has no allowedValues change in
	// TagUpdatesRequest (Gravitino 2.0.0), so accepting a change here would
	// silently drop it. Fail with an explicit diagnostic instead; replacing the
	// tag automatically would also delete every association it carries.
	if allowedValuesChanged(plan.AllowedValues, state.AllowedValues) {
		resp.Diagnostics.AddAttributeError(path.Root("allowed_values"), "allowed_values is create-only",
			"Gravitino's tag update API has no allowedValues change, so allowed_values cannot be modified on an existing tag. "+
				"Destroy and recreate the tag to change it; that also drops the tag's existing associations.")
		return
	}

	// The rename update must be sent to the current (old) name.
	oldName := state.Name.ValueString()

	var updates []interface{}

	if !plan.Name.Equal(state.Name) {
		updates = append(updates, models.NewRenameTagRequest(plan.Name.ValueString()))
	}

	if !plan.Comment.Equal(state.Comment) {
		updates = append(updates, models.NewUpdateTagCommentRequest(plan.Comment.ValueString()))
	}

	oldProps := mapFromTF(state.Properties)
	newProps := mapFromTF(plan.Properties)

	for k, v := range newProps {
		oldV, exists := oldProps[k]
		if !exists || oldV != v {
			updates = append(updates, models.NewSetTagPropertyRequest(k, v))
		}
	}

	for k := range oldProps {
		if _, exists := newProps[k]; !exists {
			updates = append(updates, models.NewRemoveTagPropertyRequest(k))
		}
	}

	if len(updates) > 0 {
		result, err := r.Client.UpdateTag(ctx, state.Metalake.ValueString(), oldName, updates)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating tag", oldName, err)...)
			return
		}
		setStateFromTag(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Tag, &plan)
	} else {
		// Nothing to update: refresh from the server so every computed attribute
		// keeps a known, real value.
		result, err := r.Client.GetTag(ctx, state.Metalake.ValueString(), oldName)
		if err != nil {
			if client.IsNotFoundError(err) {
				resp.State.RemoveResource(ctx)
				return
			}
			resp.Diagnostics.Append(client.NewResourceError("reading tag after update", oldName, err)...)
			return
		}
		setStateFromTag(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), &result.Tag, &plan)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated tag", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})
}

func (r *TagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting tag", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	_, err := r.Client.DeleteTag(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Tag already deleted", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting tag", state.Name.ValueString(), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted tag", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

func (r *TagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 2, "metalake.tag_name")
	if !ok {
		return
	}

	metalake, name := parts[0], parts[1]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// checkAllowedValuesSupported rejects allowed_values on a server that predates
// the 2.0.0 tag-values API, naming the required version instead of letting the
// server answer with an opaque 400. Omitted (null or still unknown) values cost
// no version comparison.
func (r *TagResource) checkAllowedValuesSupported(allowedValues types.Set, diags *diag.Diagnostics) bool {
	if allowedValues.IsNull() || allowedValues.IsUnknown() {
		return true
	}
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "tag allowed_values"); err != nil {
		diags.AddAttributeError(path.Root("allowed_values"), "Unsupported allowed_values", err.Error())
		return false
	}
	return true
}

func setStateFromTag(ctx context.Context, diags *diag.Diagnostics, metalake string, tag *models.Tag, model *TagResourceModel) {
	if tag != nil {
		model.Name = types.StringValue(tag.Name)
		model.Comment = commentFromServer(tag.Comment, model.Comment)
		model.ID = types.StringValue(metalake + "." + tag.Name)

		model.Properties = propertiesToState(ctx, tag.Properties, model.Properties, diags)

		if tag.Audit != nil {
			auditObj, d := auditToObjectValue(ctx, tag.Audit)
			diags.Append(d...)
			if !diags.HasError() {
				model.Audit = auditObj
			}
		} else {
			model.Audit = types.ObjectNull(AuditAttrTypes)
		}

		if tag.Inherited != nil {
			model.Inherited = types.BoolValue(*tag.Inherited)
		} else {
			model.Inherited = types.BoolNull()
		}

		model.AllowedValues = tagValuesToSet(tag.AllowedValues, diags)
		model.AssignmentValues = tagValuesToSet(&tag.AssignmentValues, diags)
	} else {
		model.ID = types.StringValue(metalake + "." + model.Name.ValueString())
	}

	model.Metalake = types.StringValue(metalake)
}

func auditToObjectValue(ctx context.Context, audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(ctx, audit)
}

// commentFromServer resolves a tag comment to a known value: the server value when
// it has one, otherwise the planned value when the plan is known, otherwise null.
// An absent server comment must never leave the state unknown.
func commentFromServer(server string, planned types.String) types.String {
	if server != "" {
		return types.StringValue(server)
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		return types.StringValue(planned.ValueString())
	}
	return types.StringNull()
}

// allowedValuesRequest turns the planned set into the create request field. A
// null or still-unknown set omits allowedValues entirely, so a tag on a server
// older than 2.0.0 keeps the exact v1.3 create payload; a known empty set sends
// "allowedValues": [] (the tag may only be assigned without a value).
func allowedValuesRequest(value types.Set) *[]string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	values := tfutil.SetToStrings(value)
	return &values
}

// allowedValuesChanged reports whether a plan moves allowed_values away from the
// state it was created with. Unknown values are not diffed: the framework
// resolves them during apply.
func allowedValuesChanged(plan, state types.Set) bool {
	if plan.IsUnknown() || state.IsUnknown() {
		return false
	}
	if plan.IsNull() != state.IsNull() {
		return true
	}
	if plan.IsNull() {
		return false
	}
	return !plan.Equal(state)
}

// tagValuesToSet maps a nullable server array onto a Terraform set, keeping the
// null/empty distinction the API documents: null means "any value allowed" (or
// "no assignment context"), an empty array means "no allowed value" (or
// "assigned without a value").
func tagValuesToSet(values *[]string, diags *diag.Diagnostics) types.Set {
	if values == nil || *values == nil {
		return types.SetNull(types.StringType)
	}
	set, d := tfutil.StringsToSet(*values)
	diags.Append(d...)
	if diags.HasError() {
		return types.SetNull(types.StringType)
	}
	return set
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

// propertiesToState maps the properties the server reports onto the keys that are
// in the plan/state. Gravitino may report keys the configuration does not contain;
// storing those would fail Terraform's "inconsistent result after apply" check,
// while dropping configured keys would cause perpetual drift.
func propertiesToState(ctx context.Context, server map[string]string, planned types.Map, diags *diag.Diagnostics) types.Map {
	if planned.IsNull() || planned.IsUnknown() {
		if len(server) == 0 {
			return types.MapNull(types.StringType)
		}
		props, d := types.MapValueFrom(ctx, types.StringType, server)
		diags.Append(d...)
		return props
	}

	// A known map (including a configured empty map) keeps exactly its own keys.
	result := make(map[string]string, len(planned.Elements()))
	for key := range planned.Elements() {
		if value, ok := server[key]; ok {
			result[key] = value
			continue
		}
		if plannedValue, ok := planned.Elements()[key].(types.String); ok {
			result[key] = plannedValue.ValueString()
		}
	}

	props, d := types.MapValueFrom(ctx, types.StringType, result)
	diags.Append(d...)
	return props
}
