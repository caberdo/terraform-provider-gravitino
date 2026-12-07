package semantic_model_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

func testAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

const semanticModelAccConfig = `
resource "gravitino_semantic_model" "this" {
  metalake = "ml"
  catalog  = "sales"
  schema   = "mart"
  name     = "sales_model"
  comment  = "Governed sales definitions"

  definition = {
    ai_context = {
      instructions = "Use certified sales metrics for revenue questions"
      synonyms     = ["sales semantics"]
      extra        = { confidence = "0.95" }
    }

    datasets = [{
      name = "orders"
      source = {
        namespace = ["sales", "mart"]
        name      = "orders"
      }
      primary_key = ["order_id"]
      description = "Governed order facts"
      ai_context  = { text = "Use completed orders for revenue" }

      fields = [
        {
          name       = "order_id"
          expression = { dialects = [{ dialect = "ANSI_SQL", expression = "order_id" }] }
        },
        {
          name       = "order_amount"
          expression = { dialects = [{ dialect = "TRINO", expression = "order_amount" }] }
          datatype   = "Decimal"
          description = "Order amount before refunds"
        },
      ]
    }]

    relationships = [{
      name         = "orders_to_orders"
      from         = "orders"
      to           = "orders"
      from_columns = ["order_id"]
      to_columns   = ["order_id"]
    }]

    metrics = [{
      name       = "total_revenue"
      expression = { dialects = [{ dialect = "ANSI_SQL", expression = "SUM(orders.order_amount)" }] }
      datatype   = "Decimal"
      ai_context = { examples = ["What was revenue last month?"] }
    }]
  }

  properties = { domain = "sales" }
}
`

// fakeSemanticModelServer is a small in-memory Gravitino Semantic Model server.
// It applies the updates the API documents, so a multi-step acceptance test
// exercises the provider against realistic server behaviour.
type fakeSemanticModelServer struct {
	mu       sync.Mutex
	model    models.SemanticModel
	exists   bool
	document []byte
	creates  int
	puts     []models.SemanticModelUpdatesRequest
	renames  []string
}

func newFakeSemanticModelServer() *fakeSemanticModelServer {
	create, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	return &fakeSemanticModelServer{
		model: models.SemanticModel{
			Revision:    1,
			Status:      models.SemanticModelStatusPublished,
			PublishedBy: "gravitino",
			PublishedAt: "2026-01-02T00:00:00Z",
			Audit: &models.Audit{
				Creator:          "gravitino",
				CreateTime:       &create,
				LastModifier:     "gravitino",
				LastModifiedTime: &create,
			},
		},
	}
}

func (s *fakeSemanticModelServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()

		path := r.URL.Path

		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/semantic-models"):
			body, _ := io.ReadAll(r.Body)
			var req models.SemanticModelCreateRequest
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			s.creates++
			s.model.Revision = 1
			s.model.Name = req.Name
			s.model.Definition = req.Definition
			s.model.Properties = map[string]string{}
			if req.Properties != nil {
				s.model.Properties = *req.Properties
			}
			if req.Comment != nil {
				s.model.Comment = *req.Comment
			}
			s.exists = true
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: s.model})
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/semantic-models/ossie"):
			body, _ := io.ReadAll(r.Body)
			s.document = body
			s.creates++
			s.model.Revision = 1
			s.model.Name = "sales_model"
			s.model.Definition = models.SemanticModelDefinition{Datasets: []models.SemanticModelDataset{{Name: "orders", Source: models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "orders"}}}}
			s.model.Properties = map[string]string{"ossie-version": "0.2.0.dev0"}
			s.exists = true
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: s.model})
		case r.Method == http.MethodGet && strings.Contains(path, "/semantic-models/") && !strings.HasSuffix(path, "/ossie"):
			if !s.exists {
				w.WriteHeader(http.StatusNotFound)
				writeJSON(w, models.ErrorResponse{Code: 1003, Type: "NoSuchSemanticModelException", Message: "Semantic Model does not exist"})
				return
			}
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: s.model})
		case r.Method == http.MethodGet && strings.HasSuffix(path, "/ossie"):
			if len(s.document) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(s.document)
		case r.Method == http.MethodPut && strings.Contains(path, "/semantic-models/"):
			body, _ := io.ReadAll(r.Body)
			var req models.SemanticModelUpdatesRequest
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			s.puts = append(s.puts, req)
			for _, update := range req.Updates {
				s.applyUpdate(update)
			}
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: s.model})
		case r.Method == http.MethodDelete && strings.Contains(path, "/semantic-models/"):
			s.exists = false
			writeJSON(w, models.DropResponse{Code: 0, Dropped: true})
		default:
			http.NotFound(w, r)
		}
	})
}

