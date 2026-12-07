package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SemanticModelRevisionsDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelRevisionsDataSource{}

// SemanticModelRevisionsDataSource lists the retained revisions of a Semantic
// Model.
type SemanticModelRevisionsDataSource struct {
	providerbase.DataSource
}

// NewRevisionsDataSource returns a new gravitino_semantic_model_revisions data
// source.
func NewRevisionsDataSource() datasource.DataSource {
	return &SemanticModelRevisionsDataSource{}
}

func (d *SemanticModelRevisionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model_revisions"
}

func (d *SemanticModelRevisionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the retained revisions of a Gravitino Semantic Model, newest first. " +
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
			"revisions": schema.ListNestedAttribute{
				Description: "The retained revision summaries, newest first.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"revision": schema.Int64Attribute{
							Description: "The saved revision number.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "Whether the revision is `DRAFT` or `PUBLISHED`.",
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
							Description:    "Audit information for the revision.",
							Computed:       true,
							AttributeTypes: models.AuditAttrTypes,
						},
					},
				},
			},
		},
	}
}

func (d *SemanticModelRevisionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelRevisionsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	listed, err := d.Client.ListSemanticModelRevisions(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(), config.Schema.ValueString(), config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing semantic model revisions", config.Name.ValueString(), err)...)
		return
	}

	items := make([]attr.Value, 0, len(listed.Revisions))
	for _, revision := range listed.Revisions {
		items = append(items, models.SemanticModelRevisionToTFSDK(ctx, revision, &resp.Diagnostics))
		if resp.Diagnostics.HasError() {
			return
		}
	}

	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: models.SemanticModelRevisionAttrTypes()}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.Revisions = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
