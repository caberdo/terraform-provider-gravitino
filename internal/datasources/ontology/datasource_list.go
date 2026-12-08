package ontology

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &OntologiesDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologiesDataSource{}

// OntologiesDataSource lists the ontologies of a metalake.
type OntologiesDataSource struct {
	providerbase.DataSource
}

// OntologiesDataSourceModel is the Terraform model of gravitino_ontologies.
type OntologiesDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Names    types.List   `tfsdk:"names"`
}

// NewOntologiesDataSource returns the gravitino_ontologies data source.
func NewOntologiesDataSource() datasource.DataSource {
	return &OntologiesDataSource{}
}

func (d *OntologiesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontologies"
}

func (d *OntologiesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Lists the visible ontology names of a metalake. Requires Gravitino >= 2.0.0, which " +
			"introduced the ontologies API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"names": dsschema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The visible ontology names, in the order the server reports them.",
			},
		},
	}
}

func (d *OntologiesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologiesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.ListOntologies(ctx, config.Metalake.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Metalake not found",
				"No metalake with this name is visible.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing ontologies", config.Metalake.ValueString(), err)...)
		return
	}

	names, diags := types.ListValueFrom(ctx, types.StringType, result.Names)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Names = names

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
