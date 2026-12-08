package ontology_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	dsontology "github.com/gravitino/terraform-provider-gravitino/internal/datasources/ontology"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// testDefinition exercises every documented field of
// ontologies.yaml#/OntologyDefinition.
func testDefinition() models.OntologyDefinition {
	return models.OntologyDefinition{
		AIContext:   json.RawMessage(`"Sales concepts"`),
		Prefixes:    map[string]string{"ex": "https://example.com/"},
		Requires:    []string{"COUNT[Customer] > 0"},
		Annotations: map[string]json.RawMessage{"decimal": json.RawMessage(`1.234567890123456789`)},
		Ontology: []models.OntologyConcept{
			{
				Concept:     "Customer",
				Type:        models.OntologyConceptTypeEntity,
				Description: strPtr("A customer"),
				IdentifyBy:  []string{"id"},
				Relationships: []models.OntologyRelationship{
					{
						Name:       "id",
						Roles:      []models.OntologyRole{{Concept: "CustomerId", Name: strPtr("customer")}},
						Verbalizes: []string{"{Customer} is identified by {CustomerId}"},
					},
				},
			},
		},
	}
}

func testResponse(name string) string {
	create, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	response := map[string]any{
		"code": 0,
		"ontology": models.Ontology{
			Name:       name,
			Comment:    strPtr("Sales ontology"),
			Definition: testDefinition(),
			Properties: map[string]string{"team": "sales"},
			Audit:      &models.Audit{Creator: "gravitino", CreateTime: &create},
		},
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func strPtr(value string) *string { return &value }

func schemaOf(t *testing.T, d datasource.DataSource) dsschema.Schema {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	return resp.Schema
}

func readConfig(t *testing.T, s dsschema.Schema, model any) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	obj, diags := types.ObjectValueFrom(ctx, s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build the config: %v", diags)
	}
	raw, err := obj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert the config: %v", err)
	}
	return tfsdk.Config{Schema: s, Raw: raw}
}

func newOntologyDataSource(t *testing.T, url string) *dsontology.OntologyDataSource {
	t.Helper()
	c, err := client.New(url, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	d := dsontology.NewOntologyDataSource().(*dsontology.OntologyDataSource)
	d.SetClient(c)
	return d
}

func TestOntologyDataSources_Metadata(t *testing.T) {
	cases := map[string]datasource.DataSource{
		"gravitino_ontologies":     dsontology.NewOntologiesDataSource(),
		"gravitino_ontology":       dsontology.NewOntologyDataSource(),
		"gravitino_ontology_ossie": dsontology.NewOntologyOssieDataSource(),
	}
	for want, d := range cases {
		resp := &datasource.MetadataResponse{}
		d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
		if resp.TypeName != want {
			t.Errorf("type name = %q, want %q", resp.TypeName, want)
		}
	}
}

func TestOntologyDataSources_Schema(t *testing.T) {
	get := schemaOf(t, dsontology.NewOntologyDataSource())
	modeltest.AssertSchemaMatches(t, dsontology.OntologyDataSourceModel{}, get.Attributes, get.Blocks)
	definition := get.Attributes["definition"].(dsschema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyDefinitionTFSDK{}, modeltest.Keys(definition.Attributes))
	concepts := definition.Attributes["ontology"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyConceptTFSDK{}, modeltest.Keys(concepts.NestedObject.Attributes))
	relationships := concepts.NestedObject.Attributes["relationships"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyRelationshipTFSDK{}, modeltest.Keys(relationships.NestedObject.Attributes))
	roles := relationships.NestedObject.Attributes["roles"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyRoleTFSDK{}, modeltest.Keys(roles.NestedObject.Attributes))

	list := schemaOf(t, dsontology.NewOntologiesDataSource())
	modeltest.AssertSchemaMatches(t, dsontology.OntologiesDataSourceModel{}, list.Attributes, list.Blocks)

	ossie := schemaOf(t, dsontology.NewOntologyOssieDataSource())
	modeltest.AssertSchemaMatches(t, dsontology.OntologyOssieDataSourceModel{}, ossie.Attributes, ossie.Blocks)
	if _, ok := ossie.Attributes["format"].(dsschema.StringAttribute); !ok {
		t.Fatalf("format attribute = %T", ossie.Attributes["format"])
	}
}

func TestOntologyDataSource_Read(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/metalakes/ml/ontologies/Sales" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(testResponse("Sales")))
	}))
	defer server.Close()

	d := newOntologyDataSource(t, server.URL)
	s := schemaOf(t, d)
	config := dsontology.OntologyDataSourceModel{
		Metalake:   types.StringValue("ml"),
		Name:       types.StringValue("Sales"),
		Comment:    types.StringNull(),
		Properties: types.MapNull(types.StringType),
		Definition: types.ObjectNull(models.OntologyDefinitionAttrTypes()),
		Audit:      types.ObjectNull(models.AuditAttrTypes),
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsontology.OntologyDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Name.ValueString() != "Sales" || state.Comment.ValueString() != "Sales ontology" {
		t.Fatalf("unexpected state: %v", state)
	}
	if state.Audit.IsNull() || state.Properties.IsNull() {
		t.Fatal("audit and properties must be populated")
	}
	var definition models.OntologyDefinitionTFSDK
	if diags := state.Definition.As(context.Background(), &definition, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("failed to decode the definition: %v", diags)
	}
	if definition.AIContext.ValueString() != `"Sales concepts"` {
		t.Fatalf("unexpected ai_context: %v", definition.AIContext)
	}
}

