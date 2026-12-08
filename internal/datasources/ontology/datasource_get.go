package ontology

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &OntologyDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologyDataSource{}

// OntologyDataSource reads one ontology.
type OntologyDataSource struct {
	providerbase.DataSource
}

// OntologyDataSourceModel is the Terraform model of gravitino_ontology.
type OntologyDataSourceModel struct {
	Metalake   types.String `tfsdk:"metalake"`
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Definition types.Object `tfsdk:"definition"`
	Audit      types.Object `tfsdk:"audit"`
}

// NewOntologyDataSource returns the gravitino_ontology data source.
func NewOntologyDataSource() datasource.DataSource {
	return &OntologyDataSource{}
}

func (d *OntologyDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology"
}

func (d *OntologyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Retrieves one ontology by name. Requires Gravitino >= 2.0.0, which introduced the " +
			"ontologies API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"name": dsschema.StringAttribute{
				Required:    true,
				Description: "The ontology name.",
			},
			"comment": dsschema.StringAttribute{
				Computed:    true,
				Description: "The ontology comment, or null.",
			},
			"properties": dsschema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Key-value properties of the ontology.",
			},
			"definition": computedDefinitionAttribute("The ontology definition: ai_context, prefixes, requires, annotations and the ontology concepts."),
			"audit": dsschema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
				Description:    "Audit information for the ontology.",
			},
		},
	}
}

func (d *OntologyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologyDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.GetOntology(ctx, config.Metalake.ValueString(), config.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Ontology not found",
				"No ontology with this name is visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading ontology", config.Name.ValueString(), err)...)
		return
	}

	setOntologyDataSourceState(ctx, &config, &result.Ontology, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func setOntologyDataSourceState(ctx context.Context, model *OntologyDataSourceModel, ontology *models.Ontology, diags *diag.Diagnostics) {
	model.Name = types.StringValue(ontology.Name)
	model.Comment = stringOrNull(ontology.Comment)
	model.Definition = models.OntologyDefinitionToObject(ctx, &ontology.Definition, diags)

	properties, d := types.MapValueFrom(ctx, types.StringType, ontology.Properties)
	diags.Append(d...)
	if len(ontology.Properties) == 0 {
		model.Properties = types.MapNull(types.StringType)
	} else {
		model.Properties = properties
	}

	audit, d := models.AuditToObjectValue(ctx, ontology.Audit)
	diags.Append(d...)
	model.Audit = audit
}

// stringOrNull resolves a nullable server string to a known Terraform value.
func stringOrNull(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}
