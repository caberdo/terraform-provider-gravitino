package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SemanticModelDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelDataSource{}

// SemanticModelDataSource reads one Semantic Model, including its complete
// nested definition.
type SemanticModelDataSource struct {
	providerbase.DataSource
}

// NewDataSource returns a new gravitino_semantic_model data source.
func NewDataSource() datasource.DataSource {
	return &SemanticModelDataSource{}
}

func (d *SemanticModelDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model"
}

func (d *SemanticModelDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves one Gravitino Semantic Model with its datasets, fields, relationships and metrics. " +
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
			"name": schema.StringAttribute{
				Description: "The Semantic Model name.",
				Required:    true,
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
	}
}

func (d *SemanticModelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	read, err := d.Client.GetSemanticModel(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(), config.Schema.ValueString(), config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading semantic model", config.Name.ValueString(), err)...)
		return
	}

	semanticModel := read.SemanticModel
	config.Name = types.StringValue(semanticModel.Name)
	config.Comment = stringOrNull(semanticModel.Comment)
	config.Definition = models.SemanticModelDefinitionToObject(ctx, semanticModel.Definition, &resp.Diagnostics)
	config.Properties = stringMapValue(ctx, semanticModel.Properties, &resp.Diagnostics)
	config.Revision = types.Int64Value(int64(semanticModel.Revision))
	config.Status = types.StringValue(semanticModel.Status)
	config.PublishedBy = stringOrNull(semanticModel.PublishedBy)
	config.PublishedAt = stringOrNull(semanticModel.PublishedAt)
	config.Audit = auditValue(ctx, semanticModel.Audit, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
