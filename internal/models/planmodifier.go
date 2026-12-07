package models

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PolicyTypeRequiresReplacePlanModifier forces a replacement when the
// canonical policy type changes. Policies have no update request that changes
// their type, but the configured spelling may differ from the canonical
// lower-case form the API returns: known values are matched case-insensitively,
// so a case-only change must not replace a policy.
type PolicyTypeRequiresReplacePlanModifier struct{}

// PolicyTypeRequiresReplace returns the plan modifier for the policy_type
// attribute.
func PolicyTypeRequiresReplace() planmodifier.String {
	return PolicyTypeRequiresReplacePlanModifier{}
}

// Description describes the plan modifier.
func (m PolicyTypeRequiresReplacePlanModifier) Description(_ context.Context) string {
	return "Replaces the policy only when its canonical policy type changes."
}

// MarkdownDescription describes the plan modifier in Markdown.
func (m PolicyTypeRequiresReplacePlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

// PlanModifyString implements planmodifier.String.
func (m PolicyTypeRequiresReplacePlanModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.PlanValue.IsNull() || req.PlanValue.IsUnknown() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	if CanonicalPolicyType(req.PlanValue.ValueString()) != CanonicalPolicyType(req.StateValue.ValueString()) {
		resp.RequiresReplace = true
	}
}

// CompoundIDPlanModifier keeps the computed compound id of a resource in state
// while all of its components are unchanged, and marks the id unknown when a
// component changes so the id can be recomputed during apply.
//
// It replaces stringplanmodifier.UseStateForUnknown for compound ids: because
// Gravitino supports renaming in place, a UseStateForUnknown modifier would
// keep the old id in the plan while apply writes the new one, which Terraform
// reports as "Provider produced inconsistent result after apply".
type CompoundIDPlanModifier struct {
	// Components are the top level attributes the id is built from.
	Components []string
}

// CompoundID returns a plan modifier for a compound id built from the given
// top level attributes.
func CompoundID(components ...string) planmodifier.String {
	return CompoundIDPlanModifier{Components: components}
}

// Description describes the plan modifier.
func (m CompoundIDPlanModifier) Description(_ context.Context) string {
	return "Keeps the compound id while its components are unchanged and marks it unknown when a component changes."
}

// MarkdownDescription describes the plan modifier in Markdown.
func (m CompoundIDPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

// PlanModifyString implements planmodifier.String.
func (m CompoundIDPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() {
		resp.PlanValue = types.StringUnknown()
		return
	}

	for _, component := range m.Components {
		var stateValue, planValue types.String
		if req.State.GetAttribute(ctx, path.Root(component), &stateValue).HasError() ||
			req.Plan.GetAttribute(ctx, path.Root(component), &planValue).HasError() {
			resp.PlanValue = types.StringUnknown()
			return
		}
		if !stateValue.Equal(planValue) {
			resp.PlanValue = types.StringUnknown()
			return
		}
	}

	resp.PlanValue = req.StateValue
}