func TestOntologyDataSource_ReadNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code": 1003, "type": "NoSuchOntologyException", "message": "no such ontology"}`))
	}))
	defer server.Close()

	d := newOntologyDataSource(t, server.URL)
	s := schemaOf(t, d)
	config := dsontology.OntologyDataSourceModel{
		Metalake:   types.StringValue("ml"),
		Name:       types.StringValue("gone"),
		Properties: types.MapNull(types.StringType),
		Definition: types.ObjectNull(models.OntologyDefinitionAttrTypes()),
		Audit:      types.ObjectNull(models.AuditAttrTypes),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a 404 to produce an error diagnostic")
	}
}

func TestOntologiesDataSource_Read(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/ontologies" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(`{"code": 0, "names": ["Sales", "Flights"]}`))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsontology.NewOntologiesDataSource().(*dsontology.OntologiesDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsontology.OntologiesDataSourceModel{
		Metalake: types.StringValue("ml"),
		Names:    types.ListNull(types.StringType),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsontology.OntologiesDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Names.Elements()) != 2 {
		t.Fatalf("unexpected names: %v", state.Names)
	}
}

// TestOntologyOssieDataSource_Read proves the export is returned verbatim and
// requested with the media type of the chosen format.
func TestOntologyOssieDataSource_Read(t *testing.T) {
	document := "version: 0.3.0.dev0\nname: Sales\nontology:\n- concept: Customer\n  type: EntityType\n"

	var accept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/ontologies/Sales/ossie" {
			http.NotFound(w, r)
			return
		}
		accept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(document))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsontology.NewOntologyOssieDataSource().(*dsontology.OntologyOssieDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsontology.OntologyOssieDataSourceModel{
		Metalake: types.StringValue("ml"),
		Ontology: types.StringValue("Sales"),
		Format:   types.StringValue(models.OssieFormatYAML),
		Document: types.StringNull(),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsontology.OntologyOssieDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Document.ValueString() != document {
		t.Fatalf("the document was re-encoded:\n want %q\n  got %q", document, state.Document.ValueString())
	}
	if accept != "application/yaml" {
		t.Fatalf("Accept = %q, want application/yaml", accept)
	}
	if state.Format.ValueString() != models.OssieFormatYAML {
		t.Fatalf("unexpected format: %v", state.Format)
	}
}

func TestOntologyOssieDataSource_DefaultsToYAML(t *testing.T) {
	document := "version: 0.3.0.dev0\nname: Sales\n"
	var accept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		_, _ = w.Write([]byte(document))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsontology.NewOntologyOssieDataSource().(*dsontology.OntologyOssieDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsontology.OntologyOssieDataSourceModel{
		Metalake: types.StringValue("ml"),
		Ontology: types.StringValue("Sales"),
		Format:   types.StringUnknown(),
		Document: types.StringNull(),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if accept != "application/yaml" {
		t.Fatalf("Accept = %q, want application/yaml", accept)
	}
}

func TestOntologyDataSource_RejectsOlderServer(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1"}}`))
			return
		}
		calls++
		_, _ = w.Write([]byte(testResponse("Sales")))
	}))
	defer server.Close()

	d := newOntologyDataSource(t, server.URL)
	if err := d.Client.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("failed to detect the server version: %v", err)
	}
	s := schemaOf(t, d)
	config := dsontology.OntologyDataSourceModel{
		Metalake:   types.StringValue("ml"),
		Name:       types.StringValue("Sales"),
		Properties: types.MapNull(types.StringType),
		Definition: types.ObjectNull(models.OntologyDefinitionAttrTypes()),
		Audit:      types.ObjectNull(models.AuditAttrTypes),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version-gate diagnostic on a 1.3.1 server")
	}
	if calls != 0 {
		t.Fatalf("expected no ontology API call, got %d", calls)
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "requires Gravitino >= 2.0.0") {
		t.Fatalf("unexpected diagnostic detail: %q", resp.Diagnostics[0].Detail())
	}
}
