package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// ontologyTestServer records the requests it receives and answers with the
// configured handler.
func ontologyTestServer(t *testing.T, handler func(*http.Request, []byte) (int, string, string)) (*Client, *[]recordedOntologyRequest) {
	t.Helper()

	recorded := make([]recordedOntologyRequest, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		recorded = append(recorded, recordedOntologyRequest{
			Method:      r.Method,
			Path:        r.URL.Path,
			Query:       r.URL.RawQuery,
			RawBody:     raw,
			ContentType: r.Header.Get("Content-Type"),
			Accept:      r.Header.Get("Accept"),
		})
		status, contentType, body := handler(r, raw)
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	return c, &recorded
}

type recordedOntologyRequest struct {
	Method      string
	Path        string
	Query       string
	RawBody     []byte
	ContentType string
	Accept      string
}

func jsonHandler(body string) func(*http.Request, []byte) (int, string, string) {
	return func(*http.Request, []byte) (int, string, string) {
		return http.StatusOK, "application/vnd.gravitino.v1+json", body
	}
}

func TestOntologyCRUDRequests(t *testing.T) {
	const response = `{"code": 0, "ontology": {"name": "Sales", "definition": {"ontology": [{"concept": "Customer", "type": "EntityType"}]}, "properties": {}}}`

	c, requests := ontologyTestServer(t, jsonHandler(response))
	ctx := context.Background()

	if _, err := c.ListOntologies(ctx, "ml"); err != nil {
		t.Fatalf("ListOntologies() error = %v", err)
	}
	createReq := &models.OntologyCreateRequest{
		Name: "Sales",
		Definition: models.OntologyDefinition{
			Ontology: []models.OntologyConcept{{Concept: "Customer", Type: models.OntologyConceptTypeEntity}},
		},
	}
	if _, err := c.CreateOntology(ctx, "ml", createReq); err != nil {
		t.Fatalf("CreateOntology() error = %v", err)
	}
	if _, err := c.GetOntology(ctx, "ml", "Sales"); err != nil {
		t.Fatalf("GetOntology() error = %v", err)
	}
	if _, err := c.UpdateOntology(ctx, "ml", "Sales", []interface{}{models.NewRenameOntologyRequest("SalesV2")}); err != nil {
		t.Fatalf("UpdateOntology() error = %v", err)
	}
	if _, err := c.DeleteOntology(ctx, "ml", "Sales"); err != nil {
		t.Fatalf("DeleteOntology() error = %v", err)
	}

	want := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/metalakes/ml/ontologies"},
		{http.MethodPost, "/api/metalakes/ml/ontologies"},
		{http.MethodGet, "/api/metalakes/ml/ontologies/Sales"},
		{http.MethodPut, "/api/metalakes/ml/ontologies/Sales"},
		{http.MethodDelete, "/api/metalakes/ml/ontologies/Sales"},
	}
	if len(*requests) != len(want) {
		t.Fatalf("requests = %d, want %d", len(*requests), len(want))
	}
	for i, expectation := range want {
		got := (*requests)[i]
		if got.Method != expectation.method || got.Path != expectation.path {
			t.Errorf("request %d = %s %s, want %s %s", i, got.Method, got.Path, expectation.method, expectation.path)
		}
	}

	var createBody map[string]any
	if err := json.Unmarshal((*requests)[1].RawBody, &createBody); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if createBody["name"] != "Sales" {
		t.Errorf("create body = %v", createBody)
	}
	var updateBody struct {
		Updates []map[string]any `json:"updates"`
	}
	if err := json.Unmarshal((*requests)[3].RawBody, &updateBody); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if len(updateBody.Updates) != 1 || updateBody.Updates[0]["@type"] != "rename" || updateBody.Updates[0]["newName"] != "SalesV2" {
		t.Errorf("update body = %s", (*requests)[3].RawBody)
	}
}

