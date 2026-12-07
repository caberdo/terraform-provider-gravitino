package term

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &TermHierarchyDataSource{}
var _ datasource.DataSourceWithConfigure = &TermHierarchyDataSource{}

// TermHierarchyDataSource reads the broader ancestors or narrower descendants
// of a glossary term.
type TermHierarchyDataSource struct {
	providerbase.DataSource
}

// TermHierarchyDataSourceModel is the Terraform model of
// gravitino_term_hierarchy.
type TermHierarchyDataSourceModel struct {
	Metalake  types.String `tfsdk:"metalake"`
	Term      types.String `tfsdk:"term"`
	Direction types.String `tfsdk:"direction"`
	Status    types.String `tfsdk:"status"`
	Terms     types.List   `tfsdk:"terms"`
}

// NewHierarchyDataSource returns the gravitino_term_hierarchy data source.
func NewHierarchyDataSource() datasource.DataSource {
	return &TermHierarchyDataSource{}
}

func (d *TermHierarchyDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_term_hierarchy"
}

func (d *TermHierarchyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Returns the reachable broader ancestors or narrower descendants of a glossary term, " +
			"excluding the term itself. Requires Gravitino >= 2.0.0, which introduced the terms API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"term": dsschema.StringAttribute{
				Required:    true,
				Description: "The root term name. A term name is one path segment and may contain dots.",
			},
			"direction": dsschema.StringAttribute{
				Optional:    true,
				Description: "The traversal direction: BROADER for ancestors or NARROWER for descendants. Defaults to NARROWER.",
				Validators: []validator.String{
					stringvalidator.OneOf("BROADER", "NARROWER"),
				},
			},
			"status": dsschema.StringAttribute{
				Optional:    true,
				Description: "Apply this status to roots and nested terms: DRAFT, APPROVED or DEPRECATED.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.TermStatuses...),
				},
			},
			"terms": termsListAttribute("The reachable terms, excluding the root. The server returns each term once."),
		},
	}
}

func (d *TermHierarchyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TermHierarchyDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.GetTermHierarchy(ctx,
		config.Metalake.ValueString(),
		config.Term.ValueString(),
		knownStringValue(config.Direction),
		knownStringValue(config.Status),
	)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Glossary term not found",
				"No term with this name is visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading term hierarchy", config.Term.ValueString(), err)...)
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
