package tag

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &TagPolicyAssociationResource{}
var _ resource.ResourceWithImportState = &TagPolicyAssociationResource{}
var _ resource.ResourceWithConfigure = &TagPolicyAssociationResource{}
var _ resource.ResourceWithValidateConfig = &TagPolicyAssociationResource{}

// TagPolicyAssociationResource attaches a policy to a tag, the governance model
// Gravitino 2.0.0 introduced when it removed direct policy associations. The
// selector decides whether the policy applies to every assignment of the tag
// (ALL_VALUES) or only to assignments carrying a specific value (TAG_VALUE).
//
// The API has a real POST and DELETE for the pair, so create and destroy are one
// request each. Gravitino answers 409 when the policy is already associated with
// the tag; the resource treats that as success only when the existing selector
// matches the configured one.
type TagPolicyAssociationResource struct {
	providerbase.Resource
}

func NewPolicyAssociation() resource.Resource {
	return &TagPolicyAssociationResource{}
}

type TagPolicyAssociationResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Metalake      types.String `tfsdk:"metalake"`
	Tag           types.String `tfsdk:"tag"`
	Policy        types.String `tfsdk:"policy"`
	SelectorType  types.String `tfsdk:"selector_type"`
	SelectorValue types.String `tfsdk:"selector_value"`
}

func (r *TagPolicyAssociationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_tag_policy_association"
}

func (r *TagPolicyAssociationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches a policy to a tag, the governance model Gravitino 2.0.0 uses to select policies through tags. " +
			"The selector decides whether the policy applies to every assignment of the tag (ALL_VALUES) or only to assignments " +
			"carrying a specific value (TAG_VALUE). All attributes force a replacement: Gravitino has no update endpoint for an " +
			"association, so a changed selector is detached and attached again. Requires Gravitino >= 2.0.0; on an older server " +
			"the association is rejected with an explicit diagnostic, where gravitino_policy_association remains the supported path.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "tag", "policy", "selector_type", "selector_value"),
				},
				Description: "Composite identifier in the format 'metalake.tag.policy.selector_type', plus '.selector_value' for a TAG_VALUE selector. " +
					"Requires Gravitino >= 2.0.0.",
			},
			"metalake": schema.StringAttribute{
				Required: true,
				Description: "The metalake name. Changing this forces the association to be recreated. " +
					"Requires Gravitino >= 2.0.0.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"tag": schema.StringAttribute{
				Required: true,
				Description: "The name of the tag the policy is attached to. Changing this forces the association to be recreated. " +
					"Requires Gravitino >= 2.0.0.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"policy": schema.StringAttribute{
				Required: true,
				Description: "The name of the policy to attach to the tag. Changing this forces the association to be recreated. " +
					"Requires Gravitino >= 2.0.0.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"selector_type": schema.StringAttribute{
				Required: true,
				Description: fmt.Sprintf("How the policy selects the tag's assignments. One of: %s. "+
					"ALL_VALUES applies the policy to every assignment of the tag; TAG_VALUE applies it only to assignments carrying selector_value. "+
					"Changing this forces the association to be recreated. Requires Gravitino >= 2.0.0.",
					strings.Join(models.PolicySelectorTypes, ", ")),
				Validators: []validator.String{
					stringvalidator.OneOf(models.PolicySelectorTypes...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"selector_value": schema.StringAttribute{
				Optional: true,
				Description: "The assignment value a TAG_VALUE selector matches, at most 256 characters. It is required when selector_type is TAG_VALUE " +
					"and must be omitted when selector_type is ALL_VALUES. Changing this forces the association to be recreated. " +
					"Requires Gravitino >= 2.0.0.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(256),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

// ValidateConfig enforces the one cross-field rule the schema validators cannot
// express: selector_value is required for TAG_VALUE and forbidden for
// ALL_VALUES. Values the framework has not resolved yet are validated during
// apply.
func (r *TagPolicyAssociationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config TagPolicyAssociationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.SelectorType.IsUnknown() || config.SelectorType.IsNull() || config.SelectorValue.IsUnknown() {
		return
	}
	if err := validateSelector(config.SelectorType.ValueString(), optionalSelectorValue(config.SelectorValue)); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("selector_value"), "Invalid selector", err.Error())
	}
}

func (r *TagPolicyAssociationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TagPolicyAssociationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := plan.Metalake.ValueString()
	tag := plan.Tag.ValueString()
	policy := plan.Policy.ValueString()
	selectorType := plan.SelectorType.ValueString()
	value := optionalSelectorValue(plan.SelectorValue)

	tflog.Debug(ctx, "Creating tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy, "selector_type": selectorType,
	})

	if !r.checkServerVersion(ctx, &resp.Diagnostics) {
		return
	}
	if err := validateSelector(selectorType, value); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("selector_value"), "Invalid selector", err.Error())
		return
	}

	request := &models.PolicyTagAddRequest{Selector: models.NewPolicyAssociationSelector(selectorType, value)}
	if _, err := r.Client.AssociatePolicyWithTag(ctx, metalake, tag, policy, request); err != nil {
		if !client.IsConflictError(err) {
			resp.Diagnostics.Append(client.NewResourceError("associating policy with tag", associationLabel(metalake, tag, policy), err)...)
			return
		}

		// A 409 means the pair is already associated. That is success when the
		// server reports the configured selector: a repeated apply is
		// idempotent. A different selector is a real conflict, because
		// accepting it would leave state claiming a selector the server does
		// not apply.
		existing, found, detailed, lookupErr := r.existingAssociation(ctx, metalake, tag, policy)
		if lookupErr != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading policies of tag", tag, lookupErr)...)
			return
		}
		if !found || !detailed {
			resp.Diagnostics.AddAttributeError(
				path.Root("policy"),
				"Policy is already associated with the tag",
				fmt.Sprintf("Policy %q is already associated with tag %q in metalake %q, but the server did not report the existing selector. "+
					"Import the association (terraform import gravitino_tag_policy_association.example %s) to adopt it instead of recreating it.",
					policy, tag, metalake, resourceutil.TagPolicyAssociationID(metalake, tag, policy, selectorType, value)),
			)
			return
		}
		if !sameSelector(existing, selectorType, value) {
			resp.Diagnostics.AddAttributeError(
				path.Root("selector_value"),
				"Policy is already associated with the tag",
				fmt.Sprintf("Policy %q is already associated with tag %q using the %s selector, not %s. "+
					"Remove the existing association first, or align selector_type and selector_value with it.",
					policy, tag, describeSelector(existing), describeSelector(models.NewPolicyAssociationSelector(selectorType, value))),
			)
			return
		}

		tflog.Debug(ctx, "Tag-policy association already exists with the configured selector", map[string]interface{}{
			"metalake": metalake, "tag": tag, "policy": policy,
		})
	}

	setTagPolicyAssociationState(&plan, metalake, tag, policy, selectorType, value)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy, "selector_type": selectorType,
	})
}