func TestOntologyMappingCRUDRequests(t *testing.T) {
	const response = `{"code": 0, "ontologyMapping": {"name": "runway_mapping", "ontology": "Flights", "definition": {"conceptMappings": []}, "properties": {}}}`

	c, requests := ontologyTestServer(t, jsonHandler(response))
	ctx := context.Background()

	if _, err := c.ListOntologyMappings(ctx, "ml", "flights", "aviation", "Flights"); err != nil {
		t.Fatalf("ListOntologyMappings() error = %v", err)
	}
	if _, err := c.ListOntologyMappingsByOntology(ctx, "ml", "Flights"); err != nil {
		t.Fatalf("ListOntologyMappingsByOntology() error = %v", err)
	}
	createReq := &models.OntologyMappingCreateRequest{
		Name:       "runway_mapping",
		Ontology:   "Flights",
		Definition: models.OntologyMappingDefinition{ConceptMappings: []models.OntologyConceptMapping{}},
	}
	if _, err := c.CreateOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", createReq); err != nil {
		t.Fatalf("CreateOntologyMapping() error = %v", err)
	}
	if _, err := c.GetOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", "runway_mapping"); err != nil {
		t.Fatalf("GetOntologyMapping() error = %v", err)
	}
	if _, err := c.UpdateOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", "runway_mapping", []interface{}{models.NewRenameOntologyMappingRequest("v2")}); err != nil {
		t.Fatalf("UpdateOntologyMapping() error = %v", err)
	}
	if _, err := c.DeleteOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", "runway_mapping"); err != nil {
		t.Fatalf("DeleteOntologyMapping() error = %v", err)
	}

	base := "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings"
	want := []struct {
		method string
		path   string
	}{
		{http.MethodGet, base},
		{http.MethodGet, "/api/metalakes/ml/ontologies/Flights/mappings"},
		{http.MethodPost, base},
		{http.MethodGet, base + "/runway_mapping"},
		{http.MethodPut, base + "/runway_mapping"},
		{http.MethodDelete, base + "/runway_mapping"},
	}
	if len(*requests) != len(want) {
		t.Fatalf("requests = %d, want %d", len(*requests), len(want))
	}
	for i, expectation := range want {
		got := (*requests)[i]
		if got.Method != expectation.method || got.Path != expectation.path {
			t.Errorf("request %d = %s %s, want %s %s", i, got.Method, got.Path, expectation.method, expectation.path)
		}
	}
}

func TestImportOntologySendsTheDocumentVerbatim(t *testing.T) {
	const yamlDocument = "version: 0.3.0.dev0\nname: Sales\nontology: []\n"
	const jsonDocument = `{"version":"0.3.0.dev0","name":"Sales","ontology":[]}`

	for _, tc := range []struct {
		name        string
		format      string
		document    string
		contentType string
	}{
		{name: "yaml", format: models.OssieFormatYAML, document: yamlDocument, contentType: "application/yaml"},
		{name: "json", format: models.OssieFormatJSON, document: jsonDocument, contentType: "application/json"},
	} {
		c, requests := ontologyTestServer(t, jsonHandler(`{"code":0,"ontology":{"name":"Sales","definition":{"ontology":[{"concept":"Customer","type":"EntityType"}]},"properties":{}}}`))
		result, err := c.ImportOntology(context.Background(), "ml", tc.format, []byte(tc.document))
		if err != nil {
			t.Fatalf("%s: ImportOntology() error = %v", tc.name, err)
		}
		if result.Ontology.Name != "Sales" {
			t.Fatalf("%s: unexpected response %v", tc.name, result)
		}
		request := (*requests)[0]
		if request.Path != "/api/metalakes/ml/ontologies/ossie" {
			t.Errorf("%s: path = %s", tc.name, request.Path)
		}
		if request.ContentType != tc.contentType {
			t.Errorf("%s: Content-Type = %q, want %q", tc.name, request.ContentType, tc.contentType)
		}
		if string(request.RawBody) != tc.document {
			t.Errorf("%s: the document was re-encoded: %q", tc.name, string(request.RawBody))
		}
	}
}

