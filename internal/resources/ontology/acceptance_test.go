package ontology_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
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

func ontologyTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

// fakeOntologyServer keeps one ontology and its last imported Ossie document in
// memory and implements the endpoints ontologies.yaml documents for ontologies.
type fakeOntologyServer struct {
	mu            sync.Mutex
	ontology      models.Ontology
	exists        bool
	ossieDocument string
}

func newFakeOntologyServer() *fakeOntologyServer {
	return &fakeOntologyServer{}
}

func (f *fakeOntologyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

	path := r.URL.Path
	switch {
	case path == "/api/version":
		fmt.Fprint(w, `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`)
		return
	case r.Method == http.MethodGet && path == "/api/metalakes/ml/ontologies":
		fmt.Fprintf(w, `{"code":0,"names":[%q]}`, f.ontology.Name)
		return
	case r.Method == http.MethodPost && path == "/api/metalakes/ml/ontologies":
		var req models.OntologyCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.ontology = models.Ontology{
			Name:       req.Name,
			Comment:    req.Comment,
			Definition: req.Definition,
			Properties: req.Properties,
			Audit:      fakeOntologyAudit(),
		}
		f.exists = true
		f.writeOntology(w)
		return
	case r.Method == http.MethodPost && path == "/api/metalakes/ml/ontologies/ossie":
		document := readBody(r)
		f.ossieDocument = document
		f.ontology = models.Ontology{
			Name: "Sales",
			Definition: models.OntologyDefinition{
				Ontology: []models.OntologyConcept{{Concept: "Customer", Type: models.OntologyConceptTypeEntity}},
			},
			Properties: map[string]string{},
			Audit:      fakeOntologyAudit(),
		}
		f.exists = true
		f.writeOntology(w)
		return
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/ossie"):
		w.Header().Set("Content-Type", "application/yaml")
		if f.ossieDocument == "" {
			f.ossieDocument = "version: 0.3.0.dev0\nname: Sales\nontology:\n- concept: Customer\n  type: EntityType\n"
		}
		fmt.Fprint(w, f.ossieDocument)
		return
	}

	if !f.exists || path != "/api/metalakes/ml/ontologies/"+f.ontology.Name {
		if r.Method == http.MethodDelete {
			fmt.Fprint(w, `{"code": 0, "dropped": false}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code": 1003, "type": "NoSuchOntologyException", "message": "no such ontology"}`)
		return
	}

	switch r.Method {
	case http.MethodGet:
		f.writeOntology(w)
	case http.MethodDelete:
		f.exists = false
		fmt.Fprint(w, `{"code": 0, "dropped": true}`)
	case http.MethodPut:
		var req models.OntologyUpdatesRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.applyUpdates(req.Updates)
		f.writeOntology(w)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprint(w, `{"code": 1000, "type": "RESTException", "message": "unsupported method"}`)
	}
}

func readBody(r *http.Request) string {
	body, _ := io.ReadAll(r.Body)
	return string(body)
}

// applyUpdates decodes the polymorphic updates array by its @type discriminator.
func (f *fakeOntologyServer) applyUpdates(updates []interface{}) {
	for _, raw := range updates {
		encoded, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		var update struct {
			Type       string                    `json:"@type"`
			NewName    string                    `json:"newName"`
			NewComment *string                   `json:"newComment"`
			Property   string                    `json:"property"`
			Value      string                    `json:"value"`
			Definition models.OntologyDefinition `json:"definition"`
		}
		if err := json.Unmarshal(encoded, &update); err != nil {
			continue
		}
		switch update.Type {
		case "rename":
			f.ontology.Name = update.NewName
		case "updateComment":
			f.ontology.Comment = update.NewComment
		case "setProperty":
			if f.ontology.Properties == nil {
				f.ontology.Properties = map[string]string{}
			}
			f.ontology.Properties[update.Property] = update.Value
		case "removeProperty":
			delete(f.ontology.Properties, update.Property)
		case "replaceDefinition":
			f.ontology.Definition = update.Definition
		}
	}
}

func (f *fakeOntologyServer) writeOntology(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(models.OntologyResponse{Code: 0, Ontology: f.ontology})
}

func fakeOntologyAudit() *models.Audit {
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	return &models.Audit{Creator: "user", CreateTime: &created}
}

// TestAccOntologyResource drives create, in-place updates, refresh and destroy
// through Terraform Core against the stateful mock.
func TestAccOntologyResource(t *testing.T) {
	server := httptest.NewServer(newFakeOntologyServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake   = "ml"
  name       = "Sales"
  comment    = "Sales ontology"
  properties = { team = "sales" }

  definition = {
    ai_context = jsonencode({ summary = "Sales concepts" })
    prefixes   = { ex = "https://example.com/" }
    requires   = ["COUNT[Customer] > 0"]

    annotations = {
      owner   = jsonencode("data-platform")
      decimal = jsonencode(1.25)
    }

    ontology = [
      {
        concept     = "Customer"
        type        = "EntityType"
        description = "A customer"
        identify_by = ["id"]
        relationships = [
          {
            name         = "id"
            multiplicity = "OneToOne"
            verbalizes   = ["{Customer} is identified by {CustomerId}"]
            roles        = [{ concept = "CustomerId" }]
          }
        ]
      },
      {
        concept = "CustomerId"
        type    = "ValueType"
        extends = ["String"]
      }
    ]
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology.this", "id", "ml.Sales"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "comment", "Sales ontology"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "properties.team", "sales"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.concept", "Customer"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.type", "EntityType"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.relationships.0.name", "id"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.relationships.0.roles.0.concept", "CustomerId"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.1.concept", "CustomerId"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ai_context", `{"summary":"Sales concepts"}`),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.annotations.owner", `"data-platform"`),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.annotations.decimal", `1.25`),
					resource.TestCheckResourceAttrSet("gravitino_ontology.this", "audit.creator"),
				),
			},
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake   = "ml"
  name       = "SalesV2"
  comment    = "Updated comment"
  properties = { team = "analytics", region = "eu" }

  definition = {
    requires = ["COUNT[Customer] > 0"]
    ontology = [
      { concept = "Customer", type = "EntityType" },
      { concept = "CustomerId", type = "ValueType" },
      { concept = "Order", type = "EntityType" },
    ]
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology.this", "id", "ml.SalesV2"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "comment", "Updated comment"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "properties.team", "analytics"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "properties.region", "eu"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.2.concept", "Order"),
				),
			},
		},
	})
}

