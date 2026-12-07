package kb_article_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/provider"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func kbArticleTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

func writeKbArticleJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
	_ = json.NewEncoder(w).Encode(value)
}

const kbArticleAccConfig = `
resource "gravitino_kb_article" "this" {
  metalake = "ml"
  name     = "revenue-guide"
  title    = "Revenue guide"

  body = {
    format  = "MARKDOWN"
    content = "Revenue excludes refunds."
  }

  status   = "PUBLISHED"
  domains  = ["Finance"]
  terms    = ["net-revenue"]
  comment  = "Guide"
  synonyms = ["revenue"]

  objects = [{
    type      = "TABLE"
    namespace = ["iceberg", "sales"]
    name      = "orders"
  }]

  source_reference = "https://example.com/revenue"
  properties       = { team = "finance" }
}
`

const kbArticleAccUpdatedConfig = `
resource "gravitino_kb_article" "this" {
  metalake = "ml"
  name     = "revenue-guide"
  title    = "Revenue guide v2"

  body = {
    format  = "HTML"
    content = "<p>Revenue includes refunds.</p>"
  }

  status   = "DRAFT"
  domains  = ["Legal"]
  terms    = ["revenue-recognition"]
  comment  = "Updated"
  synonyms = ["turnover"]

  objects = [{
    type      = "COLUMN"
    namespace = ["iceberg", "sales", "orders"]
    name      = "total.amount"
  }]

  source_reference = "https://example.com/revenue/v2"
  properties       = { team = "finance", audience = "analysts" }
}
`

// mockKbArticle is a stateful Gravitino knowledge base server for the
// acceptance tests. It applies the update operations it receives, so the
// provider observes the same state Terraform believes in.
type mockKbArticle struct {
	mu sync.Mutex

	name            string
	title           string
	body            models.ArticleBody
	status          string
	domains         []string
	terms           []string
	objects         []models.ArticleObjectIdentifier
	comment         string
	synonyms        []string
	sourceReference string
	properties      map[string]string

	createTime       time.Time
	lastModifiedTime time.Time
	revision         int

	creates       int
	updates       [][]byte
	domainDeletes []string
}

func newMockKbArticle() *mockKbArticle {
	now := time.Now().UTC().Truncate(time.Second)
	return &mockKbArticle{
		createTime:       now,
		lastModifiedTime: now,
		revision:         1,
		properties:       map[string]string{},
	}
}

func (m *mockKbArticle) auditLocked() *models.Audit {
	return &models.Audit{
		Creator:          "anonymous",
		CreateTime:       &m.createTime,
		LastModifier:     "anonymous",
		LastModifiedTime: &m.lastModifiedTime,
	}
}

func (m *mockKbArticle) termsLocked() []models.ArticleTerm {
	terms := make([]models.ArticleTerm, 0, len(m.terms))
	for _, name := range m.terms {
		terms = append(terms, models.ArticleTerm{Name: name, Status: "APPROVED"})
	}
	return terms
}

func (m *mockKbArticle) metadataLocked() models.ArticleMetadata {
	return models.ArticleMetadata{
		Name:            m.name,
		Title:           m.title,
		Status:          m.status,
		Domains:         append([]string(nil), m.domains...),
		Terms:           m.termsLocked(),
		Objects:         append([]models.ArticleObjectIdentifier(nil), m.objects...),
		Comment:         m.comment,
		Synonyms:        append([]string(nil), m.synonyms...),
		SourceReference: m.sourceReference,
		Properties:      copyStringMap(m.properties),
		Owner:           &models.ArticleOwner{Name: "finance-team", Type: "group"},
		Audit:           m.auditLocked(),
		RevisionToken:   fmt.Sprintf("rev-%d", m.revision),
	}
}

func copyStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func stringsFromInterface(values interface{}) []string {
	items, _ := values.([]interface{})
	result := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			result = append(result, value)
		}
	}
	return result
}

func objectsFromInterface(values interface{}) ([]models.ArticleObjectIdentifier, error) {
	data, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	var objects []models.ArticleObjectIdentifier
	if err := json.Unmarshal(data, &objects); err != nil {
		return nil, err
	}
	return objects, nil
}

