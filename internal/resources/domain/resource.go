package domain

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"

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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &DomainResource{}
var _ resource.ResourceWithImportState = &DomainResource{}
var _ resource.ResourceWithConfigure = &DomainResource{}

const domainResourceDescription = "Manages a Gravitino domain: a business area that groups data assets, " +
	"glossary terms and knowledge base articles. Requires Gravitino >= 2.0.0, which introduced domains. " +
	"Objects join a domain through its backing tag, and membership flows down the metadata tree. " +
	"Every operation is rejected on an older server with an explicit diagnostic."

type DomainResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &DomainResource{}
}

// DomainResourceModel is the Terraform model of a domain. BackingTag stays a
// types.Object so the nested `name`/`create` pair travels with the plan.
type DomainResourceModel struct {
	ID         types.String `tfsdk:"id"`
	Metalake   types.String `tfsdk:"metalake"`
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Status     types.String `tfsdk:"status"`
	Parent     types.String `tfsdk:"parent"`
	BackingTag types.Object `tfsdk:"backing_tag"`
	Audit      types.Object `tfsdk:"audit"`
}

// DomainBackingTagModel is the Terraform model of the `backing_tag` block.
type DomainBackingTagModel struct {
	Name   types.String `tfsdk:"name"`
	Create types.Bool   `tfsdk:"create"`
}

var (
	AuditAttrTypes      = models.AuditAttrTypes
	BackingTagAttrTypes = map[string]attr.Type{
		"name":   types.StringType,
		"create": types.BoolType,
	}
)

func (r *DomainResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_domain"
}

func (r *DomainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: domainResourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				// The id embeds the domain name, which the rename update changes
				// in place; CompoundID marks it unknown in that case.
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "name"),
				},
				Description: "Composite identifier in the format 'metalake.domain_name'. It changes when the domain is renamed.",
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Changing this forces a new domain to be created (domains cannot be moved between metalakes).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
				Description: "The domain name. Names are unique across top-level domains and subdomains and follow the catalog " +
					"naming rules: ASCII letters, digits, underscores or hyphens, starting with a letter, digit or underscore. " +
					"Renaming the domain is applied in place through the API's rename update.",
			},
			"comment": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "A comment or description for the domain. Set it to an empty string to clear an existing comment; omitting the attribute leaves the server value untouched. Updated in place through the API's updateComment request.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"properties": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "A map of key-value properties for the domain. Removing a key removes it on the server; only the keys managed by this resource are written to state. Omit the attribute to keep the current properties, or set it to {} to remove all of them.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: fmt.Sprintf("The domain status, one of %q or %q. A domain is always created as a draft; setting %q "+
					"publishes it right after creation, which requires its parent (when set) to be published too. "+
					"Unpublishing requires the domain to have no published subdomains. Updated in place through "+
					"PATCH /metalakes/{metalake}/domains/{domain}.", models.DomainStatusDraft, models.DomainStatusPublished, models.DomainStatusPublished),
				Validators: []validator.String{
					stringvalidator.OneOf(models.DomainStatusDraft, models.DomainStatusPublished),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"parent": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "The name of the top-level parent domain, or null for a top-level domain. A domain nests one level deep, " +
					"so the parent must itself be top-level. Attaching or moving the domain is applied in place through " +
					"PUT /metalakes/{metalake}/domains/{domain}/parent; setting it to null detaches it through DELETE.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"backing_tag": schema.SingleNestedAttribute{
				Required: true,
				Description: "The tag that backs the domain. Objects that carry the tag without a value are members of the domain. " +
					"The API requires an explicit backing tag on create.",
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Required: true,
						Description: "The backing tag name. With `create = false` the tag must already exist and must accept an assignment " +
							"without a value (a tag with an allowed-values list is rejected). Changing the name binds the new tag in place " +
							"through PUT /metalakes/{metalake}/domains/{domain}/backingTag; member assignments are not migrated.",
					},
					"create": schema.BoolAttribute{
						Optional: true,
						Computed: true,
						Default:  booldefault.StaticBool(false),
						Description: "When true, create a new valueless tag as part of the create; the server never adopts an existing tag. " +
							"When false, bind an existing tag. Only used at create time.",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				// No UseStateForUnknown: the server rewrites the audit fields on
				// every modify, so the value must be known only after apply.
				Description: "Audit information for the domain. Because the API omits it from list responses, it is read from the domain snapshot.",
			},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced domains. An unknown version stays permissive, matching
