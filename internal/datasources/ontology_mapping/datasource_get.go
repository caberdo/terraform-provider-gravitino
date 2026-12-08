package ontology_mapping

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

var _ datasource.DataSource = &OntologyMappingDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologyMappingDataSource{}

// OntologyMappingDataSource reads one ontology mapping.
type OntologyMappingDataSource struct {
	providerbase.DataSource
}

// OntologyMappingDataSourceModel is the Terraform model of
// gravitino_ontology_mapping.
type OntologyMappingDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	Catalog       types.String `tfsdk:"catalog"`
	Schema        types.String `tfsdk:"schema"`
	SemanticModel types.String `tfsdk:"semantic_model"`
	Name          types.String `tfsdk:"name"`
	Ontology      types.String `tfsdk:"ontology"`
	Comment       types.String `tfsdk:"comment"`
	Properties    types.Map    `tfsdk:"properties"`
	Definition    types.Object `tfsdk:"definition"`
	Audit         types.Object `tfsdk:"audit"`
}

// NewOntologyMappingDataSource returns the gravitino_ontology_mapping data
// source.
func NewOntologyMappingDataSource() datasource.DataSource {
	return &OntologyMappingDataSource{}
}

func (d *OntologyMappingDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology_mapping"
}

func (d *OntologyMappingDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Retrieves one ontology mapping by the semantic model it belongs to and its name. " +
			"Requires Gravitino >= 2.0.0, which introduced the ontologies API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"catalog": dsschema.StringAttribute{
				Required:    true,
				Description: "The catalog that holds the semantic model.",
			},
			"schema": dsschema.StringAttribute{
				Required:    true,
				Description: "The schema that holds the semantic model.",
			},
			"semantic_model": dsschema.StringAttribute{
				Required:    true,
				Description: "The semantic model the mapping belongs to.",
			},
			"name": dsschema.StringAttribute{
				Required:    true,
				Description: "The mapping name.",
			},
			"ontology": dsschema.StringAttribute{
				Computed:    true,
				Description: "The ontology the mapping references.",
			},
			"comment": dsschema.StringAttribute{
				Computed:    true,
				Description: "The mapping comment, or null.",
			},
			"properties": dsschema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Key-value properties of the mapping.",
			},
			"definition": computedMappingDefinitionAttribute("The mapping definition: concept_mappings and nonportable_extensions."),
			"audit": dsschema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
				Description:    "Audit information for the mapping.",
			},
		},
	}
}

func (d *OntologyMappingDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologyMappingDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.GetOntologyMapping(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(),
		config.Schema.ValueString(), config.SemanticModel.ValueString(), config.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Ontology mapping not found",
				"No mapping with this name is visible under the semantic model.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading ontology mapping", config.Name.ValueString(), err)...)
		return
	}

	setOntologyMappingDataSourceState(ctx, &config, &result.OntologyMapping, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func setOntologyMappingDataSourceState(ctx context.Context, model *OntologyMappingDataSourceModel, mapping *models.OntologyMapping, diags *diag.Diagnostics) {
	model.Name = types.StringValue(mapping.Name)
	model.Ontology = types.StringValue(mapping.Ontology)
	model.Comment = stringOrNull(mapping.Comment)
	model.Definition = models.OntologyMappingDefinitionToObject(ctx, &mapping.Definition, diags)

	if len(mapping.Properties) == 0 {
		model.Properties = types.MapNull(types.StringType)
	} else {
		properties, d := types.MapValueFrom(ctx, types.StringType, mapping.Properties)
		diags.Append(d...)
		model.Properties = properties
	}

	audit, d := models.AuditToObjectValue(ctx, mapping.Audit)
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