func (m *mockKbArticle) handler(t *testing.T) http.HandlerFunc {
	const collection = "/api/metalakes/ml/kb-articles"
	const prefix = collection + "/"

	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == collection:
			var req models.ArticleCreateRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			m.mu.Lock()
			m.creates++
			m.name = req.Name
			if m.name == "" {
				m.name = "generated-revenue-guide"
			}
			m.title = req.Title
			m.body = req.Body
			m.status = req.Status
			if m.status == "" {
				m.status = models.ArticleStatusPublished
			}
			m.domains = append([]string(nil), req.Domains...)
			m.terms = append([]string(nil), req.Terms...)
			m.objects = append([]models.ArticleObjectIdentifier(nil), req.Objects...)
			m.comment = req.Comment
			m.synonyms = append([]string(nil), req.Synonyms...)
			m.sourceReference = req.SourceReference
			m.properties = copyStringMap(req.Properties)
			m.lastModifiedTime = time.Now().UTC().Truncate(time.Second)
			metadata := m.metadataLocked()
			m.mu.Unlock()
			writeKbArticleJSON(w, models.ArticleResponse{Code: 0, Article: metadata})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/content"):
			m.mu.Lock()
			metadata := m.metadataLocked()
			body := m.body
			m.mu.Unlock()
			writeKbArticleJSON(w, models.ArticleContentResponse{Code: 0, Body: body, RevisionToken: metadata.RevisionToken})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/terms"):
			m.mu.Lock()
			terms := m.termsLocked()
			m.mu.Unlock()
			writeKbArticleJSON(w, models.ArticleTermBindingsResponse{Code: 0, Terms: terms})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/objects"):
			m.mu.Lock()
			objects := append([]models.ArticleObjectIdentifier(nil), m.objects...)
			m.mu.Unlock()
			writeKbArticleJSON(w, models.ArticleAssetBindingsResponse{Code: 0, Objects: objects})
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/domains/"):
			domain := path.Base(r.URL.Path)
			m.mu.Lock()
			m.domainDeletes = append(m.domainDeletes, domain)
			kept := m.domains[:0]
			for _, candidate := range m.domains {
				if candidate != domain {
					kept = append(kept, candidate)
				}
			}
			m.domains = kept
			m.revision++
			m.mu.Unlock()
			_, _ = w.Write([]byte(`{"code":0}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, prefix):
			m.mu.Lock()
			name := m.name
			metadata := m.metadataLocked()
			m.mu.Unlock()
			if strings.TrimPrefix(r.URL.Path, prefix) != name {
				http.NotFound(w, r)
				return
			}
			writeKbArticleJSON(w, models.ArticleResponse{Code: 0, Article: metadata})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix):
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Updates []map[string]interface{} `json:"updates"`
			}
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			m.mu.Lock()
			for _, update := range req.Updates {
				switch update["@type"] {
				case "updateTitle":
					m.title, _ = update["newTitle"].(string)
				case "updateBody":
					data, _ := json.Marshal(update["newBody"])
					_ = json.Unmarshal(data, &m.body)
				case "updateStatus":
					m.status, _ = update["newStatus"].(string)
				case "updateComment":
					m.comment = ""
					if value, ok := update["newComment"].(string); ok {
						m.comment = value
					}
				case "updateSynonyms":
					m.synonyms = stringsFromInterface(update["newSynonyms"])
				case "updateSourceReference":
					m.sourceReference = ""
					if value, ok := update["newSourceReference"].(string); ok {
						m.sourceReference = value
					}
				case "setProperty":
					property, _ := update["property"].(string)
					value, _ := update["value"].(string)
					m.properties[property] = value
				case "removeProperty":
					property, _ := update["property"].(string)
					delete(m.properties, property)
				case "addTerms":
					m.terms = append(m.terms, stringsFromInterface(update["terms"])...)
				case "removeTerms":
					removed := stringsFromInterface(update["terms"])
					kept := m.terms[:0]
					for _, term := range m.terms {
						if !contains(removed, term) {
							kept = append(kept, term)
						}
					}
					m.terms = kept
				case "addObjects":
					added, err := objectsFromInterface(update["objects"])
					if err != nil {
						m.mu.Unlock()
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					m.objects = append(m.objects, added...)
				case "removeObjects":
					removed, err := objectsFromInterface(update["objects"])
					if err != nil {
						m.mu.Unlock()
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					kept := m.objects[:0]
					for _, object := range m.objects {
						if !containsObject(removed, object) {
							kept = append(kept, object)
						}
					}
					m.objects = kept
				case "updateDomains":
					m.domains = stringsFromInterface(update["newDomains"])
				}
			}
			m.updates = append(m.updates, body)
			m.revision++
			m.lastModifiedTime = time.Now().UTC().Truncate(time.Second)
			metadata := m.metadataLocked()
			m.mu.Unlock()
			writeKbArticleJSON(w, models.ArticleResponse{Code: 0, Article: metadata})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix):
			writeKbArticleJSON(w, models.ArticleDroppedResponse{Code: 0, Dropped: true})
		default:
			http.NotFound(w, r)
		}
	}
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func containsObject(values []models.ArticleObjectIdentifier, object models.ArticleObjectIdentifier) bool {
	key := models.ArticleObjectKey(object)
	for _, candidate := range values {
		if models.ArticleObjectKey(candidate) == key {
			return true
		}
	}
	return false
}

func (m *mockKbArticle) start(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(m.handler(t))
	t.Cleanup(server.Close)
	t.Setenv("GRAVITINO_URI", server.URL)
}

func TestAccKbArticleResource_CreateUpdateImport(t *testing.T) {
	mock := newMockKbArticle()
	mock.start(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: kbArticleTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: kbArticleAccConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "id", "ml.revenue-guide"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "title", "Revenue guide"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "body.format", "MARKDOWN"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "body.content", "Revenue excludes refunds."),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "status", "PUBLISHED"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "domains.#", "1"),
					resource.TestCheckTypeSetElemAttr("gravitino_kb_article.this", "domains.*", "Finance"),
					resource.TestCheckTypeSetElemAttr("gravitino_kb_article.this", "terms.*", "net-revenue"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "objects.#", "1"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "objects.0.type", "TABLE"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "objects.0.name", "orders"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "owner.name", "finance-team"),
					resource.TestCheckResourceAttrSet("gravitino_kb_article.this", "audit.creator"),
					resource.TestCheckResourceAttrSet("gravitino_kb_article.this", "revision_token"),
				),
			},
			{
				Config: kbArticleAccUpdatedConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "title", "Revenue guide v2"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "body.format", "HTML"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "body.content", "<p>Revenue includes refunds.</p>"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "status", "DRAFT"),
					resource.TestCheckTypeSetElemAttr("gravitino_kb_article.this", "domains.*", "Legal"),
					resource.TestCheckTypeSetElemAttr("gravitino_kb_article.this", "terms.*", "revenue-recognition"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "objects.0.type", "COLUMN"),
					resource.TestCheckResourceAttr("gravitino_kb_article.this", "properties.audience", "analysts"),
				),
			},
			{
				ResourceName:      "gravitino_kb_article.this",
				ImportState:       true,
				ImportStateId:     "ml.revenue-guide",
				ImportStateVerify: true,
			},
		},
	})

	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.creates != 1 {
		t.Errorf("create calls = %d, want 1", mock.creates)
	}
	if len(mock.domainDeletes) != 1 || mock.domainDeletes[0] != "Finance" {
		t.Errorf("domain deletes = %v, want Finance detached", mock.domainDeletes)
	}
	if len(mock.updates) == 0 {
		t.Error("the update step must send ArticleUpdatesRequest operations")
	}
}

// TestAccKbArticleResource_PlansUnknownNestedAttributes asserts an article whose
// body and object list are not known during planning still plans. The framework
// object and list types, not a Go struct field, hold those unknown values.
func TestAccKbArticleResource_PlansUnknownNestedAttributes(t *testing.T) {
	t.Setenv("GRAVITINO_URI", "http://127.0.0.1:1")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: kbArticleTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "terraform_data" "body" {
  input = { format = "MARKDOWN", content = "Revenue excludes refunds." }
}

resource "terraform_data" "objects" {
  input = [{ type = "TABLE", namespace = ["iceberg", "sales"], name = "orders" }]
}

resource "gravitino_kb_article" "article" {
  metalake = "ml"
  title    = "Revenue guide"
  body     = terraform_data.body.output
  objects  = terraform_data.objects.output
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
