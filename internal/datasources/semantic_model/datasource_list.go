package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SemanticModelsDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelsDataSource{}

// SemanticModelsDataSource lists the Semantic Models of a schema with their
// complete definitions.
type SemanticModelsDataSource struct {
	providerbase.DataSource
}

// NewListDataSource returns a new gravitino_semantic_models data source.
func NewListDataSource() datasource.DataSource {
	return &SemanticModelsDataSource{}
}

func (d *SemanticModelsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_models"
}

func (d *SemanticModelsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the Gravitino Semantic Models of a schema, reading each model's active revision. " +
			"Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"catalog": schema.StringAttribute{
				Description: "The relational catalog name.",
				Required:    true,
			},
			"schema": schema.StringAttribute{
				Description: "The schema name.",
				Required:    true,
			},
			"semantic_models": schema.ListNestedAttribute{
				Description: "The Semantic Models of the schema, in the order the server returns their identifiers.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The Semantic Model name.",
							Computed:    true,
						},
						"comment": schema.StringAttribute{
							Description: "The model comment.",
							Computed:    true,
						},
						"definition": schema.SingleNestedAttribute{
							Description: "The active revision's complete semantic definition.",
							Computed:    true,
							Attributes:  definitionAttributes(),
						},
						"properties": schema.MapAttribute{
							Description: "Gravitino-specific properties, including the Ossie version.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"revision": schema.Int64Attribute{
							Description: "The latest saved revision.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "Whether the latest revision is `DRAFT` or `PUBLISHED`.",
							Computed:    true,
						},
						"published_by": schema.StringAttribute{
							Description: "The publishing principal. Null for a draft.",
							Computed:    true,
						},
						"published_at": schema.StringAttribute{
							Description: "The publication time. Null for a draft.",
							Computed:    true,
						},
						"audit": schema.ObjectAttribute{
							Description:    "Audit information for the Semantic Model.",
							Computed:       true,
							AttributeTypes: models.AuditAttrTypes,
						},
					},
				},
			},
		},
	}
}

func (d *SemanticModelsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	metalake := config.Metalake.ValueString()
	catalog := config.Catalog.ValueString()
	schemaName := config.Schema.ValueString()

	listed, err := d.Client.ListSemanticModels(ctx, metalake, catalog, schemaName)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing semantic models", schemaName, err)...)
		return
	}

	items := make([]attr.Value, 0, len(listed.Identifiers))
	for _, identifier := range listed.Identifiers {
		read, err := d.Client.GetSemanticModel(ctx, metalake, catalog, schemaName, identifier.Name)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading semantic model", identifier.Name, err)...)
			return
		}
		items = append(items, semanticModelListEntry(ctx, read.SemanticModel, &resp.Diagnostics))
		if resp.Diagnostics.HasError() {
			return
		}
	}

	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: models.SemanticModelListEntryAttrTypes()}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.SemanticModels = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// semanticModelListEntry converts one model into the entry shape of the list
// data source.
func semanticModelListEntry(ctx context.Context, semanticModel models.SemanticModel, diags *diag.Diagnostics) attr.Value {
	entry := models.SemanticModelListEntryTFModel{
		Name:        types.StringValue(semanticModel.Name),
		Comment:     stringOrNull(semanticModel.Comment),
		Definition:  models.SemanticModelDefinitionToObject(ctx, semanticModel.Definition, diags),
		Properties:  stringMapValue(ctx, semanticModel.Properties, diags),
		Revision:    types.Int64Value(int64(semanticModel.Revision)),
		Status:      types.StringValue(semanticModel.Status),
		PublishedBy: stringOrNull(semanticModel.PublishedBy),
		PublishedAt: stringOrNull(semanticModel.PublishedAt),
		Audit:       auditValue(ctx, semanticModel.Audit, diags),
	}
	value, valueDiags := types.ObjectValueFrom(ctx, models.SemanticModelListEntryAttrTypes(), entry)
	diags.Append(valueDiags...)
	return value
}
