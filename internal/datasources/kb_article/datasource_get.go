package kb_article

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &KbArticleDataSource{}
var _ datasource.DataSourceWithConfigure = &KbArticleDataSource{}

// KbArticleDataSource reads one knowledge base article, its body and its
// complete term and asset bindings.
type KbArticleDataSource struct {
	providerbase.DataSource
}

// NewDataSource returns a new gravitino_kb_article data source.
func NewDataSource() datasource.DataSource {
	return &KbArticleDataSource{}
}

func (d *KbArticleDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_kb_article"
}

func (d *KbArticleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves a Gravitino knowledge base article, its body and every term and asset binding. " +
			"Requires Gravitino >= 2.0.0.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The immutable article name.",
				Required:    true,
			},
			"title": schema.StringAttribute{
				Description: "The article title.",
				Computed:    true,
			},
			"body": schema.SingleNestedAttribute{
				Description: "The stored article body, read from the content endpoint without re-encoding `content`.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"format": schema.StringAttribute{
						Description: "The body format: `MARKDOWN` or `HTML`.",
						Computed:    true,
					},
					"content": schema.StringAttribute{
						Description: "The Markdown source or sanitized HTML.",
						Computed:    true,
					},
				},
			},
			"status": schema.StringAttribute{
				Description: "The article status: `DRAFT`, `PUBLISHED` or `DEPRECATED`.",
				Computed:    true,
			},
			"domains": schema.SetAttribute{
				Description: "The governing domain of the article; empty when it belongs to General.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"terms": schema.SetAttribute{
				Description: "Names of every term bound to the article. The preview in the metadata response is completed through the paginated binding endpoint.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"objects": schema.ListNestedAttribute{
				Description: "Every asset bound to the article.",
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
			"comment": schema.StringAttribute{
				Description: "The article comment.",
				Computed:    true,
			},
			"synonyms": schema.SetAttribute{
				Description: "The configured search synonyms.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"source_reference": schema.StringAttribute{
				Description: "The configured source reference.",
				Computed:    true,
			},
			"properties": schema.MapAttribute{
				Description: "Key-value properties of the article.",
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
			"audit": schema.ObjectAttribute{
				Description:    "Audit information for the article.",
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
			},
			"revision_token": schema.StringAttribute{
				Description: "Opaque token identifying the revision the body was read from.",
				Computed:    true,
			},
		},
	}
}

func (d *KbArticleDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config models.KbArticleDataSourceTFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	articleResp, err := d.Client.GetKnowledgeBaseArticle(ctx, config.Metalake.ValueString(), config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article", config.Name.ValueString(), err)...)
		return
	}
	contentResp, err := d.Client.GetKnowledgeBaseArticleContent(ctx, config.Metalake.ValueString(), config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article body", config.Name.ValueString(), err)...)
		return
	}

	article := articleResp.Article
	terms, objects, err := d.readBindings(ctx, config.Metalake.ValueString(), &article)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article bindings", config.Name.ValueString(), err)...)
		return
	}

	config.Name = types.StringValue(article.Name)
	config.Title = types.StringValue(article.Title)
	config.Status = types.StringValue(article.Status)
	config.Domains = stringSetValue(article.Domains)
	config.Terms = stringSetValue(models.ArticleTermNames(terms))
	config.Objects = models.ArticleObjectsToList(ctx, models.ArticleObjectsToTFSDK(objects), &resp.Diagnostics)
	config.Comment = stringOrNull(article.Comment)
	config.Synonyms = stringSetValue(article.Synonyms)
	config.SourceReference = stringOrNull(article.SourceReference)
	config.Properties = stringMapValue(ctx, article.Properties, &resp.Diagnostics)
	config.Owner = models.ArticleOwnerToObject(ctx, article.Owner, &resp.Diagnostics)
	config.Audit = auditValue(ctx, article.Audit, &resp.Diagnostics)
	config.RevisionToken = types.StringValue(contentResp.RevisionToken)
	config.Body = models.ArticleBodyToObject(ctx, models.ArticleBodyToTFSDK(contentResp.Body), &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// readBindings returns the full bindings, following the paginated endpoints
// when the metadata preview is truncated.
func (d *KbArticleDataSource) readBindings(ctx context.Context, metalake string, article *models.ArticleMetadata) ([]models.ArticleTerm, []models.ArticleObjectIdentifier, error) {
	terms := article.Terms
	if article.TermsHasMore {
		all, err := d.Client.ListAllKnowledgeBaseArticleTerms(ctx, metalake, article.Name)
		if err != nil {
			return nil, nil, err
		}
		terms = all
	}
	objects := article.Objects
	if article.ObjectsHasMore {
		all, err := d.Client.ListAllKnowledgeBaseArticleObjects(ctx, metalake, article.Name)
		if err != nil {
			return nil, nil, err
		}
		objects = all
	}
	return terms, objects, nil
}