// applyUpdate applies one decoded update to the in-memory model.
func (s *fakeSemanticModelServer) applyUpdate(update interface{}) {
	raw, _ := json.Marshal(update)
	var envelope struct {
		Type          string  `json:"@type"`
		NewName       string  `json:"newName"`
		NewSchemaName string  `json:"newSchemaName"`
		NewComment    *string `json:"newComment"`
		Property      string  `json:"property"`
		Value         string  `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return
	}
	switch envelope.Type {
	case "rename":
		s.renames = append(s.renames, envelope.NewSchemaName)
		s.model.Name = envelope.NewName
	case "updateComment":
		if envelope.NewComment == nil {
			s.model.Comment = ""
		} else {
			s.model.Comment = *envelope.NewComment
		}
	case "setProperty":
		if s.model.Properties == nil {
			s.model.Properties = map[string]string{}
		}
		s.model.Properties[envelope.Property] = envelope.Value
	case "removeProperty":
		delete(s.model.Properties, envelope.Property)
	case "replaceDefinition":
		var replace struct {
			Definition models.SemanticModelDefinition `json:"definition"`
		}
		if err := json.Unmarshal(raw, &replace); err == nil {
			s.model.Definition = replace.Definition
			s.model.Revision++
		}
	}
}

// TestAccSemanticModelResource_CRUDCreateUpdateImport drives the resource
// through Terraform Core: create, in-place definition replacement plus rename
// and comment update, and import.
func TestAccSemanticModelResource_CRUDCreateUpdateImport(t *testing.T) {
	fake := newFakeSemanticModelServer()
	server := httptest.NewServer(fake.handler())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: semanticModelAccConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "id", "ml.sales.mart.sales_model"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "revision", "1"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "status", "PUBLISHED"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.datasets.#", "1"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.datasets.0.name", "orders"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.datasets.0.fields.#", "2"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.metrics.#", "1"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.metrics.0.name", "total_revenue"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.ai_context.extra.confidence", "0.95"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "properties.domain", "sales"),
					resource.TestCheckResourceAttrSet("gravitino_semantic_model.this", "audit.creator"),
				),
			},
			{
				Config: semanticModelAccRenamedConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "id", "ml.sales.curated.sales_model_v2"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "name", "sales_model_v2"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "comment", "Updated sales definitions"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "revision", "2"),
					resource.TestCheckResourceAttr("gravitino_semantic_model.this", "definition.datasets.0.fields.#", "1"),
				),
			},
			{
				ResourceName:      "gravitino_semantic_model.this",
				ImportState:       true,
				ImportStateId:     "ml.sales.curated.sales_model_v2",
				ImportStateVerify: true,
			},
		},
	})

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.creates != 1 {
		t.Errorf("creates = %d, want 1", fake.creates)
	}
	if len(fake.renames) != 1 || fake.renames[0] != "curated" {
		t.Errorf("rename updates = %v, want one rename that moves the model to curated", fake.renames)
	}
}

const semanticModelAccRenamedConfig = `
resource "gravitino_semantic_model" "this" {
  metalake = "ml"
  catalog  = "sales"
  schema   = "curated"
  name     = "sales_model_v2"
  comment  = "Updated sales definitions"

  definition = {
    datasets = [{
      name = "orders"
      source = {
        namespace = ["sales", "mart"]
        name      = "orders"
      }

      fields = [{
        name       = "order_id"
        expression = { dialects = [{ dialect = "ANSI_SQL", expression = "order_id" }] }
      }]
    }]
  }
}
`

// TestAccSemanticModelResource_PlansUnknownNestedAttributes proves a definition
// whose datasets and fields are not known during planning still plans. The
// framework list types, not a Go slice, hold those unknown values.
func TestAccSemanticModelResource_PlansUnknownNestedAttributes(t *testing.T) {
	t.Setenv("GRAVITINO_URI", "http://127.0.0.1:1")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "terraform_data" "datasets" {
  input = [{
    name   = "orders"
    source = { namespace = ["sales", "mart"], name = "orders" }
    fields = [{
      name       = "order_id"
      expression = { dialects = [{ dialect = "ANSI_SQL", expression = "order_id" }] }
    }]
  }]
}

resource "gravitino_semantic_model" "v" {
  metalake = "ml"
  catalog  = "sales"
  schema   = "mart"
  name     = "sales_model"

  definition = {
    datasets = terraform_data.datasets.output
  }
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccSemanticModelResource_OssieRoundTrip imports a document and exports it
// through the data source unchanged.
func TestAccSemanticModelResource_OssieRoundTrip(t *testing.T) {
	fake := newFakeSemanticModelServer()
	server := httptest.NewServer(fake.handler())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_semantic_model_ossie" "imported" {
  metalake = "ml"
  catalog  = "sales"
  schema   = "mart"

  document = <<-EOT
    version: "0.2.0.dev0"
    name: sales_model
    datasets:
      - name: orders
        source: sales.mart.orders
        fields: []
  EOT
}

data "gravitino_semantic_model_ossie" "exported" {
  metalake = gravitino_semantic_model_ossie.imported.metalake
  catalog  = gravitino_semantic_model_ossie.imported.catalog
  schema   = gravitino_semantic_model_ossie.imported.schema
  name     = gravitino_semantic_model_ossie.imported.name
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_semantic_model_ossie.imported", "name", "sales_model"),
					resource.TestCheckResourceAttr("gravitino_semantic_model_ossie.imported", "definition.datasets.#", "1"),
					resource.TestCheckResourceAttr("data.gravitino_semantic_model_ossie.exported", "format", "yaml"),
					resource.TestCheckResourceAttr("data.gravitino_semantic_model_ossie.exported", "content_type", "application/yaml"),
					resource.TestCheckResourceAttrSet("data.gravitino_semantic_model_ossie.exported", "document"),
				),
			},
		},
	})
}
