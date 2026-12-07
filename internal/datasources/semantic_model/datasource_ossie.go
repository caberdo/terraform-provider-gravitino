package semantic_model

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SemanticModelOssieDataSource{}
var _ datasource.DataSourceWithConfigure = &SemanticModelOssieDataSource{}

// SemanticModelOssieDataSource exports a Semantic Model as a standalone Apache
// Ossie document.
type SemanticModelOssieDataSource struct {
	providerbase.DataSource
}

// NewOssieDataSource returns a new gravitino_semantic_model_ossie data source.
func NewOssieDataSource() datasource.DataSource {
	return &SemanticModelOssieDataSource{}
}

func (d *SemanticModelOssieDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model_ossie"
}

func (d *SemanticModelOssieDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Exports a Gravitino Semantic Model as a standalone Apache Ossie YAML or JSON document. " +
			"The document is returned byte for byte, so reusing it with `definition_ossie` round-trips without loss. " +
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
			"revision": schema.StringAttribute{
				Description: "The revision to export: a positive revision number or `latest` (the default).",
				Optional:    true,
				Computed:    true,
			},
			"format": schema.StringAttribute{
				Description: "The serialized document format: `yaml` (the default) or `json`. It selects the representation independently of the Accept header.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("yaml", "json"),
				},
			},
			"document": schema.StringAttribute{
				Description: "The exported Ossie document, exactly as the server serialized it.",
				Computed:    true,
			},
			"content_type": schema.StringAttribute{
				Description: "The Content-Type the server used for the document, for example `application/yaml`.",
				Computed:    true,
			},
		},
	}
}

func (d *SemanticModelOssieDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.SemanticModelOssieDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	revision := config.Revision.ValueString()
	if config.Revision.IsNull() || config.Revision.IsUnknown() || revision == "" {
		revision = "latest"
	}
	format := config.Format.ValueString()
	if config.Format.IsNull() || config.Format.IsUnknown() || format == "" {
		format = "yaml"
	}

	var (
		document    []byte
		contentType string
		err         error
	)
	if revision == "latest" {
		document, contentType, err = d.Client.ExportOssieSemanticModel(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(), config.Schema.ValueString(), config.Name.ValueString(), format)
	} else {
		document, contentType, err = d.Client.ExportOssieSemanticModelRevision(ctx, config.Metalake.ValueString(), config.Catalog.ValueString(), config.Schema.ValueString(), config.Name.ValueString(), revision, format)
	}
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("exporting Ossie semantic model", config.Name.ValueString(), err)...)
		return
	}

	config.Revision = types.StringValue(revision)
	config.Format = types.StringValue(format)
	config.Document = types.StringValue(string(document))
	config.ContentType = types.StringValue(contentType)

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
