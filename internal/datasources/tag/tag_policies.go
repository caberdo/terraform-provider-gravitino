package tag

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

var _ datasource.DataSource = &TagPoliciesDataSource{}
var _ datasource.DataSourceWithConfigure = &TagPoliciesDataSource{}

// TagPoliciesDataSource lists the policies a tag selects, together with the
// selector of each association. It is the tag-side view of the
// gravitino_tag_policy_association resource; gravitino_policy_tags is the
// policy-side view.
type TagPoliciesDataSource struct {
	providerbase.DataSource
}

func NewTagPoliciesDataSource() datasource.DataSource {
	return &TagPoliciesDataSource{}
}

type TagPoliciesDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Tag      types.String `tfsdk:"tag"`
	Policies types.List   `tfsdk:"policies"`
}

type tagPolicyItemModel struct {
	Policy        types.String `tfsdk:"policy"`
	SelectorType  types.String `tfsdk:"selector_type"`
	SelectorValue types.String `tfsdk:"selector_value"`
}

// TagPolicyItemAttrTypes is the object type of one entry of the policies list.
var TagPolicyItemAttrTypes = map[string]attr.Type{
	"policy":         types.StringType,
	"selector_type":  types.StringType,
	"selector_value": types.StringType,
}

func (d *TagPoliciesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_tag_policies"
}

func (d *TagPoliciesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the policies a tag selects, with the selector of each association. " +
			"Requires Gravitino >= 2.0.0; on an older server the listing is rejected with an explicit diagnostic. " +
			"Use the gravitino_policy_tags data source for the policy-side view.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Requires Gravitino >= 2.0.0.",
			},
			"tag": schema.StringAttribute{
				Required:    true,
				Description: "The tag name. Requires Gravitino >= 2.0.0.",
			},
			"policies": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The policies the tag selects. Requires Gravitino >= 2.0.0.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"policy": schema.StringAttribute{
							Computed:    true,
							Description: "The policy name.",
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

func (d *TagPoliciesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TagPoliciesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := config.Metalake.ValueString()
	tag := config.Tag.ValueString()

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_tag_policies data source"); err != nil {
		resp.Diagnostics.AddError("Requires Gravitino >= 2.0.0", err.Error())
		return
	}

	result, err := d.Client.ListPoliciesForTag(ctx, metalake, tag)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Tag not found",
				fmt.Sprintf("No tag %q exists in metalake %q; cannot list the policies it selects.", tag, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing policies of", tag, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Associations))
	for _, association := range result.Associations {
		items = append(items, tagPolicyItem(ctx, association.Policy.Name, association.Selector, &resp.Diagnostics))
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if len(result.Associations) == 0 {
		// A server that ignores details=true answers with names only; the
		// selector is then unknown. Reporting the names is still better than
		// claiming the tag selects no policies.
		for _, name := range result.Names {
			items = append(items, tagPolicyItem(ctx, name, models.PolicyAssociationSelector{}, &resp.Diagnostics))
			if resp.Diagnostics.HasError() {
				return
			}
		}
	}

	policies, listDiags := types.ListValue(types.ObjectType{AttrTypes: TagPolicyItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Policies = policies

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// tagPolicyItem maps one association onto the policies list. A selector the
// server did not report (a plain name list) leaves selector_type and
// selector_value null.
func tagPolicyItem(ctx context.Context, policy string, selector models.PolicyAssociationSelector, diags *diag.Diagnostics) attr.Value {
	item := tagPolicyItemModel{
		Policy:        types.StringValue(policy),
		SelectorType:  types.StringNull(),
		SelectorValue: types.StringNull(),
	}
	if selector.Type != "" {
		item.SelectorType = types.StringValue(selector.Type)
		if selector.HasValue() {
			item.SelectorValue = types.StringValue(selector.ValueString())
		}
	}

	object, objectDiags := types.ObjectValueFrom(ctx, TagPolicyItemAttrTypes, item)
	diags.Append(objectDiags...)
	return object
}
