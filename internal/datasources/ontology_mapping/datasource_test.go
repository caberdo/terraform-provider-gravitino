package ontology_mapping_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	dsmapping "github.com/gravitino/terraform-provider-gravitino/internal/datasources/ontology_mapping"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// testDefinition exercises every documented field of
// ontologies.yaml#/OntologyMappingDefinition, including the recursive parts.
func testDefinition() models.OntologyMappingDefinition {
	referents := []models.OntologyReferentMapping{
		{
			Relationship: "airport",
			ReferentMappings: []models.OntologyReferentMapping{
				{Relationship: "code", Expression: strPtr("RUNWAY.airport_code")},
			},
		},
	}
	return models.OntologyMappingDefinition{
		ConceptMappings: []models.OntologyConceptMapping{
			{
				Concept:        "Runway",
				ObjectMappings: []models.OntologyObjectMapping{{ReferentMappings: referents}},
				LinkMappings: []models.OntologyLinkMapping{
					{
						ObjectMapping: models.OntologyObjectMapping{ReferentMappings: referents},
						Relationship:  strPtr("length"),
						Children: []models.OntologyLinkMapping{
							{ObjectMapping: models.OntologyObjectMapping{Concept: "RunwayLength", Expression: strPtr("RUNWAY.length")}},
						},
					},
				},
			},
		},
		NonportableExtensions: []models.OntologyMappingExtension{
			{VendorName: "vendor", Data: map[string]json.RawMessage{"flag": json.RawMessage(`true`)}},
		},
	}
}

func testResponse(name, ontology string) string {
	create, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	response := map[string]any{
		"code": 0,
		"ontologyMapping": models.OntologyMapping{
			Name:       name,
			Comment:    strPtr("Runway mapping"),
			Definition: testDefinition(),
			Properties: map[string]string{"team": "flights"},
			Ontology:   ontology,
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

func TestOntologyMappingDataSources_Metadata(t *testing.T) {
	cases := map[string]datasource.DataSource{
		"gravitino_ontology_mappings":      dsmapping.NewOntologyMappingsDataSource(),
		"gravitino_ontology_mapping":       dsmapping.NewOntologyMappingDataSource(),
		"gravitino_ontology_mapping_ossie": dsmapping.NewOntologyMappingOssieDataSource(),
	}
	for want, d := range cases {
		resp := &datasource.MetadataResponse{}
		d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
		if resp.TypeName != want {
			t.Errorf("type name = %q, want %q", resp.TypeName, want)
		}
	}
}

func TestOntologyMappingDataSources_Schema(t *testing.T) {
	get := schemaOf(t, dsmapping.NewOntologyMappingDataSource())
	modeltest.AssertSchemaMatches(t, dsmapping.OntologyMappingDataSourceModel{}, get.Attributes, get.Blocks)

	definition := get.Attributes["definition"].(dsschema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyMappingDefinitionTFSDK{}, modeltest.Keys(definition.Attributes))
	conceptMappings := definition.Attributes["concept_mappings"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyConceptMappingTFSDK{}, modeltest.Keys(conceptMappings.NestedObject.Attributes))
	objectMappings := conceptMappings.NestedObject.Attributes["object_mappings"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyObjectMappingTFSDK{}, modeltest.Keys(objectMappings.NestedObject.Attributes))
	linkMappings := conceptMappings.NestedObject.Attributes["link_mappings"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyLinkMappingTFSDK{}, modeltest.Keys(linkMappings.NestedObject.Attributes))
	objectMapping := linkMappings.NestedObject.Attributes["object_mapping"].(dsschema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyObjectMappingTFSDK{}, modeltest.Keys(objectMapping.Attributes))
	extensions := definition.Attributes["nonportable_extensions"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyMappingExtensionTFSDK{}, modeltest.Keys(extensions.NestedObject.Attributes))

	list := schemaOf(t, dsmapping.NewOntologyMappingsDataSource())
	modeltest.AssertSchemaMatches(t, dsmapping.OntologyMappingsDataSourceModel{}, list.Attributes, list.Blocks)
	mappings := list.Attributes["mappings"].(dsschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, dsmapping.OntologyMappingSummaryTFSDK{}, modeltest.Keys(mappings.NestedObject.Attributes))

	ossie := schemaOf(t, dsmapping.NewOntologyMappingOssieDataSource())
	modeltest.AssertSchemaMatches(t, dsmapping.OntologyMappingOssieDataSourceModel{}, ossie.Attributes, ossie.Blocks)
}

func TestOntologyMappingDataSource_Read(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings/runway_mapping" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(testResponse("runway_mapping", "Flights")))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingDataSource().(*dsmapping.OntologyMappingDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringValue("aviation"),
		SemanticModel: types.StringValue("Flights"),
		Name:          types.StringValue("runway_mapping"),
		Ontology:      types.StringNull(),
		Comment:       types.StringNull(),
		Properties:    types.MapNull(types.StringType),
		Definition:    types.ObjectNull(models.OntologyMappingDefinitionAttrTypes()),
		Audit:         types.ObjectNull(models.AuditAttrTypes),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsmapping.OntologyMappingDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Ontology.ValueString() != "Flights" || state.Comment.ValueString() != "Runway mapping" {
		t.Fatalf("unexpected state: %v", state)
	}
	if state.Definition.IsNull() || state.Audit.IsNull() {
		t.Fatal("the definition and audit must be populated")
	}
	if !strings.Contains(state.Definition.String(), "Runway") {
		t.Fatalf("unexpected definition: %v", state.Definition)
	}
}

func TestOntologyMappingDataSource_ReadNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code": 1003, "type": "NoSuchOntologyMappingException", "message": "no such mapping"}`))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingDataSource().(*dsmapping.OntologyMappingDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringValue("aviation"),
		SemanticModel: types.StringValue("Flights"),
		Name:          types.StringValue("gone"),
		Properties:    types.MapNull(types.StringType),
		Definition:    types.ObjectNull(models.OntologyMappingDefinitionAttrTypes()),
		Audit:         types.ObjectNull(models.AuditAttrTypes),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a 404 to produce an error diagnostic")
	}
}

func TestOntologyMappingsDataSource_ReadBySemanticModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"code": 0, "identifiers": [
			{"namespace": ["ml", "flights", "aviation", "Flights"], "name": "runway_mapping"},
			{"namespace": ["ml", "flights", "aviation", "Flights"], "name": "aircraft_mapping"}
		]}`))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingsDataSource().(*dsmapping.OntologyMappingsDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingsDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Ontology:      types.StringNull(),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringValue("aviation"),
		SemanticModel: types.StringValue("Flights"),
		Mappings:      types.ListNull(types.ObjectType{AttrTypes: mappingSummaryAttrTypes()}),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsmapping.OntologyMappingsDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Mappings.Elements()) != 2 {
		t.Fatalf("unexpected mappings: %v", state.Mappings)
	}
	if !strings.Contains(state.Mappings.String(), "runway_mapping") {
		t.Fatalf("unexpected mappings: %v", state.Mappings)
	}
}

func TestOntologyMappingsDataSource_ReadByOntology(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/ontologies/Sales/mappings" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"code": 0, "identifiers": [
			{"namespace": ["ml", "flights", "aviation", "Flights"], "name": "runway_mapping"}
		]}`))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingsDataSource().(*dsmapping.OntologyMappingsDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingsDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Ontology:      types.StringValue("Sales"),
		Catalog:       types.StringNull(),
		Schema:        types.StringNull(),
		SemanticModel: types.StringNull(),
		Mappings:      types.ListNull(types.ObjectType{AttrTypes: mappingSummaryAttrTypes()}),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsmapping.OntologyMappingsDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	elements := state.Mappings.Elements()
	if len(elements) != 1 {
		t.Fatalf("unexpected mappings: %v", state.Mappings)
	}
	item, ok := elements[0].(types.Object)
	if !ok {
		t.Fatalf("mapping element = %T, want types.Object", elements[0])
	}
	attributes := item.Attributes()
	if attributes["catalog"].(types.String).ValueString() != "flights" ||
		attributes["schema"].(types.String).ValueString() != "aviation" ||
		attributes["semantic_model"].(types.String).ValueString() != "Flights" ||
		attributes["name"].(types.String).ValueString() != "runway_mapping" {
		t.Fatalf("the scope must be derived from the namespace, got %v", attributes)
	}
}