// client.AtLeast.
func (r *DomainResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_domain resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *DomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := plan.Metalake.ValueString()
	name := plan.Name.ValueString()

	tflog.Debug(ctx, "Creating domain", map[string]interface{}{"metalake": metalake, "name": name})

	createReq, ok := buildDomainCreateRequest(&plan, &resp.Diagnostics)
	if !ok {
		return
	}

	result, err := r.Client.CreateDomain(ctx, metalake, createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating domain", name, err)...)
		return
	}

	// A domain is always created as a draft. Publish it in a second request
	// when the plan asked for a published domain. The desired status is read
	// before the create response is applied, which carries the draft status.
	publish := isPublished(plan.Status)

	// applyDomain keeps the planned backing_tag when the create response omits
	// it: the binding was just established, so nulling it would make the apply
	// result inconsistent with the plan.
	applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &plan, true)
	if resp.Diagnostics.HasError() {
		return
	}

	if publish {
		statusResult, err := r.Client.SetDomainStatus(ctx, metalake, plan.Name.ValueString(), models.DomainStatusPublished)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("publishing domain", name, err)...)
			return
		}
		applyDomain(ctx, &resp.Diagnostics, metalake, &statusResult.Domain, &plan, true)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created domain", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})
}

// buildDomainCreateRequest maps the plan onto DomainCreateRequest. The backing
// tag is mandatory, so a plan without a known tag name is rejected before any
// request is sent.
func buildDomainCreateRequest(plan *DomainResourceModel, diags *diag.Diagnostics) (*models.DomainCreateRequest, bool) {
	tagName, ok := backingTagName(plan.BackingTag)
	if !ok {
		diags.AddAttributeError(
			path.Root("backing_tag"),
			"Missing backing tag",
			"A domain requires a backing tag: set backing_tag.name to the tag that backs the domain.",
		)
		return nil, false
	}

	createReq := &models.DomainCreateRequest{
		Name:    plan.Name.ValueString(),
		Parent:  stringPointer(plan.Parent),
		Comment: stringPointer(plan.Comment),
		BackingTag: &models.BackingTagRequest{
			Name:   tagName,
			Create: boolAttribute(plan.BackingTag, "create"),
		},
	}
	if props := mapFromTF(plan.Properties); len(props) > 0 {
		createReq.Properties = props
	}

	return createReq, true
}

func (r *DomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()

	tflog.Debug(ctx, "Reading domain", map[string]interface{}{"metalake": metalake, "name": name})

	result, err := r.Client.GetDomain(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading domain", name, err)...)
		return
	}

	// A read trusts the server: when the backing tag has been deleted, the
	// response carries no backingTag and state records the missing binding
	// instead of silently restoring it.
	applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &state, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read domain", map[string]interface{}{"metalake": metalake, "name": state.Name.ValueString()})
}

func (r *DomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	currentName := state.Name.ValueString()

	tflog.Debug(ctx, "Updating domain", map[string]interface{}{"metalake": metalake, "name": currentName})

	// Unknown plan values are resolved during apply; they must never be turned
	// into an update request or compared with state.
	nameChanged := !plan.Name.IsUnknown() && !plan.Name.Equal(state.Name)
	commentChanged := !plan.Comment.IsUnknown() && !plan.Comment.Equal(state.Comment)
	propertiesChanged := !plan.Properties.IsUnknown() && !mapsEqual(mapFromTF(plan.Properties), mapFromTF(state.Properties))
	parentChanged := !plan.Parent.IsUnknown() && !plan.Parent.Equal(state.Parent)
	statusChanged := !plan.Status.IsUnknown() && !plan.Status.Equal(state.Status)

	planTagName, planTagKnown := backingTagName(plan.BackingTag)
	stateTagName, _ := backingTagName(state.BackingTag)
	backingTagChanged := planTagKnown && planTagName != stateTagName

	// The desired values are captured before any request is sent: applying a
	// response overwrites the model with the server's current snapshot, which
	// still carries the old parent/status/backing tag for the requests that
	// follow.
	desiredParent := plan.Parent
	desiredStatus := plan.Status
	desiredTagName := planTagName

	oldProps := mapFromTF(state.Properties)
	newProps := mapFromTF(plan.Properties)

	var updates []interface{}
	if nameChanged {
		updates = append(updates, models.NewRenameDomainRequest(plan.Name.ValueString()))
	}
	if commentChanged {
		updates = append(updates, models.NewUpdateDomainCommentRequest(stringPointer(plan.Comment)))
	}
	if propertiesChanged {
		for key, value := range newProps {
			if oldValue, ok := oldProps[key]; !ok || oldValue != value {
				updates = append(updates, models.NewSetDomainPropertyRequest(key, value))
			}
		}
		for key := range oldProps {
			if _, ok := newProps[key]; !ok {
				updates = append(updates, models.NewRemoveDomainPropertyRequest(key))
			}
		}
	}

	sent := false

	// The rename must target the current (old) name; every later request uses
	// the new one.
	if len(updates) > 0 {
		result, err := r.Client.UpdateDomain(ctx, metalake, currentName, updates)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating domain", currentName, err)...)
			return
		}
		applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &plan, true)
		currentName = plan.Name.ValueString()
		sent = true
	}

	if parentChanged {
		var (
			result *models.DomainResponse
			err    error
		)
		if desiredParent.IsNull() {
			result, err = r.Client.RemoveDomainParent(ctx, metalake, currentName)
		} else {
			result, err = r.Client.SetDomainParent(ctx, metalake, currentName, desiredParent.ValueString())
		}
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating domain parent", currentName, err)...)
			return
		}
		applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &plan, true)
		sent = true
	}

	if statusChanged {
		result, err := r.Client.SetDomainStatus(ctx, metalake, currentName, desiredStatus.ValueString())
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating domain status", currentName, err)...)
			return
		}
		applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &plan, true)
		sent = true
	}

	if backingTagChanged {
		result, err := r.Client.SetDomainBackingTag(ctx, metalake, currentName, &desiredTagName)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating domain backing tag", currentName, err)...)
			return
		}
		applyDomain(ctx, &resp.Diagnostics, metalake, &result.Domain, &plan, true)
		sent = true
	}

	if !sent {
		// Nothing was sent: every computed value must still be known, so fall
		// back to the values recorded in state.
		stateToModel(&plan, &state)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated domain", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})
}

