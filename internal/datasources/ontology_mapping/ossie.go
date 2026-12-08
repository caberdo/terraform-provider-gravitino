package ontology_mapping

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &OntologyMappingOssieDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologyMappingOssieDataSource{}

// OntologyMappingOssieDataSource exports one ontology mapping as a standalone
// Ossie document.
type OntologyMappingOssieDataSource struct {
	providerbase.DataSource
}

// OntologyMappingOssieDataSourceModel is the Terraform model of
// gravitino_ontology_mapping_ossie.
type OntologyMappingOssieDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	Catalog       types.String `tfsdk:"catalog"`
	Schema        types.String `tfsdk:"schema"`
	SemanticModel types.String `tfsdk:"semantic_model"`
	Mapping       types.String `tfsdk:"mapping"`
	Format        types.String `tfsdk:"format"`
	Document      types.String `tfsdk:"document"`
}

// NewOntologyMappingOssieDataSource returns the
// gravitino_ontology_mapping_ossie data source.
func NewOntologyMappingOssieDataSource() datasource.DataSource {
	return &OntologyMappingOssieDataSource{}
}

func (d *OntologyMappingOssieDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology_mapping_ossie"
}

func (d *OntologyMappingOssieDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Exports an ontology mapping as a standalone Apache Ossie document. The document is " +
			"returned verbatim, so it can be written to disk and imported again without re-encoding loss. " +
			"Requires Gravitino >= 2.0.0.",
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
			"mapping": dsschema.StringAttribute{
				Required:    true,
				Description: "The mapping name.",
			},
			"format": dsschema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The document format: `yaml` or `json`. Defaults to `yaml`.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.OssieFormats...),
				},
			},
			"document": dsschema.StringAttribute{
				Computed:    true,
				Description: "The standalone Ossie document, exactly as the server returned it.",
			},
		},
	}
}

func (d *OntologyMappingOssieDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologyMappingOssieDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	format := config.Format.ValueString()
	if config.Format.IsNull() || config.Format.IsUnknown() {
		format = models.OssieFormatYAML
	}

	document, err := d.Client.ExportOntologyMapping(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(),
		config.Schema.ValueString(), config.SemanticModel.ValueString(), config.Mapping.ValueString(), format)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Ontology mapping not found",
				"No mapping with this name is visible under the semantic model.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("exporting ontology mapping", config.Mapping.ValueString(), err)...)
		return
	}

	config.Format = types.StringValue(format)
	config.Document = types.StringValue(document)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
