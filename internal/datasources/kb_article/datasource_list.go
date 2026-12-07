package kb_article

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &KbArticlesDataSource{}
var _ datasource.DataSourceWithConfigure = &KbArticlesDataSource{}

// KbArticlesDataSource lists or searches knowledge base articles.
type KbArticlesDataSource struct {
	providerbase.DataSource
}

// NewListDataSource returns a new gravitino_kb_articles data source.
func NewListDataSource() datasource.DataSource {
	return &KbArticlesDataSource{}
}

func (d *KbArticlesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_kb_articles"
}

func (d *KbArticlesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists or searches Gravitino knowledge base articles. All supplied filters apply together " +
			"before pagination. Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"q": schema.StringAttribute{
				Description: "Case-insensitive literal substring of the current title, a synonym or the stored body, including markup.",
				Optional:    true,
			},
			"domain": schema.StringAttribute{
				Description: "Match members of this domain or its readable subdomains.",
				Optional:    true,
			},
			"status": schema.StringAttribute{
				Description: "Select one article status: `DRAFT`, `PUBLISHED` or `DEPRECATED`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(models.ArticleStatuses...),
				},
			},
			"owner": schema.StringAttribute{
				Description: "Direct owner in `user:<name>` or `group:<name>` form. Group membership is not expanded.",
				Optional:    true,
			},
			"term": schema.StringAttribute{
				Description: "Exact name of a readable bound term.",
				Optional:    true,
			},
			"object_type": schema.StringAttribute{
				Description: "Type of the bound asset. Requires `name` and the namespace components for that type.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(models.ArticleObjectTypes...),
				},
			},
			"namespace": schema.ListAttribute{
				Description: "Asset namespace components from outermost to innermost. Omit for `CATALOG`, pass one for `SCHEMA`, two for a schema child and three for a `COLUMN`.",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtMost(3),
				},
			},
			"name": schema.StringAttribute{
				Description: "Exact name of the bound asset. Requires `object_type`. Dots are literal.",
				Optional:    true,
			},
			"include_deprecated": schema.BoolAttribute{
				Description: "Include deprecated articles alongside published articles when filtering by term or asset. Defaults to `false`.",
				Optional:    true,
			},
			"limit": schema.Int64Attribute{
				Description: "Maximum number of matching articles to return, between 1 and 1000. Defaults to 20.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 1000),
				},
			},
			"offset": schema.Int64Attribute{
				Description: "Number of matching articles to skip. Defaults to 0.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"articles": schema.ListNestedAttribute{
				Description: "The page of article summaries.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The immutable article name.",
							Computed:    true,
						},
						"title": schema.StringAttribute{
							Description: "The article title.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "The article status.",
							Computed:    true,
						},
						"domains": schema.SetAttribute{
							Description: "The governing domain; empty when the article belongs to General.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"owner": schema.SingleNestedAttribute{
							Description: "The current direct owner, or null when there is none.",
							Computed:    true,
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Description: "The owner name.",
									Computed:    true,
								},
								"type": schema.StringAttribute{
									Description: "The owner type: `USER` or `GROUP`.",
									Computed:    true,
								},
							},
						},
						"terms": schema.ListNestedAttribute{
							Description: "Preview of up to 20 readable bound terms.",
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
						"terms_has_more": schema.BoolAttribute{
							Description: "Whether an additional readable bound term follows the preview.",
							Computed:    true,
						},
						"audit": schema.ObjectAttribute{
							Description:    "Audit information for the article.",
							Computed:       true,
							AttributeTypes: models.AuditAttrTypes,
						},
					},
				},
			},
			"has_more": schema.BoolAttribute{
				Description: "Whether an additional readable match follows this page.",
				Computed:    true,
			},
		},
	}
}

func (d *KbArticlesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.KbArticlesDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.ListKnowledgeBaseArticles(ctx, config.Metalake.ValueString(), client.KbArticleListOptions{
		Q:                 config.Q.ValueString(),
		Domain:            config.Domain.ValueString(),
		Status:            config.Status.ValueString(),
		Owner:             config.Owner.ValueString(),
		Term:              config.Term.ValueString(),
		ObjectType:        config.ObjectType.ValueString(),
		Namespace:         tfutil.ListToStrings(config.Namespace),
		Name:              config.Name.ValueString(),
		IncludeDeprecated: config.IncludeDeprecated.ValueBool(),
		Limit:             config.Limit.ValueInt64(),
		Offset:            config.Offset.ValueInt64(),
	})
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing knowledge base articles", config.Metalake.ValueString(), err)...)
		return
	}

	articles := make([]attr.Value, 0, len(result.Articles))
	for _, summary := range result.Articles {
		entry := models.KbArticleSummaryTFModel{
			Name:         types.StringValue(summary.Name),
			Title:        types.StringValue(summary.Title),
			Status:       types.StringValue(summary.Status),
			Domains:      stringSetValue(summary.Domains),
			Owner:        models.ArticleOwnerToObject(ctx, summary.Owner, &resp.Diagnostics),
			Terms:        models.ArticleTermsToList(ctx, models.ArticleTermsToTFSDK(summary.Terms), &resp.Diagnostics),
			TermsHasMore: types.BoolValue(summary.TermsHasMore),
			Audit:        auditValue(ctx, summary.Audit, &resp.Diagnostics),
		}
		value, valueDiags := types.ObjectValueFrom(ctx, models.ArticleSummaryAttrTypes(), entry)
		resp.Diagnostics.Append(valueDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		articles = append(articles, value)
	}

	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: models.ArticleSummaryAttrTypes()}, articles)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.Articles = list
	config.HasMore = types.BoolValue(result.HasMore)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
