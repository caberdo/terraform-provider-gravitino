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

var _ datasource.DataSource = &SemanticModelMetricsDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelMetricsDataSource{}

// SemanticModelMetricsDataSource lists the metrics of the published Semantic
// Models in a schema.
type SemanticModelMetricsDataSource struct {
	providerbase.DataSource
}

// NewMetricsDataSource returns a new gravitino_semantic_model_metrics data
// source.
func NewMetricsDataSource() datasource.DataSource {
	return &SemanticModelMetricsDataSource{}
}

func (d *SemanticModelMetricsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model_metrics"
}

func (d *SemanticModelMetricsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the metrics of the published Gravitino Semantic Models in a schema, either as identifiers " +
			"or as complete definitions. Requires Gravitino >= 2.0.0.",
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
			"details": schema.BoolAttribute{
				Description: "When true, return complete metric definitions in `metrics`; when false (the default), return identifiers in `identifiers`.",
				Optional:    true,
				Computed:    true,
			},
			"identifiers": schema.ListNestedAttribute{
				Description: "The metric identifiers when `details` is false, each with namespace [metalake, catalog, schema, semanticModel]. Null when `details` is true.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"namespace": schema.ListAttribute{
							Description: "The full namespace [metalake, catalog, schema, semanticModel].",
							Computed:    true,
							ElementType: types.StringType,
						},
						"name": schema.StringAttribute{
							Description: "The case-sensitive metric name.",
							Computed:    true,
						},
					},
				},
			},
			"metrics": schema.ListNestedAttribute{
				Description: "The complete metric definitions when `details` is true, each with its namespace. Null when `details` is false.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"namespace": schema.ListAttribute{
							Description: "The full namespace [metalake, catalog, schema, semanticModel].",
							Computed:    true,
							ElementType: types.StringType,
						},
						"metric": schema.SingleNestedAttribute{
							Description: "The metric definition.",
							Computed:    true,
							Attributes:  metricAttributes(),
						},
					},
				},
			},
		},
	}
}

func (d *SemanticModelMetricsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelMetricsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	details := !config.Details.IsNull() && !config.Details.IsUnknown() && config.Details.ValueBool()
	listed, err := d.Client.ListSemanticModelMetrics(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(), config.Schema.ValueString(), details)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing semantic model metrics", config.Schema.ValueString(), err)...)
		return
	}

	config.Details = types.BoolValue(details)
	config.Identifiers = types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelIdentifierAttrTypes()})
	config.Metrics = types.ListNull(types.ObjectType{AttrTypes: metricInfoAttrTypes()})

	if details {
		items := make([]attr.Value, 0, len(listed.Metrics))
		for _, metric := range listed.Metrics {
			entry := models.SemanticModelMetricInfoTFModel{
				Namespace: semanticModelStringsToList(metric.Namespace),
				Metric:    models.SemanticModelMetricToTFSDK(ctx, metric.Metric, &resp.Diagnostics),
			}
			value, valueDiags := types.ObjectValueFrom(ctx, metricInfoAttrTypes(), entry)
			resp.Diagnostics.Append(valueDiags...)
			if resp.Diagnostics.HasError() {
				return
			}
			items = append(items, value)
		}
		list, listDiags := types.ListValue(types.ObjectType{AttrTypes: metricInfoAttrTypes()}, items)
		resp.Diagnostics.Append(listDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		config.Metrics = list
	} else {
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
		config.Identifiers = list
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// metricInfoAttrTypes returns the attribute types of one metric-with-namespace
// entry.
func metricInfoAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"namespace": types.ListType{ElemType: types.StringType},
		"metric":    types.ObjectType{AttrTypes: models.SemanticModelMetricAttrTypes()},
	}
}

// semanticModelStringsToList converts a string slice into a framework list.
func semanticModelStringsToList(values []string) types.List {
	if values == nil {
		return types.ListNull(types.StringType)
	}
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}