func (r *TagPolicyAssociationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TagPolicyAssociationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := state.Metalake.ValueString()
	tag := state.Tag.ValueString()
	policy := state.Policy.ValueString()

	tflog.Debug(ctx, "Reading tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy,
	})

	if !r.checkServerVersion(ctx, &resp.Diagnostics) {
		return
	}

	existing, found, detailed, err := r.existingAssociation(ctx, metalake, tag, policy)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading policies of tag", tag, err)...)
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	selectorType, value := state.SelectorType.ValueString(), optionalSelectorValue(state.SelectorValue)
	if detailed && existing.Type != "" {
		// The server is authoritative for the selector, so drift in the
		// selector shows up in the next plan.
		selectorType, value = existing.Type, existing.ValueString()
	}

	setTagPolicyAssociationState(&state, metalake, tag, policy, selectorType, value)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy, "selector_type": selectorType,
	})
}

// Update is unreachable: every attribute carries RequiresReplace, and Gravitino
// has no endpoint that changes an existing association's selector. Failing
// explicitly keeps a framework or schema change from silently dropping an edit.
func (r *TagPolicyAssociationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "Rejecting an in-place update of a tag-policy association", map[string]interface{}{})
	resp.Diagnostics.AddError(
		"Tag-policy association cannot be updated in place",
		"Gravitino has no update endpoint for a tag-policy association: changing metalake, tag, policy, selector_type or selector_value replaces it. "+
			"Every attribute carries RequiresReplace(), so Terraform should have planned a replacement instead of an update.",
	)
}

func (r *TagPolicyAssociationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TagPolicyAssociationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := state.Metalake.ValueString()
	tag := state.Tag.ValueString()
	policy := state.Policy.ValueString()

	tflog.Debug(ctx, "Deleting tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy,
	})

	if !r.checkServerVersion(ctx, &resp.Diagnostics) {
		return
	}

	if err := r.Client.RemovePolicyFromTag(ctx, metalake, tag, policy); err != nil {
		if client.IsNotFoundError(err) {
			// The tag, the policy or the association is already gone.
			tflog.Debug(ctx, "Tag-policy association already deleted", map[string]interface{}{
				"metalake": metalake, "tag": tag, "policy": policy,
			})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("removing policy from tag", associationLabel(metalake, tag, policy), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted tag-policy association", map[string]interface{}{
		"metalake": metalake, "tag": tag, "policy": policy,
	})
}

func (r *TagPolicyAssociationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	metalake, tag, policy, selectorType, value, err := parseTagPolicyAssociationID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tag"), tag)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("policy"), policy)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("selector_type"), selectorType)...)
	if selectorType == models.SelectorTypeTagValue {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("selector_value"), value)...)
	} else {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("selector_value"), types.StringNull())...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"),
		resourceutil.TagPolicyAssociationID(metalake, tag, policy, selectorType, value))...)
}

// checkServerVersion rejects a server older than Gravitino 2.0.0, which has
// neither the tag-policy endpoints nor tag-based policy selection. An unknown
// version stays permissive, matching client.AtLeast.
func (r *TagPolicyAssociationResource) checkServerVersion(ctx context.Context, diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_tag_policy_association resource"); err != nil {
		diags.AddError("Requires Gravitino >= 2.0.0", err.Error())
		return false
	}
	return true
}

