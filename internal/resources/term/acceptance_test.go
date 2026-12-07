package term_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/provider"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func termTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

// mockTermServer is a minimal stateful terms endpoint. It applies the update
// requests the provider sends so the lifecycle can be round tripped through
// Terraform Core.
type mockTermServer struct {
	mu sync.Mutex

	name       string
	definition string
	status     string
	synonyms   []string
	domains    []string
	broader    []string
	related    []string
	links      []map[string]interface{}
	sourceRef  *string
	properties map[string]string
	revision   int64
}

func (m *mockTermServer) response() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.revision == 0 {
		m.revision = 1
	}
	term := map[string]interface{}{
		"name":       m.name,
		"definition": m.definition,
		"synonyms":   nonNil(m.synonyms),
		"status":     m.status,
		"publication": map[string]interface{}{
			"termId":              "42",
			"revisionId":          m.revision,
			"state":               "PUBLISHED",
			"publishedRevisionId": m.revision,
			"candidateRevisionId": nil,
		},
		"domains":       nonNil(m.domains),
		"broader":       nonNil(m.broader),
		"related":       nonNil(m.related),
		"links":         linksOrEmpty(m.links),
		"sourceRef":     m.sourceRef,
		"properties":    nonNilMap(m.properties),
		"narrower":      []string{},
		"owner":         nil,
		"version":       m.revision,
		"revisionToken": fmt.Sprintf("term:42:rev:%d", m.revision),
		"bindings":      []interface{}{},
		"audit":         map[string]interface{}{"creator": "anonymous", "createTime": "2026-01-01T00:00:00Z"},
	}
	body, _ := json.Marshal(map[string]interface{}{"code": 0, "term": term})
	return body
}

func (m *mockTermServer) apply(updates []map[string]interface{}) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.revision++
	for _, update := range updates {
		switch update["@type"] {
		case "rename":
			m.name, _ = update["newName"].(string)
		case "updateDefinition":
			if value, ok := update["newDefinition"].(string); ok {
				m.definition = value
			} else {
				m.definition = ""
			}
		case "setStatus":
			m.status, _ = update["status"].(string)
		case "addSynonym":
			value, _ := update["synonym"].(string)
			m.synonyms = append(m.synonyms, value)
		case "removeSynonym":
			m.synonyms = remove(m.synonyms, update["synonym"])
		case "addDomain":
			m.domains = append(m.domains, update["domain"].(string))
		case "removeDomain":
			m.domains = remove(m.domains, update["domain"])
		case "addBroader":
			m.broader = append(m.broader, update["broader"].(string))
		case "removeBroader":
			m.broader = remove(m.broader, update["broader"])
		case "addRelated":
			m.related = append(m.related, update["related"].(string))
		case "removeRelated":
			m.related = remove(m.related, update["related"])
		case "updateLinks":
			m.links = nil
			if entries, ok := update["links"].([]interface{}); ok {
				for _, entry := range entries {
					if object, ok := entry.(map[string]interface{}); ok {
						m.links = append(m.links, object)
					}
				}
			}
		case "setSourceRef":
			if value, ok := update["sourceRef"].(string); ok {
				m.sourceRef = &value
			} else {
				m.sourceRef = nil
			}
		case "setProperty":
			if m.properties == nil {
				m.properties = map[string]string{}
			}
			m.properties[update["property"].(string)] = update["value"].(string)
		case "removeProperty":
			delete(m.properties, update["property"].(string))
		}
	}
}

