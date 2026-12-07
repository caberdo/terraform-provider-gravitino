package kb_article

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &KbArticleTermsDataSource{}
var _ datasource.DataSourceWithConfigure = &KbArticleTermsDataSource{}

var _ datasource.DataSource = &KbArticleObjectsDataSource{}
var _ datasource.DataSourceWithConfigure = &KbArticleObjectsDataSource{}

// KbArticleTermsDataSource reads one page of the terms bound to an article.
type KbArticleTermsDataSource struct {
	providerbase.DataSource
}

// KbArticleObjectsDataSource reads one page of the assets bound to an article.
type KbArticleObjectsDataSource struct {
	providerbase.DataSource
}

// NewTermsDataSource returns a new gravitino_kb_article_terms data source.
func NewTermsDataSource() datasource.DataSource {
	return &KbArticleTermsDataSource{}
}

// NewObjectsDataSource returns a new gravitino_kb_article_objects data source.
func NewObjectsDataSource() datasource.DataSource {
	return &KbArticleObjectsDataSource{}
}

func (d *KbArticleTermsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_kb_article_terms"
}

func (d *KbArticleObjectsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_kb_article_objects"
}

func (d *KbArticleTermsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists one page of the terms bound to a Gravitino knowledge base article. " +
			"`has_more` reports whether another readable binding follows the page. Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The immutable article name.",
				Required:    true,
			},
			"limit": schema.Int64Attribute{
				Description: "Maximum number of readable bindings to return, between 1 and 1000. Defaults to 20.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 1000),
				},
			},
			"offset": schema.Int64Attribute{
				Description: "Number of readable bindings to skip. Defaults to 0.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"terms": schema.ListNestedAttribute{
				Description: "The term bindings in stable binding order.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The term name.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "The term status.",
							Computed:    true,
						},
					},
				},
			},
			"has_more": schema.BoolAttribute{
				Description: "Whether an additional readable binding follows this page.",
				Computed:    true,
			},
		},
	}
}

func (d *KbArticleObjectsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists one page of the assets bound to a Gravitino knowledge base article. " +
			"`has_more` reports whether another readable binding follows the page. Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The immutable article name.",
				Required:    true,
			},
			"limit": schema.Int64Attribute{
				Description: "Maximum number of readable bindings to return, between 1 and 1000. Defaults to 20.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 1000),
				},
			},
			"offset": schema.Int64Attribute{
				Description: "Number of readable bindings to skip. Defaults to 0.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"objects": schema.ListNestedAttribute{
				Description: "The asset bindings in stable binding order.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "The asset type.",
							Computed:    true,
						},
						"namespace": schema.ListAttribute{
							Description: "The asset namespace from outermost to innermost.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"name": schema.StringAttribute{
							Description: "The asset name.",
							Computed:    true,
						},
					},
				},
			},
			"has_more": schema.BoolAttribute{
				Description: "Whether an additional readable binding follows this page.",
				Computed:    true,
			},
		},
	}
}

func (d *KbArticleTermsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.KbArticleTermsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	page, err := d.Client.ListKnowledgeBaseArticleTerms(ctx, config.Metalake.ValueString(), config.Name.ValueString(), config.Limit.ValueInt64(), config.Offset.ValueInt64())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing knowledge base article terms", config.Name.ValueString(), err)...)
		return
	}

	config.Terms = models.ArticleTermsToList(ctx, models.ArticleTermsToTFSDK(page.Terms), &resp.Diagnostics)
	config.HasMore = types.BoolValue(page.HasMore)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func (d *KbArticleObjectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.KbArticleObjectsDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	page, err := d.Client.ListKnowledgeBaseArticleObjects(ctx, config.Metalake.ValueString(), config.Name.ValueString(), config.Limit.ValueInt64(), config.Offset.ValueInt64())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing knowledge base article objects", config.Name.ValueString(), err)...)
		return
	}

	config.Objects = models.ArticleObjectsToList(ctx, models.ArticleObjectsToTFSDK(page.Objects), &resp.Diagnostics)
	config.HasMore = types.BoolValue(page.HasMore)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