// existingAssociation finds the policy on the tag. detailed is false when the
// server answered with a plain name list, in which case the selector is unknown
// and the caller keeps the one it already has.
func (r *TagPolicyAssociationResource) existingAssociation(ctx context.Context, metalake, tag, policy string) (models.PolicyAssociationSelector, bool, bool, error) {
	result, err := r.Client.ListPoliciesForTag(ctx, metalake, tag)
	if err != nil {
		return models.PolicyAssociationSelector{}, false, false, err
	}
	for _, association := range result.Associations {
		if association.Policy.Name == policy {
			return association.Selector, true, true, nil
		}
	}
	for _, name := range result.Names {
		if name == policy {
			return models.PolicyAssociationSelector{}, true, false, nil
		}
	}
	return models.PolicyAssociationSelector{}, false, false, nil
}

// optionalSelectorValue reads an optional selector value: null and unknown both
// mean "not set", which is what an ALL_VALUES selector sends.
func optionalSelectorValue(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

// validateSelector keeps the selector coherent before any request is sent.
func validateSelector(selectorType, value string) error {
	switch selectorType {
	case models.SelectorTypeAllValues:
		if value != "" {
			return fmt.Errorf("selector_value must be omitted when selector_type is %s", models.SelectorTypeAllValues)
		}
	case models.SelectorTypeTagValue:
		if value == "" {
			return fmt.Errorf("selector_value is required when selector_type is %s; it names the assignment value the policy applies to", models.SelectorTypeTagValue)
		}
	default:
		return fmt.Errorf("unknown selector_type %q; expected one of: %s",
			selectorType, strings.Join(models.PolicySelectorTypes, ", "))
	}
	return nil
}

// sameSelector compares the server's selector with the configured one. An
// ALL_VALUES selector carries no value, so only its type matters.
func sameSelector(existing models.PolicyAssociationSelector, selectorType, value string) bool {
	if existing.Type != selectorType {
		return false
	}
	if selectorType == models.SelectorTypeAllValues {
		return true
	}
	return existing.ValueString() == value
}

func describeSelector(selector models.PolicyAssociationSelector) string {
	if selector.HasValue() {
		return fmt.Sprintf("%s selector with value %q", selector.Type, selector.ValueString())
	}
	return selector.Type + " selector"
}

func associationLabel(metalake, tag, policy string) string {
	return fmt.Sprintf("%s (metalake %q, tag %q, policy %q)", policy, metalake, tag, policy)
}

// parseTagPolicyAssociationID parses metalake.tag.policy.selectorType, plus
// .selectorValue for a TAG_VALUE selector. The value may itself contain dots, so
// only the first four segments are split off.
func parseTagPolicyAssociationID(id string) (metalake, tag, policy, selectorType, selectorValue string, err error) {
	parts := strings.SplitN(id, ".", 5)
	if len(parts) < 4 {
		return "", "", "", "", "", fmt.Errorf(
			"expected format metalake.tag.policy.ALL_VALUES or metalake.tag.policy.TAG_VALUE.selector_value, got %q", id)
	}
	for _, part := range parts[:4] {
		if strings.TrimSpace(part) == "" {
			return "", "", "", "", "", fmt.Errorf(
				"expected format metalake.tag.policy.ALL_VALUES or metalake.tag.policy.TAG_VALUE.selector_value, got %q", id)
		}
	}

	metalake, tag, policy, selectorType = parts[0], parts[1], parts[2], parts[3]
	switch selectorType {
	case models.SelectorTypeAllValues:
		if len(parts) != 4 {
			return "", "", "", "", "", fmt.Errorf(
				"selector_type %s takes no selector_value, but import ID %q has one", models.SelectorTypeAllValues, id)
		}
	case models.SelectorTypeTagValue:
		if len(parts) != 5 || strings.TrimSpace(parts[4]) == "" {
			return "", "", "", "", "", fmt.Errorf(
				"selector_type %s requires a selector_value: expected metalake.tag.policy.TAG_VALUE.selector_value, got %q",
				models.SelectorTypeTagValue, id)
		}
		selectorValue = parts[4]
	default:
		return "", "", "", "", "", fmt.Errorf(
			"unknown selector type %q in import ID %q; expected one of: %s",
			selectorType, id, strings.Join(models.PolicySelectorTypes, ", "))
	}
	return metalake, tag, policy, selectorType, selectorValue, nil
}

func setTagPolicyAssociationState(model *TagPolicyAssociationResourceModel, metalake, tag, policy, selectorType, value string) {
	model.Metalake = types.StringValue(metalake)
	model.Tag = types.StringValue(tag)
	model.Policy = types.StringValue(policy)
	model.SelectorType = types.StringValue(selectorType)
	if selectorType == models.SelectorTypeAllValues {
		model.SelectorValue = types.StringNull()
	} else {
		model.SelectorValue = types.StringValue(value)
	}
	model.ID = types.StringValue(resourceutil.TagPolicyAssociationID(metalake, tag, policy, selectorType, value))
}