// TestAccOntologyResource_PlansUnknownNestedAttributes proves an ontology
// imported from an Ossie document plans: the definition is only known after
// apply, and the nested block travels through the plan as a framework value.
func TestAccOntologyResource_PlansUnknownNestedAttributes(t *testing.T) {
	server := httptest.NewServer(newFakeOntologyServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake = "ml"
  name     = "Sales"

  ossie_document = <<-YAML
    version: 0.3.0.dev0
    name: Sales
    ontology:
    - concept: Customer
      type: EntityType
  YAML
}

data "gravitino_ontology_ossie" "export" {
  metalake = gravitino_ontology.this.metalake
  ontology = gravitino_ontology.this.name
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.concept", "Customer"),
					resource.TestCheckResourceAttr("gravitino_ontology.this", "definition.ontology.0.type", "EntityType"),
					resource.TestMatchResourceAttr("data.gravitino_ontology_ossie.export", "document", regexp.MustCompile(`(?s)name: Sales`)),
					resource.TestCheckResourceAttr("data.gravitino_ontology_ossie.export", "format", "yaml"),
				),
			},
		},
	})
}

// TestAccOntologyResource_Import covers import of a natively created ontology;
// the Ossie attributes are deliberately absent so ImportStateVerify can compare
// state with the imported resource.
func TestAccOntologyResource_Import(t *testing.T) {
	server := httptest.NewServer(newFakeOntologyServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake = "ml"
  name     = "Sales"

  definition = {
    ontology = [{ concept = "Customer", type = "EntityType" }]
  }
}
`,
			},
			{
				ResourceName:      "gravitino_ontology.this",
				ImportState:       true,
				ImportStateVerify: true,
				// The import ID carries no Ossie document.
				ImportStateVerifyIgnore: []string{"ossie_document"},
			},
		},
	})
}

// TestAccOntologiesDataSource lists the ontologies of the metalake.
func TestAccOntologiesDataSource(t *testing.T) {
	server := httptest.NewServer(newFakeOntologyServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake = "ml"
  name     = "Sales"

  definition = {
    ontology = [{ concept = "Customer", type = "EntityType" }]
  }
}

data "gravitino_ontologies" "all" {
  metalake = gravitino_ontology.this.metalake
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.gravitino_ontologies.all", "names.#", "1"),
					resource.TestCheckResourceAttr("data.gravitino_ontologies.all", "names.0", "Sales"),
				),
			},
		},
	})
}

// TestAccOntologyResource_RejectsOlderServer proves the whole chain end to end:
// provider Configure records the 1.3.1 version and the create fails with the
// version diagnostic.
func TestAccOntologyResource_RejectsOlderServer(t *testing.T) {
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
		ProtoV6ProviderFactories: ontologyTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology" "this" {
  metalake = "ml"
  name     = "Sales"

  definition = {
    ontology = [{ concept = "Customer", type = "EntityType" }]
  }
}
`,
				ExpectError: regexp.MustCompile(`requires Gravitino >= 2\.0\.0`),
			},
		},
	})
}
