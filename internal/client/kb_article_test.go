package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

func TestKbArticleListOptionsQuery(t *testing.T) {
	empty := KbArticleListOptions{}
	if query := empty.query().Encode(); query != "" {
		t.Errorf("empty query = %q, want no parameters", query)
	}

	options := KbArticleListOptions{
		Q:                 "revenue",
		Domain:            "Finance",
		Status:            models.ArticleStatusPublished,
		Owner:             "group:Finance",
		Term:              "net-revenue",
		ObjectType:        "TABLE",
		Namespace:         []string{"iceberg", "sales"},
		Name:              "orders",
		IncludeDeprecated: true,
		Limit:             25,
		Offset:            50,
	}
	const want = "domain=Finance&includeDeprecated=true&limit=25&name=orders&namespace=iceberg&namespace=sales&objectType=TABLE&offset=50&owner=group%3AFinance&q=revenue&status=PUBLISHED&term=net-revenue"
	if query := options.query().Encode(); query != want {
		t.Errorf("query = %q, want %q", query, want)
	}
}

func TestKbArticleBindingQuery(t *testing.T) {
	if query := bindingQuery(0, 0); query != "" {
		t.Errorf("empty binding query = %q", query)
	}
	if query := bindingQuery(20, 0); query != "?limit=20" {
		t.Errorf("limit-only binding query = %q", query)
	}
	if query := bindingQuery(0, 20); query != "?offset=20" {
		t.Errorf("offset-only binding query = %q", query)
	}
}

// TestListAllKbArticleBindingsStopsOnEmptyPage guards the pagination loop: a
// page flagged hasMore with no entries must not make it spin forever.
func TestListAllKbArticleBindingsStopsOnEmptyPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.URL.Path {
		case "/api/metalakes/ml/kb-articles/revenue-guide/terms":
			_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{Code: 0, HasMore: true})
		case "/api/metalakes/ml/kb-articles/revenue-guide/objects":
			_ = json.NewEncoder(w).Encode(models.ArticleAssetBindingsResponse{Code: 0, HasMore: true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := context.Background()

	terms, err := c.ListAllKnowledgeBaseArticleTerms(ctx, "ml", "revenue-guide")
	if err != nil {
		t.Fatalf("ListAllKnowledgeBaseArticleTerms() error = %v", err)
	}
	if len(terms) != 0 {
		t.Errorf("terms = %v, want none", terms)
	}

	objects, err := c.ListAllKnowledgeBaseArticleObjects(ctx, "ml", "revenue-guide")
	if err != nil {
		t.Fatalf("ListAllKnowledgeBaseArticleObjects() error = %v", err)
	}
	if len(objects) != 0 {
		t.Errorf("objects = %v, want none", objects)
	}
}

// TestKbArticlePathsEscapesSegments asserts every user-supplied segment is
// escaped exactly once, including the article name and the detached domain.
func TestKbArticlePathsEscapesSegments(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0})
		case http.MethodDelete:
			_, _ = w.Write([]byte(`{"code":0}`))
		}
	}))
	defer server.Close()

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := context.Background()

	if _, err := c.GetKnowledgeBaseArticle(ctx, "ml", "a b"); err != nil {
		t.Fatalf("GetKnowledgeBaseArticle() error = %v", err)
	}
	if err := c.DetachKnowledgeBaseArticleFromDomain(ctx, "ml", "a b", "Legal & Co"); err != nil {
		t.Fatalf("DetachKnowledgeBaseArticleFromDomain() error = %v", err)
	}

	want := []string{
		"/api/metalakes/ml/kb-articles/a%20b",
		"/api/metalakes/ml/kb-articles/a%20b/domains/Legal%20&%20Co",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("path = %q, want %q", paths[i], want[i])
		}
	}
}