func TestExportOntologyReturnsTheDocumentVerbatim(t *testing.T) {
	const yamlDocument = "version: 0.3.0.dev0\nname: Sales\n"

	c, requests := ontologyTestServer(t, func(*http.Request, []byte) (int, string, string) {
		return http.StatusOK, "application/yaml", yamlDocument
	})

	document, err := c.ExportOntology(context.Background(), "ml", "Sales", models.OssieFormatYAML)
	if err != nil {
		t.Fatalf("ExportOntology() error = %v", err)
	}
	if document != yamlDocument {
		t.Fatalf("document = %q, want %q", document, yamlDocument)
	}
	request := (*requests)[0]
	if request.Path != "/api/metalakes/ml/ontologies/Sales/ossie" || request.Query != "format=yaml" {
		t.Errorf("unexpected request %s?%s", request.Path, request.Query)
	}
	if request.Accept != "application/yaml" {
		t.Errorf("Accept = %q", request.Accept)
	}
}

func TestImportAndExportOntologyMapping(t *testing.T) {
	const document = "version: 0.3.0.dev0\nname: runway_mapping\n"

	c, requests := ontologyTestServer(t, func(r *http.Request, _ []byte) (int, string, string) {
		if r.Method == http.MethodGet {
			return http.StatusOK, "application/json", `{"version":"0.3.0.dev0","name":"runway_mapping"}`
		}
		return http.StatusOK, "application/vnd.gravitino.v1+json", `{"code":0,"ontologyMapping":{"name":"runway_mapping","ontology":"Flights","definition":{"conceptMappings":[]},"properties":{}}}`
	})
	ctx := context.Background()

	if _, err := c.ImportOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", "yaml", []byte(document)); err != nil {
		t.Fatalf("ImportOntologyMapping() error = %v", err)
	}
	exported, err := c.ExportOntologyMapping(ctx, "ml", "flights", "aviation", "Flights", "runway_mapping", models.OssieFormatJSON)
	if err != nil {
		t.Fatalf("ExportOntologyMapping() error = %v", err)
	}
	if !strings.Contains(exported, "runway_mapping") {
		t.Fatalf("unexpected document %q", exported)
	}

	base := "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings"
	if (*requests)[0].Path != base+"/ossie" || string((*requests)[0].RawBody) != document {
		t.Errorf("unexpected import request %+v", (*requests)[0])
	}
	if (*requests)[1].Path != base+"/runway_mapping/ossie" || (*requests)[1].Query != "format=json" {
		t.Errorf("unexpected export request %+v", (*requests)[1])
	}
	if (*requests)[1].Accept != "application/json" {
		t.Errorf("Accept = %q", (*requests)[1].Accept)
	}
}

func TestOntologyRequestsSurfaceHTTPErrors(t *testing.T) {
	c, _ := ontologyTestServer(t, func(*http.Request, []byte) (int, string, string) {
		return http.StatusNotFound, "application/vnd.gravitino.v1+json", `{"code": 1003, "type": "NoSuchOntologyException", "message": "no such ontology"}`
	})
	ctx := context.Background()

	_, err := c.GetOntology(ctx, "ml", "missing")
	if err == nil || !IsNotFoundError(err) {
		t.Fatalf("GetOntology() error = %v, want a not-found error", err)
	}
	if _, err := c.ExportOntology(ctx, "ml", "missing", models.OssieFormatYAML); err == nil || !IsNotFoundError(err) {
		t.Fatalf("ExportOntology() error = %v, want a not-found error", err)
	}
	if _, err := c.ListOntologyMappingsByOntology(ctx, "ml", "missing"); err == nil || !IsNotFoundError(err) {
		t.Fatalf("ListOntologyMappingsByOntology() error = %v, want a not-found error", err)
	}
}
