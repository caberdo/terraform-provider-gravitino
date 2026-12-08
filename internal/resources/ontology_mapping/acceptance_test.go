package ontology_mapping_test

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

func ontologyMappingTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

const mappingPath = "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings"

// fakeMappingServer keeps one mapping in memory and implements the endpoints
// ontologies.yaml documents for ontology mappings. Every mapping endpoint is
// only served under the full catalog/schema/semantic-model path, so a request
// that loses its scope fails the test.
type fakeMappingServer struct {
	mu            sync.Mutex
	mapping       models.OntologyMapping
	exists        bool
	ossieDocument string
}

func newFakeMappingServer() *fakeMappingServer {
	return &fakeMappingServer{}
}

func (f *fakeMappingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

	path := r.URL.Path
	switch {
	case path == "/api/version":
		fmt.Fprint(w, `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`)
		return
	case r.Method == http.MethodGet && path == mappingPath:
		if !f.exists {
			break
		}
		fmt.Fprintf(w, `{"code":0,"identifiers":[{"namespace":["ml","flights","aviation","Flights"],"name":%q}]}`, f.mapping.Name)
		return
	case r.Method == http.MethodPost && path == mappingPath:
		var req models.OntologyMappingCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mapping = models.OntologyMapping{
			Name:       req.Name,
			Comment:    req.Comment,
			Definition: req.Definition,
			Properties: req.Properties,
			Ontology:   req.Ontology,
			Audit:      fakeMappingAudit(),
		}
		f.exists = true
		f.writeMapping(w)
		return
	case r.Method == http.MethodPost && path == mappingPath+"/ossie":
		body, _ := io.ReadAll(r.Body)
		f.ossieDocument = string(body)
		f.mapping = models.OntologyMapping{
			Name: "runway_mapping",
			Definition: models.OntologyMappingDefinition{
				ConceptMappings: []models.OntologyConceptMapping{{Concept: "Runway", ObjectMappings: []models.OntologyObjectMapping{{Concept: "Runway", Expression: stringPtr("RUNWAY.id")}}}},
			},
			Properties: map[string]string{},
			Ontology:   "Flights",
			Audit:      fakeMappingAudit(),
		}
		f.exists = true
		f.writeMapping(w)
		return
	case r.Method == http.MethodGet && strings.HasPrefix(path, mappingPath+"/") && strings.HasSuffix(path, "/ossie"):
		w.Header().Set("Content-Type", "application/yaml")
		if f.ossieDocument == "" {
			f.ossieDocument = "version: 0.3.0.dev0\nname: runway_mapping\n"
		}
		fmt.Fprint(w, f.ossieDocument)
		return
	}

	if !f.exists || path != mappingPath+"/"+f.mapping.Name {
		if r.Method == http.MethodDelete {
			fmt.Fprint(w, `{"code": 0, "dropped": false}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code": 1003, "type": "NoSuchOntologyMappingException", "message": "no such mapping"}`)
		return
	}

	switch r.Method {
	case http.MethodGet:
		f.writeMapping(w)
	case http.MethodDelete:
		f.exists = false
		fmt.Fprint(w, `{"code": 0, "dropped": true}`)
	case http.MethodPut:
		var req models.OntologyMappingUpdatesRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.applyUpdates(req.Updates)
		f.writeMapping(w)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprint(w, `{"code": 1000, "type": "RESTException", "message": "unsupported method"}`)
	}
}

func (f *fakeMappingServer) applyUpdates(updates []interface{}) {
	for _, raw := range updates {
		encoded, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		var update struct {
			Type       string                           `json:"@type"`
			NewName    string                           `json:"newName"`
			NewComment *string                          `json:"newComment"`
			Property   string                           `json:"property"`
			Value      string                           `json:"value"`
			Definition models.OntologyMappingDefinition `json:"definition"`
		}
		if err := json.Unmarshal(encoded, &update); err != nil {
			continue
		}
		switch update.Type {
		case "rename":
			f.mapping.Name = update.NewName
		case "updateComment":
			f.mapping.Comment = update.NewComment
		case "setProperty":
			if f.mapping.Properties == nil {
				f.mapping.Properties = map[string]string{}
			}
			f.mapping.Properties[update.Property] = update.Value
		case "removeProperty":
			delete(f.mapping.Properties, update.Property)
		case "replaceDefinition":
			f.mapping.Definition = update.Definition
		}
	}
}

func (f *fakeMappingServer) writeMapping(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(models.OntologyMappingResponse{Code: 0, OntologyMapping: f.mapping})
}

func fakeMappingAudit() *models.Audit {
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	return &models.Audit{Creator: "user", CreateTime: &created}
}

// TestAccOntologyMappingResource drives create, in-place updates, refresh and
// destroy through Terraform Core against the stateful mock. The mock only
// answers under the configured catalog/schema/semantic model, so the test also
// proves the mapping keeps its scope.
func TestAccOntologyMappingResource(t *testing.T) {
	server := httptest.NewServer(newFakeMappingServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyMappingTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology_mapping" "this" {
  metalake       = "ml"
  catalog        = "flights"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "runway_mapping"
  ontology       = "Flights"
  comment        = "Runway mapping"
  properties     = { team = "flights" }

  definition = {
    concept_mappings = [
      {
        concept = "Runway"
        object_mappings = [
          {
            concept            = "Runway"
            referent_mappings = jsonencode([
              { relationship = "airport", referentMappings = [{ relationship = "code", expression = "RUNWAY.airport_code" }] }
            ])
          }
        ]
        link_mappings = [
          {
            relationship = "length"
            object_mapping = {
              concept = "Runway"
              expression = "RUNWAY.id"
            }
            children = jsonencode([
              { relationship = "length", objectMapping = { concept = "RunwayLength", expression = "RUNWAY.length" } }
            ])
          }
        ]
      }
    ]

    nonportable_extensions = [
      { vendor_name = "vendor", data = { flag = jsonencode(true) } }
    ]
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "id", "ml.flights.aviation.Flights.runway_mapping"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "semantic_model", "Flights"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "ontology", "Flights"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "definition.concept_mappings.0.concept", "Runway"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "definition.concept_mappings.0.object_mappings.0.concept", "Runway"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "definition.nonportable_extensions.0.vendor_name", "vendor"),
					resource.TestCheckResourceAttrSet("gravitino_ontology_mapping.this", "audit.creator"),
				),
			},
			{
				Config: `
resource "gravitino_ontology_mapping" "this" {
  metalake       = "ml"
  catalog        = "flights"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "runway_mapping_v2"
  ontology       = "Flights"
  comment        = "Updated comment"
  properties     = { team = "analytics", region = "eu" }

  definition = {
    concept_mappings = [
      { concept = "Runway", object_mappings = [{ concept = "Runway", expression = "RUNWAY.id" }] }
    ]
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "id", "ml.flights.aviation.Flights.runway_mapping_v2"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "comment", "Updated comment"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "properties.team", "analytics"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "properties.region", "eu"),
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "definition.concept_mappings.0.object_mappings.0.expression", "RUNWAY.id"),
				),
			},
		},
	})
}

// TestAccOntologyMappingResource_PlansUnknownNestedAttributes proves a mapping
// imported from an Ossie document plans: the definition is only known after
// apply, and the mapping stays listed under its semantic model.
func TestAccOntologyMappingResource_PlansUnknownNestedAttributes(t *testing.T) {
	server := httptest.NewServer(newFakeMappingServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyMappingTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology_mapping" "this" {
  metalake       = "ml"
  catalog        = "flights"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "runway_mapping"
  ontology       = "Flights"

  ossie_document = <<-YAML
    version: 0.3.0.dev0
    name: runway_mapping
    ontology_ref:
      name: Flights
  YAML
}

data "gravitino_ontology_mapping_ossie" "export" {
  metalake       = gravitino_ontology_mapping.this.metalake
  catalog        = gravitino_ontology_mapping.this.catalog
  schema         = gravitino_ontology_mapping.this.schema
  semantic_model = gravitino_ontology_mapping.this.semantic_model
  mapping        = gravitino_ontology_mapping.this.name
}

data "gravitino_ontology_mappings" "all" {
  metalake       = gravitino_ontology_mapping.this.metalake
  catalog        = gravitino_ontology_mapping.this.catalog
  schema         = gravitino_ontology_mapping.this.schema
  semantic_model = gravitino_ontology_mapping.this.semantic_model
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_ontology_mapping.this", "definition.concept_mappings.0.concept", "Runway"),
					resource.TestMatchResourceAttr("data.gravitino_ontology_mapping_ossie.export", "document", regexp.MustCompile(`(?s)name: runway_mapping`)),
					resource.TestCheckResourceAttr("data.gravitino_ontology_mappings.all", "mappings.#", "1"),
					resource.TestCheckResourceAttr("data.gravitino_ontology_mappings.all", "mappings.0.semantic_model", "Flights"),
					resource.TestCheckResourceAttr("data.gravitino_ontology_mappings.all", "mappings.0.name", "runway_mapping"),
				),
			},
		},
	})
}

// TestAccOntologyMappingResource_Import covers import of a natively created
// mapping; the Ossie attributes are absent so ImportStateVerify can compare the
// states.
func TestAccOntologyMappingResource_Import(t *testing.T) {
	server := httptest.NewServer(newFakeMappingServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ontologyMappingTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology_mapping" "this" {
  metalake       = "ml"
  catalog        = "flights"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "runway_mapping"
  ontology       = "Flights"

  definition = {
    concept_mappings = [{ concept = "Runway", object_mappings = [{ concept = "Runway", expression = "RUNWAY.id" }] }]
  }
}
`,
			},
			{
				ResourceName:            "gravitino_ontology_mapping.this",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ossie_document"},
			},
		},
	})
}

// TestAccOntologyMappingResource_RejectsOlderServer proves the whole chain end
// to end: provider Configure records the 1.3.1 version and the create fails with
// the version diagnostic.
func TestAccOntologyMappingResource_RejectsOlderServer(t *testing.T) {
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
		ProtoV6ProviderFactories: ontologyMappingTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_ontology_mapping" "this" {
  metalake       = "ml"
  catalog        = "flights"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "runway_mapping"
  ontology       = "Flights"

  definition = {
    concept_mappings = [{ concept = "Runway", object_mappings = [{ concept = "Runway", expression = "RUNWAY.id" }] }]
  }
}
`,
				ExpectError: regexp.MustCompile(`requires Gravitino >= 2\.0\.0`),
			},
		},
	})
}
