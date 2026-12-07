package policy

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &PolicyTagsDataSource{}
var _ datasource.DataSourceWithConfigure = &PolicyTagsDataSource{}

// PolicyTagsDataSource lists the tags that select a policy, together with the
// selector of each association. It is the policy-side view of the
// gravitino_tag_policy_association resource; gravitino_tag_policies is the
// tag-side view.
type PolicyTagsDataSource struct {
	providerbase.DataSource
}

func NewPolicyTagsDataSource() datasource.DataSource {
	return &PolicyTagsDataSource{}
}

type PolicyTagsDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Policy   types.String `tfsdk:"policy"`
	Tags     types.List   `tfsdk:"tags"`
}

type policyTagItemModel struct {
	Tag           types.String `tfsdk:"tag"`
	SelectorType  types.String `tfsdk:"selector_type"`
	SelectorValue types.String `tfsdk:"selector_value"`
}

// PolicyTagItemAttrTypes is the object type of one entry of the tags list.
var PolicyTagItemAttrTypes = map[string]attr.Type{
	"tag":            types.StringType,
	"selector_type":  types.StringType,
	"selector_value": types.StringType,
}

func (d *PolicyTagsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_policy_tags"
}

func (d *PolicyTagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the tags that select a policy, with the selector of each association. " +
			"Requires Gravitino >= 2.0.0; on an older server the listing is rejected with an explicit diagnostic. " +
			"Use the gravitino_tag_policies data source for the tag-side view.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Requires Gravitino >= 2.0.0.",
			},
			"policy": schema.StringAttribute{
				Required:    true,
				Description: "The policy name. Requires Gravitino >= 2.0.0.",
			},
			"tags": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The tags that select the policy. Requires Gravitino >= 2.0.0.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"tag": schema.StringAttribute{
							Computed:    true,
							Description: "The tag name.",
						},
						"selector_type": schema.StringAttribute{
							Computed: true,
							Description: "How the policy selects the tag's assignments: ALL_VALUES or TAG_VALUE. " +
								"Null when the server answers with a plain name list and does not report selectors.",
						},
						"selector_value": schema.StringAttribute{
							Computed:    true,
							Description: "The assignment value a TAG_VALUE selector matches; null for an ALL_VALUES selector.",
						},
					},
				},
			},
		},
	}
}

func (d *PolicyTagsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config PolicyTagsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := config.Metalake.ValueString()
	policy := config.Policy.ValueString()

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_policy_tags data source"); err != nil {
		resp.Diagnostics.AddError("Requires Gravitino >= 2.0.0", err.Error())
		return
	}

	result, err := d.Client.ListTagsForPolicy(ctx, metalake, policy)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Policy not found",
				fmt.Sprintf("No policy %q exists in metalake %q; cannot list the tags that select it.", policy, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing tags of", policy, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Associations))
	for _, association := range result.Associations {
		items = append(items, policyTagItem(ctx, association.Tag.Name, association.Selector, &resp.Diagnostics))
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if len(result.Associations) == 0 {
		for _, name := range result.Names {
			items = append(items, policyTagItem(ctx, name, models.PolicyAssociationSelector{}, &resp.Diagnostics))
			if resp.Diagnostics.HasError() {
				return
			}
		}
	}

	tags, listDiags := types.ListValue(types.ObjectType{AttrTypes: PolicyTagItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Tags = tags

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// policyTagItem maps one association onto the tags list. A selector the server
// did not report (a plain name list) leaves selector_type and selector_value
// null.
func policyTagItem(ctx context.Context, tag string, selector models.PolicyAssociationSelector, diags *diag.Diagnostics) attr.Value {
	item := policyTagItemModel{
		Tag:           types.StringValue(tag),
		SelectorType:  types.StringNull(),
		SelectorValue: types.StringNull(),
	}
	if selector.Type != "" {
		item.SelectorType = types.StringValue(selector.Type)
		if selector.HasValue() {
			item.SelectorValue = types.StringValue(selector.ValueString())
		}
	}

	object, objectDiags := types.ObjectValueFrom(ctx, PolicyTagItemAttrTypes, item)
	diags.Append(objectDiags...)
	return object
}
