package ontology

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

var _ datasource.DataSource = &OntologyOssieDataSource{}
var _ datasource.DataSourceWithConfigure = &OntologyOssieDataSource{}

// OntologyOssieDataSource exports one ontology as a standalone Ossie document.
type OntologyOssieDataSource struct {
	providerbase.DataSource
}

// OntologyOssieDataSourceModel is the Terraform model of
// gravitino_ontology_ossie.
type OntologyOssieDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Ontology types.String `tfsdk:"ontology"`
	Format   types.String `tfsdk:"format"`
	Document types.String `tfsdk:"document"`
}

// NewOntologyOssieDataSource returns the gravitino_ontology_ossie data source.
func NewOntologyOssieDataSource() datasource.DataSource {
	return &OntologyOssieDataSource{}
}

func (d *OntologyOssieDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology_ossie"
}

func (d *OntologyOssieDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Exports an ontology as a standalone Apache Ossie document. The document is returned " +
			"verbatim, so it can be written to disk and imported again without re-encoding loss. Requires " +
			"Gravitino >= 2.0.0.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"ontology": dsschema.StringAttribute{
				Required:    true,
				Description: "The ontology name.",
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

func (d *OntologyOssieDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OntologyOssieDataSourceModel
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

	document, err := d.Client.ExportOntology(ctx, config.Metalake.ValueString(), config.Ontology.ValueString(), format)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Ontology not found",
				"No ontology with this name is visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("exporting ontology", config.Ontology.ValueString(), err)...)
		return
	}

	config.Format = types.StringValue(format)
	config.Document = types.StringValue(document)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
