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

var _ datasource.DataSource = &TermBindingsDataSource{}
var _ datasource.DataSourceWithConfigure = &TermBindingsDataSource{}

// TermBindingsDataSource lists the object and metric bindings of a glossary
// term.
type TermBindingsDataSource struct {
	providerbase.DataSource
}

// TermBindingsDataSourceModel is the Terraform model of
// gravitino_term_bindings.
type TermBindingsDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Term     types.String `tfsdk:"term"`
	Kind     types.String `tfsdk:"kind"`
	Types    types.Set    `tfsdk:"types"`
	Status   types.String `tfsdk:"status"`
	Bindings types.List   `tfsdk:"bindings"`
}

// NewBindingsDataSource returns the gravitino_term_bindings data source.
func NewBindingsDataSource() datasource.DataSource {
	return &TermBindingsDataSource{}
}

func (d *TermBindingsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_term_bindings"
}

func (d *TermBindingsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Lists the metadata-object and semantic-model metric bindings of a glossary term. " +
			"Bindings are read-only in this provider; write them through the object term endpoints in Gravitino. " +
			"Requires Gravitino >= 2.0.0, which introduced the terms API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"term": dsschema.StringAttribute{
				Required:    true,
				Description: "The term name. A term name is one path segment and may contain dots.",
			},
			"kind": dsschema.StringAttribute{
				Optional:    true,
				Description: "Restrict the binding kind: IMPLEMENTED_BY or USED_BY.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.TermBindingKinds...),
				},
			},
			"types": dsschema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Restrict the metadata object types. Use SEMANTIC_MODEL to select metric bindings.",
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(
						stringvalidator.OneOf(models.TermBindingObjectTypes...),
					),
				},
			},
			"status": dsschema.StringAttribute{
				Optional:    true,
				Description: "Restrict term visibility to this status: DRAFT, APPROVED or DEPRECATED.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.TermStatuses...),
				},
			},
			"bindings": computedBindings("The visible bindings of the term."),
		},
	}
}

func (d *TermBindingsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TermBindingsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.ListTermBindings(ctx,
		config.Metalake.ValueString(),
		config.Term.ValueString(),
		knownStringValue(config.Kind),
		tfutil.SetToStrings(config.Types),
		knownStringValue(config.Status),
	)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Glossary term not found",
				"No term with this name is visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing term bindings", config.Term.ValueString(), err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Bindings))
	for i := range result.Bindings {
		item, itemDiags := bindingItemObject(ctx, &result.Bindings[i])
		resp.Diagnostics.Append(itemDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, item)
	}

	config.Bindings = types.ListValueMust(types.ObjectType{AttrTypes: BindingItemAttrTypes}, items)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