func TestOntologyMappingsDataSource_RequiresAScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingsDataSource().(*dsmapping.OntologyMappingsDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingsDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Ontology:      types.StringNull(),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringNull(),
		SemanticModel: types.StringNull(),
		Mappings:      types.ListNull(types.ObjectType{AttrTypes: mappingSummaryAttrTypes()}),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when no scope is set")
	}
}

func TestOntologyMappingOssieDataSource_Read(t *testing.T) {
	document := "version: 0.3.0.dev0\nname: runway_mapping\n"

	var accept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings/runway_mapping/ossie" {
			http.NotFound(w, r)
			return
		}
		accept = r.Header.Get("Accept")
		_, _ = w.Write([]byte(document))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := dsmapping.NewOntologyMappingOssieDataSource().(*dsmapping.OntologyMappingOssieDataSource)
	d.SetClient(c)
	s := schemaOf(t, d)

	config := dsmapping.OntologyMappingOssieDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringValue("aviation"),
		SemanticModel: types.StringValue("Flights"),
		Mapping:       types.StringValue("runway_mapping"),
		Format:        types.StringValue(models.OssieFormatJSON),
		Document:      types.StringNull(),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(context.Background(), datasource.ReadRequest{Config: readConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state dsmapping.OntologyMappingOssieDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Document.ValueString() != document {
		t.Fatalf("the document was re-encoded: %q", state.Document.ValueString())
	}
	if accept != "application/json" {
		t.Fatalf("Accept = %q, want application/json", accept)
	}
}

// mappingSummaryAttrTypes mirrors the data source's `mappings` element type so
// the test can build a null list.
func mappingSummaryAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"catalog":        types.StringType,
		"schema":         types.StringType,
		"semantic_model": types.StringType,
		"name":           types.StringType,
	}
}
