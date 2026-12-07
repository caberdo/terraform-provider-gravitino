package client

import (
	"context"
	"net/url"
	"strconv"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// kbArticleBindingPageLimit is the largest binding page the knowledge base API
// serves (bindingLimit, maximum 1000). The list-all helpers use it so a full
// read costs as few requests as possible.
const kbArticleBindingPageLimit = 1000

// KbArticleListOptions carries the query parameters of
// GET /metalakes/{metalake}/kb-articles (listKnowledgeBaseArticles). An empty
// value omits the parameter, so the server applies its own default.
type KbArticleListOptions struct {
	Q                 string
	Domain            string
	Status            string
	Owner             string
	Term              string
	ObjectType        string
	Namespace         []string
	Name              string
	IncludeDeprecated bool
	Limit             int64
	Offset            int64
}

func (o KbArticleListOptions) query() url.Values {
	values := url.Values{}
	if o.Q != "" {
		values.Set("q", o.Q)
	}
	if o.Domain != "" {
		values.Set("domain", o.Domain)
	}
	if o.Status != "" {
		values.Set("status", o.Status)
	}
	if o.Owner != "" {
		values.Set("owner", o.Owner)
	}
	if o.Term != "" {
		values.Set("term", o.Term)
	}
	if o.ObjectType != "" {
		values.Set("objectType", o.ObjectType)
	}
	for _, component := range o.Namespace {
		values.Add("namespace", component)
	}
	if o.Name != "" {
		values.Set("name", o.Name)
	}
	if o.IncludeDeprecated {
		values.Set("includeDeprecated", "true")
	}
	if o.Limit > 0 {
		values.Set("limit", strconv.FormatInt(o.Limit, 10))
	}
	if o.Offset > 0 {
		values.Set("offset", strconv.FormatInt(o.Offset, 10))
	}
	return values
}

// ListKnowledgeBaseArticles returns one page of readable article summaries.
func (c *Client) ListKnowledgeBaseArticles(ctx context.Context, metalake string, options KbArticleListOptions) (*models.ArticleListResponse, error) {
	path := kbArticlesPath(metalake)
	if query := options.query().Encode(); query != "" {
		path += "?" + query
	}
	var result models.ArticleListResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// GetKnowledgeBaseArticle returns the article metadata, including bounded
// previews of the term and asset bindings.
func (c *Client) GetKnowledgeBaseArticle(ctx context.Context, metalake, name string) (*models.ArticleResponse, error) {
	var result models.ArticleResponse
	err := c.Get(ctx, kbArticlePath(metalake, name), &result)
	return &result, err
}

// GetKnowledgeBaseArticleContent returns the stored body and the revision token
// from the same snapshot.
func (c *Client) GetKnowledgeBaseArticleContent(ctx context.Context, metalake, name string) (*models.ArticleContentResponse, error) {
	var result models.ArticleContentResponse
	err := c.Get(ctx, kbArticlePath(metalake, name)+"/content", &result)
	return &result, err
}

// CreateKnowledgeBaseArticle creates an article and its initial domain, term
// and asset relations in one transaction.
func (c *Client) CreateKnowledgeBaseArticle(ctx context.Context, metalake string, req *models.ArticleCreateRequest) (*models.ArticleResponse, error) {
	var result models.ArticleResponse
	err := c.Post(ctx, kbArticlesPath(metalake), req, &result)
	return &result, err
}

// UpdateKnowledgeBaseArticle applies an ArticleUpdatesRequest atomically.
func (c *Client) UpdateKnowledgeBaseArticle(ctx context.Context, metalake, name string, req *models.ArticleUpdatesRequest) (*models.ArticleResponse, error) {
	var result models.ArticleResponse
	err := c.Put(ctx, kbArticlePath(metalake, name), req, &result)
	return &result, err
}

// DropKnowledgeBaseArticle deletes an article. The API answers dropped=false
// for an article that is already gone, so callers must inspect the response
// rather than rely on a 404.
func (c *Client) DropKnowledgeBaseArticle(ctx context.Context, metalake, name string) (*models.ArticleDroppedResponse, error) {
	var result models.ArticleDroppedResponse
	err := c.Delete(ctx, kbArticlePath(metalake, name), &result)
	return &result, err
}

// DetachKnowledgeBaseArticleFromDomain detaches an article from one governing
// domain, which moves it to General.
func (c *Client) DetachKnowledgeBaseArticleFromDomain(ctx context.Context, metalake, name, domain string) error {
	var result models.BaseResponse
	return c.Delete(ctx, kbArticlePath(metalake, name)+"/domains/"+url.PathEscape(domain), &result)
}

// ListKnowledgeBaseArticleTerms returns one page of the terms bound to an
// article.
func (c *Client) ListKnowledgeBaseArticleTerms(ctx context.Context, metalake, name string, limit, offset int64) (*models.ArticleTermBindingsResponse, error) {
	path := kbArticlePath(metalake, name) + "/terms" + bindingQuery(limit, offset)
	var result models.ArticleTermBindingsResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// ListKnowledgeBaseArticleObjects returns one page of the assets bound to an
// article.
func (c *Client) ListKnowledgeBaseArticleObjects(ctx context.Context, metalake, name string, limit, offset int64) (*models.ArticleAssetBindingsResponse, error) {
	path := kbArticlePath(metalake, name) + "/objects" + bindingQuery(limit, offset)
	var result models.ArticleAssetBindingsResponse
	err := c.Get(ctx, path, &result)
	return &result, err
}

// ListAllKnowledgeBaseArticleTerms follows the hasMore flag of the term binding
// endpoint until every bound term is read.
func (c *Client) ListAllKnowledgeBaseArticleTerms(ctx context.Context, metalake, name string) ([]models.ArticleTerm, error) {
	terms := make([]models.ArticleTerm, 0)
	offset := int64(0)
	for {
		page, err := c.ListKnowledgeBaseArticleTerms(ctx, metalake, name, kbArticleBindingPageLimit, offset)
		if err != nil {
			return nil, err
		}
		terms = append(terms, page.Terms...)
		if !page.HasMore || len(page.Terms) == 0 {
			return terms, nil
		}
		offset += int64(len(page.Terms))
	}
}

// ListAllKnowledgeBaseArticleObjects follows the hasMore flag of the asset
// binding endpoint until every bound asset is read.
func (c *Client) ListAllKnowledgeBaseArticleObjects(ctx context.Context, metalake, name string) ([]models.ArticleObjectIdentifier, error) {
	objects := make([]models.ArticleObjectIdentifier, 0)
	offset := int64(0)
	for {
		page, err := c.ListKnowledgeBaseArticleObjects(ctx, metalake, name, kbArticleBindingPageLimit, offset)
		if err != nil {
			return nil, err
		}
		objects = append(objects, page.Objects...)
		if !page.HasMore || len(page.Objects) == 0 {
			return objects, nil
		}
		offset += int64(len(page.Objects))
	}
}

// bindingQuery builds the limit/offset query of the binding endpoints. A zero
// offset is omitted because the server default is 0.
func bindingQuery(limit, offset int64) string {
	values := url.Values{}
	if limit > 0 {
		values.Set("limit", strconv.FormatInt(limit, 10))
	}
	if offset > 0 {
		values.Set("offset", strconv.FormatInt(offset, 10))
	}
	if encoded := values.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}