func (m *mockTermServer) newHandler(base string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

		path := strings.TrimPrefix(r.URL.Path, base)
		switch {
		case r.Method == http.MethodPost && path == "":
			var request struct {
				Name       string                   `json:"name"`
				Definition string                   `json:"definition"`
				Status     string                   `json:"status"`
				Synonyms   []string                 `json:"synonyms"`
				Domains    []string                 `json:"domains"`
				Broader    []string                 `json:"broader"`
				Related    []string                 `json:"related"`
				Links      []map[string]interface{} `json:"links"`
				SourceRef  *string                  `json:"sourceRef"`
				Properties map[string]string        `json:"properties"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			m.mu.Lock()
			m.name, m.definition, m.status = request.Name, request.Definition, request.Status
			if m.status == "" {
				m.status = "APPROVED"
			}
			m.synonyms, m.domains, m.broader, m.related = request.Synonyms, request.Domains, request.Broader, request.Related
			m.links, m.sourceRef, m.properties = request.Links, request.SourceRef, request.Properties
			m.revision = 1
			m.mu.Unlock()
			_, _ = w.Write(m.response())
		case r.Method == http.MethodGet && strings.HasSuffix(path, "/objects"):
			_, _ = w.Write([]byte(`{"code":0,"bindings":[]}`))
		case r.Method == http.MethodGet && path != "":
			_, _ = w.Write(m.response())
		case r.Method == http.MethodPut:
			var request struct {
				Updates []map[string]interface{} `json:"updates"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			m.apply(request.Updates)
			_, _ = w.Write(m.response())
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"code":0,"dropped":true}`))
		default:
			http.NotFound(w, r)
		}
	}
}

func TestAccTermResource_Lifecycle(t *testing.T) {
	mock := &mockTermServer{}
	server := httptest.NewServer(mock.newHandler("/api/metalakes/ml/terms"))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: termTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_term" "this" {
  metalake   = "ml"
  name       = "session.events"
  definition = "A user session event."
  synonyms   = ["session event", "event"]
  domains    = ["General"]
  broader    = ["event"]
  related    = ["page_view"]
  source_ref = "https://example.com/spec"

  links = [{
    label = "Docs"
    url   = "https://example.com/session"
  }]

  properties = {
    owner = "analytics"
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_term.this", "name", "session.events"),
					// A dotted term name is one path segment in the id.
					resource.TestCheckResourceAttr("gravitino_term.this", "id", "ml.session.events"),
					resource.TestCheckResourceAttr("gravitino_term.this", "status", "APPROVED"),
					resource.TestCheckResourceAttr("gravitino_term.this", "links.0.url", "https://example.com/session"),
					resource.TestCheckResourceAttr("gravitino_term.this", "properties.owner", "analytics"),
					resource.TestCheckResourceAttr("gravitino_term.this", "revision_token", "term:42:rev:1"),
				),
			},
			{
				Config: `
resource "gravitino_term" "this" {
  metalake   = "ml"
  name       = "session.events.v2"
  definition = "A revised user session event."
  synonyms   = ["session event", "click"]
  domains    = ["marketing"]
  broader    = ["activity"]
  related    = ["page_view", "checkout"]
  source_ref = null

  links = [{
    url = "https://example.com/new"
  }]

  properties = {
    owner     = "marketing"
    retention = "30d"
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_term.this", "name", "session.events.v2"),
					resource.TestCheckResourceAttr("gravitino_term.this", "id", "ml.session.events.v2"),
					resource.TestCheckResourceAttr("gravitino_term.this", "domains.#", "1"),
					resource.TestCheckResourceAttr("gravitino_term.this", "domains.0", "marketing"),
					resource.TestCheckResourceAttr("gravitino_term.this", "links.0.url", "https://example.com/new"),
				),
			},
			{
				ResourceName:      "gravitino_term.this",
				ImportState:       true,
				ImportStateId:     "ml.session.events.v2",
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccTermResource_PlansUnknownNestedAttributes asserts that a term whose
// links list is not known during planning still plans; the framework list type,
// not a Go slice, holds the unknown values.
func TestAccTermResource_PlansUnknownNestedAttributes(t *testing.T) {
	t.Setenv("GRAVITINO_URI", "http://127.0.0.1:1")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: termTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "terraform_data" "links" {
  input = [{ label = "Docs", url = "https://example.com/session" }]
}

resource "gravitino_term" "this" {
  metalake = "ml"
  name     = "session.events"
  links    = terraform_data.links.output
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccTermResource_RejectsOn131Server proves the version gate end to end:
// provider Configure records 1.3.1, and the create fails with the explicit
// diagnostic before the terms endpoint is called.
func TestAccTermResource_RejectsOn131Server(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: termTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_term" "this" {
  metalake = "ml"
  name     = "session.events"
}
`,
				ExpectError: regexp.MustCompile(`requires Gravitino >= 2\.0\.0`),
			},
		},
	})
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilMap(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	return values
}

func linksOrEmpty(links []map[string]interface{}) []map[string]interface{} {
	if links == nil {
		return []map[string]interface{}{}
	}
	return links
}

func remove(values []string, removeValue interface{}) []string {
	needle, _ := removeValue.(string)
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != needle {
			result = append(result, value)
		}
	}
	return result
}