func (r *DomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()

	tflog.Debug(ctx, "Deleting domain", map[string]interface{}{"metalake": metalake, "name": name})

	// Only a draft domain can be deleted; unpublish a published one first so
	// that destroying the resource always converges.
	if isPublished(state.Status) {
		if _, err := r.Client.SetDomainStatus(ctx, metalake, name, models.DomainStatusDraft); err != nil {
			if !client.IsNotFoundError(err) {
				resp.Diagnostics.Append(client.NewResourceError("unpublishing domain before delete", name, err)...)
				return
			}
			tflog.Debug(ctx, "Domain already deleted", map[string]interface{}{"metalake": metalake, "name": name})
			return
		}
	}

	result, err := r.Client.DeleteDomain(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: deletion is idempotent.
			tflog.Debug(ctx, "Domain already deleted", map[string]interface{}{"metalake": metalake, "name": name})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting domain", name, err)...)
		return
	}

	if !result.Dropped {
		// The API answers dropped=false for a domain that is already absent or
		// hidden from the caller; both mean there is nothing left to delete.
		tflog.Debug(ctx, "Domain already absent", map[string]interface{}{"metalake": metalake, "name": name})
		return
	}

	tflog.Debug(ctx, "Deleted domain", map[string]interface{}{"metalake": metalake, "name": name})
}

func (r *DomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 2, "metalake.domain_name")
	if !ok {
		return
	}

	metalake, name := parts[0], parts[1]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// applyDomain copies a server snapshot into model. keepBackingTag preserves the
// model's backing tag when the response omits it, which is what a create, an
// update or a rename response may do; a read passes false so that a deleted tag
// is recorded as an unbound domain.
func applyDomain(ctx context.Context, diags *diag.Diagnostics, metalake string, domain *models.Domain, model *DomainResourceModel, keepBackingTag bool) {
	model.Metalake = types.StringValue(metalake)

	if domain != nil {
		model.Name = types.StringValue(domain.Name)
		model.ID = types.StringValue(metalake + "." + domain.Name)
		model.Comment = commentFromServer(domain.Comment, model.Comment)
		model.Status = statusFromServer(domain.Status, model.Status)
		model.Properties = propertiesToState(ctx, domain.Properties, model.Properties, diags)

		if domain.Parent != nil && *domain.Parent != "" {
			model.Parent = types.StringValue(*domain.Parent)
		} else {
			model.Parent = types.StringNull()
		}

		tagName := ""
		if domain.BackingTag != nil {
			tagName = domain.BackingTag.Name
		}
		if tagName != "" {
			create := boolAttribute(model.BackingTag, "create")
			obj, d := backingTagObject(tagName, create)
			diags.Append(d...)
			if !diags.HasError() {
				model.BackingTag = obj
			}
		} else if !keepBackingTag {
			model.BackingTag = types.ObjectNull(BackingTagAttrTypes)
		}

		auditObj, d := models.AuditToObjectValue(ctx, domain.Audit)
		diags.Append(d...)
		if !diags.HasError() {
			model.Audit = auditObj
		}
	} else {
		model.ID = types.StringValue(metalake + "." + model.Name.ValueString())
	}

	// A response that omitted a section must not leave a computed attribute
	// unknown in state.
	if model.Comment.IsUnknown() {
		model.Comment = types.StringNull()
	}
	if model.Status.IsUnknown() {
		model.Status = types.StringNull()
	}
	if model.Properties.IsUnknown() {
		model.Properties = types.MapNull(types.StringType)
	}
	if model.Parent.IsUnknown() {
		model.Parent = types.StringNull()
	}
	if model.BackingTag.IsUnknown() {
		model.BackingTag = types.ObjectNull(BackingTagAttrTypes)
	}
	if model.Audit.IsUnknown() {
		model.Audit = types.ObjectNull(AuditAttrTypes)
	}
}

