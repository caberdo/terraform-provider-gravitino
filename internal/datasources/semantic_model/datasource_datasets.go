package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SemanticModelDatasetsDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelDatasetsDataSource{}

// SemanticModelDatasetsDataSource lists the datasets that reference one
// governed table or view.
type SemanticModelDatasetsDataSource struct {
	providerbase.DataSource
}

// NewDatasetsDataSource returns a new gravitino_semantic_model_datasets data
// source.
func NewDatasetsDataSource() datasource.DataSource {
	return &SemanticModelDatasetsDataSource{}
}

func (d *SemanticModelDatasetsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model_datasets"
}

func (d *SemanticModelDatasetsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the Gravitino Semantic Model datasets that reference a governed table or view anywhere in " +
			"the metalake, including models in other catalogs and schemas. Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"object_type": schema.StringAttribute{
				Description: "The source metadata object type: `table` or `view`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("table", "view"),
				},
			},
			"object_full_name": schema.StringAttribute{
				Description: "The source full name in catalog.schema.name form. Literal dots inside a name component cannot be represented reliably by this route.",
				Required:    true,
			},
			"datasets": schema.ListNestedAttribute{
				Description: "One identifier per matching dataset, sorted by namespace and then dataset name. Namespace is [metalake, catalog, schema, semanticModel].",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"namespace": schema.ListAttribute{
							Description: "The full namespace [metalake, catalog, schema, semanticModel].",
							Computed:    true,
							ElementType: types.StringType,
						},
						"name": schema.StringAttribute{
							Description: "The exact, case-sensitive dataset name.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *SemanticModelDatasetsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelDatasetsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	listed, err := d.Client.ListSemanticModelDatasets(ctx, config.Metalake.ValueString(), config.ObjectType.ValueString(), config.ObjectFullName.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing semantic model datasets", config.ObjectFullName.ValueString(), err)...)
		return
	}

	items := make([]attr.Value, 0, len(listed.Identifiers))
	for _, identifier := range listed.Identifiers {
		items = append(items, models.SemanticModelIdentifierToTFSDK(ctx, identifier, &resp.Diagnostics))
		if resp.Diagnostics.HasError() {
			return
		}
	}

	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: models.SemanticModelIdentifierAttrTypes()}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.Datasets = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
