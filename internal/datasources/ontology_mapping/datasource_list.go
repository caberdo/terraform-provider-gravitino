package ontology_mapping

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &OntologyMappingsDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologyMappingsDataSource{}

// OntologyMappingsDataSource lists ontology mappings either under a semantic
// model or by the ontology they reference.
type OntologyMappingsDataSource struct {
	providerbase.DataSource
}

// OntologyMappingSummaryTFSDK is one entry of the `mappings` list.
type OntologyMappingSummaryTFSDK struct {
	Catalog       types.String `tfsdk:"catalog"`
	Schema        types.String `tfsdk:"schema"`
	SemanticModel types.String `tfsdk:"semantic_model"`
	Name          types.String `tfsdk:"name"`
}

// OntologyMappingsDataSourceModel is the Terraform model of
// gravitino_ontology_mappings.
type OntologyMappingsDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	Ontology      types.String `tfsdk:"ontology"`
	Catalog       types.String `tfsdk:"catalog"`
	Schema        types.String `tfsdk:"schema"`
	SemanticModel types.String `tfsdk:"semantic_model"`
	Mappings      types.List   `tfsdk:"mappings"`
}

// NewOntologyMappingsDataSource returns the gravitino_ontology_mappings data
// source.
func NewOntologyMappingsDataSource() datasource.DataSource {
	return &OntologyMappingsDataSource{}
}

func (d *OntologyMappingsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology_mappings"
}

func (d *OntologyMappingsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Lists ontology mappings. Set `ontology` to list every mapping that references an " +
			"ontology (`GET /metalakes/{metalake}/ontologies/{ontology}/mappings`), or set `catalog`, `schema` " +
			"and `semantic_model` to list the mappings of one semantic model. Requires Gravitino >= 2.0.0.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"ontology": dsschema.StringAttribute{
				Optional: true,
				Description: "An ontology name. When set, the data source lists every mapping that references " +
					"it and ignores the semantic-model scope.",
			},
			"catalog": dsschema.StringAttribute{
				Optional:    true,
				Description: "The catalog of the semantic model whose mappings are listed.",
			},
			"schema": dsschema.StringAttribute{
				Optional:    true,
				Description: "The schema of the semantic model whose mappings are listed.",
			},
			"semantic_model": dsschema.StringAttribute{
				Optional:    true,
				Description: "The semantic model whose mappings are listed.",
			},
			"mappings": dsschema.ListNestedAttribute{
				Computed:    true,
				Description: "The visible mappings, in the order the server reports them.",
				NestedObject: dsschema.NestedAttributeObject{
					Attributes: map[string]dsschema.Attribute{
						"catalog": dsschema.StringAttribute{
							Computed:    true,
							Description: "The catalog that holds the mapped semantic model.",
						},
						"schema": dsschema.StringAttribute{
							Computed:    true,
							Description: "The schema that holds the mapped semantic model.",
						},
						"semantic_model": dsschema.StringAttribute{
							Computed:    true,
							Description: "The mapped semantic model.",
						},
						"name": dsschema.StringAttribute{
							Computed:    true,
							Description: "The mapping name.",
						},
					},
				},
			},
		},
	}
}

func (d *OntologyMappingsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologyMappingsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	metalake := config.Metalake.ValueString()
	var (
		result *models.IdentifiersResponse
		err    error
	)
	switch {
	case !config.Ontology.IsNull() && !config.Ontology.IsUnknown():
		result, err = d.Client.ListOntologyMappingsByOntology(ctx, metalake, config.Ontology.ValueString())
	case config.Catalog.IsNull() || config.Schema.IsNull() || config.SemanticModel.IsNull() ||
		config.Catalog.IsUnknown() || config.Schema.IsUnknown() || config.SemanticModel.IsUnknown():
		resp.Diagnostics.AddError("Mapping scope required",
			"Set `ontology` to list the mappings of an ontology, or set `catalog`, `schema` and `semantic_model` to list the mappings of a semantic model.")
		return
	default:
		result, err = d.Client.ListOntologyMappings(ctx, metalake, config.Catalog.ValueString(),
			config.Schema.ValueString(), config.SemanticModel.ValueString())
	}
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Mapping scope not found",
				"The ontology or semantic model this data source names is not visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing ontology mappings", metalake, err)...)
		return
	}

	items := mappingSummaries(result.Identifiers, &config)
	mappings, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: mappingSummaryAttrTypes()}, items)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Mappings = mappings

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func mappingSummaryAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"catalog":        types.StringType,
		"schema":         types.StringType,
		"semantic_model": types.StringType,
		"name":           types.StringType,
	}
}

// mappingSummaries derives the scope of every identifier from its namespace,
// falling back to the configured scope for a namespace the server leaves short.
func mappingSummaries(identifiers []models.NameIdentifier, config *OntologyMappingsDataSourceModel) []OntologyMappingSummaryTFSDK {
	items := make([]OntologyMappingSummaryTFSDK, 0, len(identifiers))
	for _, identifier := range identifiers {
		item := OntologyMappingSummaryTFSDK{
			Catalog:       config.Catalog,
			Schema:        config.Schema,
			SemanticModel: config.SemanticModel,
			Name:          types.StringValue(identifier.Name),
		}
		// The API documents the namespace as metalake, catalog, schema and
		// semantic model, in that order.
		if len(identifier.Namespace) >= 4 {
			item.Catalog = types.StringValue(identifier.Namespace[1])
			item.Schema = types.StringValue(identifier.Namespace[2])
			item.SemanticModel = types.StringValue(identifier.Namespace[3])
		}
		items = append(items, item)
	}
	return items
}
