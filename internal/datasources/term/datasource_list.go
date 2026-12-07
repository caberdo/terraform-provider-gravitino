package term

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &TermsDataSource{}
var _ datasource.DataSourceWithConfigure = &TermsDataSource{}

// TermsDataSource lists the glossary terms of a metalake.
type TermsDataSource struct {
	providerbase.DataSource
}

// TermsDataSourceModel is the Terraform model of gravitino_terms.
type TermsDataSourceModel struct {
	Metalake     types.String `tfsdk:"metalake"`
	Domain       types.String `tfsdk:"domain"`
	NameContains types.String `tfsdk:"name_contains"`
	Status       types.String `tfsdk:"status"`
	Match        types.Set    `tfsdk:"match"`
	Terms        types.List   `tfsdk:"terms"`
}

// NewTermsDataSource returns the gravitino_terms data source.
func NewTermsDataSource() datasource.DataSource {
	return &TermsDataSource{}
}

func (d *TermsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_terms"
}

func (d *TermsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Lists the glossary terms of a metalake with their definitions and visible relations. " +
			"Requires Gravitino >= 2.0.0, which introduced the terms API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"domain": dsschema.StringAttribute{
				Optional:    true,
				Description: "Include the terms of this domain and its visible subdomains. Must be non-blank when set.",
			},
			"name_contains": dsschema.StringAttribute{
				Optional:    true,
				Description: "Only include terms whose name contains this literal, case-insensitive, substring. Must be non-blank when set.",
			},
			"status": dsschema.StringAttribute{
				Optional:    true,
				Description: "Only include terms with this status: DRAFT, APPROVED or DEPRECATED.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.TermStatuses...),
				},
			},
			"match": dsschema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Words or phrases to match against term names and synonyms. A term matches when any supplied word " +
					"equals its name or a synonym after trimming, collapsing whitespace and ignoring case.",
				Validators: []validator.Set{
					setvalidator.SizeAtMost(20),
				},
			},
			"terms": termsListAttribute("The matching terms, newest server order."),
		},
	}
}

func (d *TermsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TermsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.ListTerms(ctx, config.Metalake.ValueString(), client.TermListOptions{
		Details:      true,
		Domain:       knownStringValue(config.Domain),
		NameContains: knownStringValue(config.NameContains),
		Status:       knownStringValue(config.Status),
		Match:        tfutil.SetToStrings(config.Match),
	})
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing terms", config.Metalake.ValueString(), err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Terms))
	for i := range result.Terms {
		item, itemDiags := termItemObject(ctx, &result.Terms[i])
		resp.Diagnostics.Append(itemDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, item)
	}

	config.Terms = types.ListValueMust(types.ObjectType{AttrTypes: TermItemAttrTypes}, items)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func knownStringValue(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}