// stateToModel fills computed values that no API response provided (an update
// that sent nothing) with the values recorded in state, so that no computed
// attribute is left unknown.
func stateToModel(model, state *DomainResourceModel) {
	metalake := state.Metalake.ValueString()

	model.Metalake = state.Metalake
	model.ID = types.StringValue(metalake + "." + model.Name.ValueString())

	if model.Comment.IsUnknown() {
		model.Comment = state.Comment
	}
	if model.Properties.IsUnknown() {
		model.Properties = state.Properties
	}
	if model.Status.IsUnknown() {
		model.Status = state.Status
	}
	if model.Parent.IsUnknown() {
		model.Parent = state.Parent
	}
	if model.BackingTag.IsUnknown() {
		model.BackingTag = state.BackingTag
	}
	if model.Audit.IsUnknown() {
		model.Audit = state.Audit
	}
}

// backingTagObject builds the Terraform object of the backing_tag block.
func backingTagObject(name string, create bool) (types.Object, diag.Diagnostics) {
	return types.ObjectValue(BackingTagAttrTypes, map[string]attr.Value{
		"name":   types.StringValue(name),
		"create": types.BoolValue(create),
	})
}

// backingTagName returns the known tag name of a backing_tag object. The second
// result is false when the object is null or its name is not resolved yet, so a
// partially unknown plan is never sent to the API.
func backingTagName(obj types.Object) (string, bool) {
	if obj.IsNull() || obj.IsUnknown() {
		return "", false
	}
	name, ok := obj.Attributes()["name"].(types.String)
	if !ok || name.IsNull() || name.IsUnknown() {
		return "", false
	}
	return name.ValueString(), true
}

// boolAttribute reads a boolean member of a Terraform object, returning false
// when it is absent, null or unknown.
func boolAttribute(obj types.Object, name string) bool {
	if obj.IsNull() || obj.IsUnknown() {
		return false
	}
	value, ok := obj.Attributes()[name].(types.Bool)
	if !ok || value.IsNull() || value.IsUnknown() {
		return false
	}
	return value.ValueBool()
}

// stringPointer converts an optional String into the nullable pointer the API
// requests use: null stays nil, a known value becomes a pointer to its string.
func stringPointer(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueString()
	return &v
}

func isPublished(status types.String) bool {
	return !status.IsNull() && !status.IsUnknown() &&
		strings.EqualFold(status.ValueString(), models.DomainStatusPublished)
}

// statusFromServer normalises the server status to the lowercase enum value the
// schema validates, keeping the planned value when the response omits it.
func statusFromServer(server string, planned types.String) types.String {
	normalised := strings.ToLower(strings.TrimSpace(server))
	if normalised != "" {
		return types.StringValue(normalised)
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		return types.StringValue(strings.ToLower(strings.TrimSpace(planned.ValueString())))
	}
	return types.StringNull()
}

// commentFromServer resolves a domain comment to a known value: the server value
// when it has one, otherwise the planned value when the plan is known, otherwise
// null. An absent server comment must never leave the state unknown.
func commentFromServer(server string, planned types.String) types.String {
	if server != "" {
		return types.StringValue(server)
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		return types.StringValue(planned.ValueString())
	}
	return types.StringNull()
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

// propertiesToState maps the properties the server reports onto the keys that
// are in the plan/state. Gravitino may report keys the configuration does not
// contain; storing those would fail Terraform's "inconsistent result after
// apply" check, while dropping configured keys would cause perpetual drift.
func propertiesToState(ctx context.Context, server map[string]string, planned types.Map, diags *diag.Diagnostics) types.Map {
	if planned.IsNull() || planned.IsUnknown() {
		if len(server) == 0 {
			return types.MapNull(types.StringType)
		}
		props, d := types.MapValueFrom(ctx, types.StringType, server)
		diags.Append(d...)
		return props
	}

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

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
