package ontology_mapping_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	mapping "github.com/gravitino/terraform-provider-gravitino/internal/resources/ontology_mapping"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testMappingDefinition exercises every documented field of
// ontologies.yaml#/OntologyMappingDefinition, including the recursive parts.
func testMappingDefinition() models.OntologyMappingDefinition {
	airportReferents := []models.OntologyReferentMapping{
		{
			Relationship: "airport",
			ReferentMappings: []models.OntologyReferentMapping{
				{Relationship: "code", Expression: stringPtr("RUNWAY.airport_code")},
			},
		},
	}
	return models.OntologyMappingDefinition{
		ConceptMappings: []models.OntologyConceptMapping{
			{
				Concept: "Runway",
				ObjectMappings: []models.OntologyObjectMapping{
					{ReferentMappings: airportReferents},
				},
				LinkMappings: []models.OntologyLinkMapping{
					{
						ObjectMapping: models.OntologyObjectMapping{ReferentMappings: airportReferents},
						Relationship:  stringPtr("length"),
						Children: []models.OntologyLinkMapping{
							{
								ObjectMapping: models.OntologyObjectMapping{Concept: "RunwayLength", Expression: stringPtr("RUNWAY.length")},
								Relationship:  stringPtr("length"),
							},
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

func testMappingResponse(name, ontology string) string {
	response := map[string]any{
		"code": 0,
		"ontologyMapping": map[string]any{
			"name":       name,
			"comment":    "Runway mapping",
			"definition": testMappingDefinition(),
			"properties": map[string]string{"team": "flights"},
			"ontology":   ontology,
			"audit": models.Audit{
				Creator:    "gravitino",
				CreateTime: timePtr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
			},
		},
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func stringPtr(value string) *string { return &value }

func timePtr(value time.Time) *time.Time { return &value }

func mappingSchema(t *testing.T) rschema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	mapping.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	return resp.Schema
}

func tfValue(t *testing.T, ctx context.Context, s rschema.Schema, model any) tftypes.Value {
	t.Helper()
	return resourcetest.TFValue(t, ctx, s, model)
}

func definitionObject(t *testing.T, definition models.OntologyMappingDefinition) types.Object {
	t.Helper()
	var diags diag.Diagnostics
	obj := models.OntologyMappingDefinitionToObject(context.Background(), &definition, &diags)
	if diags.HasError() {
		t.Fatalf("failed to build the definition object: %v", diags)
	}
	return obj
}

func baseMappingModel(t *testing.T) mapping.OntologyMappingResourceModel {
	return mapping.OntologyMappingResourceModel{
		Metalake:      types.StringValue("my_test_metalake"),
		Catalog:       types.StringValue("flights"),
		Schema:        types.StringValue("aviation"),
		SemanticModel: types.StringValue("Flights"),
		Name:          types.StringValue("runway_mapping"),
		Ontology:      types.StringValue("Flights"),
		Comment:       types.StringNull(),
		Properties:    types.MapNull(types.StringType),
		Definition:    definitionObject(t, testMappingDefinition()),
		Audit:         types.ObjectUnknown(models.AuditAttrTypes),
	}
}

type recordedRequest struct {
	Method      string
	Path        string
	Body        map[string]any
	RawBody     []byte
	ContentType string
}

func newServer(t *testing.T, respond func(*http.Request, []byte) (int, string)) (*mapping.OntologyMappingResource, *[]recordedRequest) {
	t.Helper()

	recorded := make([]recordedRequest, 0, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		recorded = append(recorded, recordedRequest{
			Method: req.Method, Path: req.URL.Path, Body: body, RawBody: raw,
			ContentType: req.Header.Get("Content-Type"),
		})

		status, response := respond(req, raw)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(status)
		fmt.Fprint(w, response)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	r := mapping.New().(*mapping.OntologyMappingResource)
	r.SetClient(c)
	return r, &recorded
}

func ok(body string) func(*http.Request, []byte) (int, string) {
	return func(*http.Request, []byte) (int, string) { return http.StatusOK, body }
}

const mappingBasePath = "/api/metalakes/my_test_metalake/catalogs/flights/schemas/aviation/semantic-models/Flights/ontology-mappings"

// assertDefinitionEqual compares a Terraform definition object with a wire
// definition by round-tripping the object, which ignores how the framework
// represents custom JSON types internally.
func assertDefinitionEqual(t *testing.T, got types.Object, want models.OntologyMappingDefinition) {
	t.Helper()

	var diags diag.Diagnostics
	decoded := models.OntologyMappingDefinitionFromObject(context.Background(), got, &diags)
	if diags.HasError() {
		t.Fatalf("failed to decode the definition: %v", diags)
	}
	gotJSON, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("failed to marshal the decoded definition: %v", err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("failed to marshal the expected definition: %v", err)
	}
	resourcetest.AssertJSONEqualUnordered(t, string(wantJSON), gotJSON)
}

func TestOntologyMappingResource_Metadata(t *testing.T) {
	resp := &resource.MetadataResponse{}
	mapping.New().Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_ontology_mapping" {
		t.Fatalf("expected gravitino_ontology_mapping, got %s", resp.TypeName)
	}
}

func TestOntologyMappingResource_Schema(t *testing.T) {
	s := mappingSchema(t)
	modeltest.AssertSchemaMatches(t, mapping.OntologyMappingResourceModel{}, s.Attributes, s.Blocks)

	definition := s.Attributes["definition"].(rschema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyMappingDefinitionTFSDK{}, modeltest.Keys(definition.Attributes))

	conceptMappings := definition.Attributes["concept_mappings"].(rschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyConceptMappingTFSDK{}, modeltest.Keys(conceptMappings.NestedObject.Attributes))

	objectMappings := conceptMappings.NestedObject.Attributes["object_mappings"].(rschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyObjectMappingTFSDK{}, modeltest.Keys(objectMappings.NestedObject.Attributes))

	linkMappings := conceptMappings.NestedObject.Attributes["link_mappings"].(rschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyLinkMappingTFSDK{}, modeltest.Keys(linkMappings.NestedObject.Attributes))

	objectMapping := linkMappings.NestedObject.Attributes["object_mapping"].(rschema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyObjectMappingTFSDK{}, modeltest.Keys(objectMapping.Attributes))

	extensions := definition.Attributes["nonportable_extensions"].(rschema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.OntologyMappingExtensionTFSDK{}, modeltest.Keys(extensions.NestedObject.Attributes))

	if !definition.Optional || !definition.Computed {
		t.Fatal("definition must be Optional and Computed: an Ossie import fills it during apply")
	}
}

func TestOntologyMappingResource_SchemaUpdatePolicy(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	for _, name := range []string{"metalake", "catalog", "schema", "semantic_model", "ontology", "ossie_document"} {
		attr := s.Attributes[name].(rschema.StringAttribute)
		if _, requiresReplace := stringPlan(ctx, attr, types.StringValue("old"), types.StringValue("new")); !requiresReplace {
			t.Fatalf("%s: changing this value must force a replacement", name)
		}
	}

	for _, name := range []string{"name", "comment"} {
		attr := s.Attributes[name].(rschema.StringAttribute)
		if _, requiresReplace := stringPlan(ctx, attr, types.StringValue("old"), types.StringValue("new")); requiresReplace {
			t.Fatalf("%s: must be updateable in place, but RequiresReplace is set", name)
		}
	}

	conceptMappings := s.Attributes["definition"].(rschema.SingleNestedAttribute).Attributes["concept_mappings"].(rschema.ListNestedAttribute)
	concept := conceptMappings.NestedObject.Attributes["concept"].(rschema.StringAttribute)
	valid := &validator.StringResponse{}
	for _, v := range concept.Validators {
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("Runway"), Path: path.Root("concept")}, valid)
	}
	if valid.Diagnostics.HasError() {
		t.Fatalf("a valid concept name must pass validation: %v", valid.Diagnostics)
	}
	invalid := &validator.StringResponse{}
	for _, v := range concept.Validators {
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(""), Path: path.Root("concept")}, invalid)
	}
	if !invalid.Diagnostics.HasError() {
		t.Fatal("an empty concept name must be rejected")
	}
}

var nonNullRaw = tftypes.NewValue(tftypes.String, "state")

func stringPlan(ctx context.Context, attr rschema.StringAttribute, state, plan types.String) (types.String, bool) {
	req := planmodifier.StringRequest{
		State:       tfsdk.State{Raw: nonNullRaw},
		Plan:        tfsdk.Plan{Raw: nonNullRaw},
		Config:      tfsdk.Config{Raw: nonNullRaw},
		StateValue:  state,
		PlanValue:   plan,
		ConfigValue: types.StringNull(),
	}
	resp := &planmodifier.StringResponse{PlanValue: plan}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyString(ctx, req, resp)
	}
	return resp.PlanValue, resp.RequiresReplace
}

// TestOntologyMappingResource_Create asserts the mapping is created under the
// configured catalog, schema and semantic model, with the recursive definition
// parts encoded as the API nests them.
func TestOntologyMappingResource_Create(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, requests := newServer(t, ok(testMappingResponse("runway_mapping", "Flights")))

	plan := baseMappingModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 {
		t.Fatalf("expected exactly one request, got %+v", *requests)
	}
	request := (*requests)[0]
	if request.Method != http.MethodPost || request.Path != mappingBasePath {
		t.Fatalf("the mapping must be scoped to its semantic model, got %s %s", request.Method, request.Path)
	}
	resourcetest.AssertJSONEqualUnordered(t, `{
		"name": "runway_mapping",
		"ontology": "Flights",
		"definition": {
			"conceptMappings": [
				{
					"concept": "Runway",
					"objectMappings": [
						{"referentMappings": [{"relationship": "airport", "referentMappings": [{"relationship": "code", "expression": "RUNWAY.airport_code"}]}]}
					],
					"linkMappings": [
						{
							"objectMapping": {"referentMappings": [{"relationship": "airport", "referentMappings": [{"relationship": "code", "expression": "RUNWAY.airport_code"}]}]},
							"relationship": "length",
							"children": [
								{"objectMapping": {"concept": "RunwayLength", "expression": "RUNWAY.length"}, "relationship": "length"}
							]
						}
					]
				}
			],
			"nonportableExtensions": [{"vendorName": "vendor", "data": {"flag": true}}]
		}
	}`, request.RawBody)

	var state mapping.OntologyMappingResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.ID.ValueString() != "my_test_metalake.flights.aviation.Flights.runway_mapping" {
		t.Fatalf("unexpected id: %s", state.ID.ValueString())
	}
	assertDefinitionEqual(t, state.Definition, testMappingDefinition())
	if state.Audit.IsUnknown() || state.Audit.IsNull() {
		t.Fatalf("expected a known audit block, got %v", state.Audit)
	}
}

func TestOntologyMappingResource_CreateFromOssie(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	document := "version: 0.3.0.dev0\nname: runway_mapping\nontology_ref:\n  name: Flights\n"
	r, requests := newServer(t, func(request *http.Request, _ []byte) (int, string) {
		if request.URL.Path == mappingBasePath+"/ossie" {
			return http.StatusOK, testMappingResponse("runway_mapping", "Flights")
		}
		t.Fatalf("unexpected request %s %s", request.Method, request.URL.Path)
		return http.StatusNotFound, ""
	})

	plan := baseMappingModel(t)
	plan.Definition = types.ObjectUnknown(models.OntologyMappingDefinitionAttrTypes())
	plan.OssieDocument = types.StringValue(document)
	plan.OssieFormat = types.StringValue(models.OssieFormatYAML)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	request := (*requests)[0]
	if request.ContentType != "application/yaml" {
		t.Fatalf("unexpected Content-Type %q", request.ContentType)
	}
	if string(request.RawBody) != document {
		t.Fatalf("the Ossie document was re-encoded: %q", string(request.RawBody))
	}

	var state mapping.OntologyMappingResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Definition.IsNull() || state.Definition.IsUnknown() {
		t.Fatal("an Ossie import must fill the definition during apply")
	}
}

func TestOntologyMappingResource_CreateRequiresASource(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, requests := newServer(t, ok(testMappingResponse("runway_mapping", "Flights")))

	plan := baseMappingModel(t)
	plan.Definition = types.ObjectNull(models.OntologyMappingDefinitionAttrTypes())
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when neither definition nor ossie_document is set")
	}
	if len(*requests) != 0 {
		t.Fatalf("expected no API call, got %+v", *requests)
	}
}

func TestOntologyMappingResource_CreateRejectsMismatchedOssieIdentity(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	for _, tc := range []struct {
		name     string
		response string
	}{
		{name: "other mapping", response: testMappingResponse("other_mapping", "Flights")},
		{name: "other ontology", response: testMappingResponse("runway_mapping", "Other")},
	} {
		r, _ := newServer(t, ok(tc.response))
		plan := baseMappingModel(t)
		plan.Definition = types.ObjectNull(models.OntologyMappingDefinitionAttrTypes())
		plan.OssieDocument = types.StringValue("name: runway_mapping\n")
		plan.OssieFormat = types.StringValue(models.OssieFormatYAML)

		resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
		r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("%s: expected a diagnostic", tc.name)
		}
	}
}

func TestOntologyMappingResource_Read(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, requests := newServer(t, ok(testMappingResponse("runway_mapping", "Flights")))

	state := baseMappingModel(t)
	state.Definition = types.ObjectNull(models.OntologyMappingDefinitionAttrTypes())
	state.Audit = types.ObjectNull(models.AuditAttrTypes)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(*requests) != 1 || (*requests)[0].Path != mappingBasePath+"/runway_mapping" {
		t.Fatalf("unexpected requests: %+v", *requests)
	}

	var got mapping.OntologyMappingResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	assertDefinitionEqual(t, got.Definition, testMappingDefinition())
	var definition models.OntologyMappingDefinitionTFSDK
	if diags := got.Definition.As(ctx, &definition, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("failed to decode the definition: %v", diags)
	}
	if !strings.Contains(definition.ConceptMappings.String(), "Runway") {
		t.Fatalf("unexpected concept mappings: %v", definition.ConceptMappings)
	}
}

func TestOntologyMappingResource_ReadNotFoundRemovesState(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, _ := newServer(t, func(*http.Request, []byte) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchOntologyMappingException", "message": "no such mapping"}`
	})

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseMappingModel(t))}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 must remove the resource, got %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected the state to be removed")
	}
}

func TestOntologyMappingResource_Update(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, requests := newServer(t, func(*http.Request, []byte) (int, string) {
		return http.StatusOK, testMappingResponse("runway_mapping_v2", "Flights")
	})

	state := baseMappingModel(t)
	state.Comment = types.StringValue("Runway mapping")
	state.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("flights")})
	state.Audit = types.ObjectNull(models.AuditAttrTypes)

	plan := baseMappingModel(t)
	plan.Name = types.StringValue("runway_mapping_v2")
	plan.Comment = types.StringValue("New comment")
	plan.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("analytics")})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 || (*requests)[0].Path != mappingBasePath+"/runway_mapping" {
		t.Fatalf("unexpected requests: %+v", *requests)
	}
	updates, _ := (*requests)[0].Body["updates"].([]any)
	if len(updates) != 3 {
		t.Fatalf("expected rename, updateComment and setProperty, got %v", (*requests)[0].Body)
	}

	var got mapping.OntologyMappingResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if got.Name.ValueString() != "runway_mapping_v2" {
		t.Fatalf("unexpected name: %v", got.Name)
	}
	if got.ID.ValueString() != "my_test_metalake.flights.aviation.Flights.runway_mapping_v2" {
		t.Fatalf("unexpected id: %v", got.ID)
	}
}

func TestOntologyMappingResource_Delete(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, requests := newServer(t, ok(`{"code": 0, "dropped": true}`))
	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseMappingModel(t))}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(*requests) != 1 || (*requests)[0].Method != http.MethodDelete || (*requests)[0].Path != mappingBasePath+"/runway_mapping" {
		t.Fatalf("unexpected requests: %+v", *requests)
	}
}

func TestOntologyMappingResource_DeleteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	responses := []func(*http.Request, []byte) (int, string){
		func(*http.Request, []byte) (int, string) {
			return http.StatusNotFound, `{"code": 1003, "type": "NoSuchOntologyMappingException", "message": "no such mapping"}`
		},
		ok(`{"code": 0, "dropped": false}`),
	}
	for index, respond := range responses {
		r, _ := newServer(t, respond)
		resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
		r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseMappingModel(t))}}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("case %d: delete must treat an absent mapping as success: %v", index, resp.Diagnostics)
		}
	}
}

func TestOntologyMappingResource_ImportState(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, _ := newServer(t, ok("{}"))
	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseMappingModel(t))}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "ml.flights.aviation.Flights.runway.mapping"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state mapping.OntologyMappingResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Metalake.ValueString() != "ml" || state.Catalog.ValueString() != "flights" ||
		state.Schema.ValueString() != "aviation" || state.SemanticModel.ValueString() != "Flights" {
		t.Fatalf("unexpected scope: %v", state)
	}
	if state.Name.ValueString() != "runway.mapping" {
		t.Fatalf("a mapping name may contain dots, got %q", state.Name.ValueString())
	}
	if state.OssieFormat.ValueString() != models.OssieFormatYAML {
		t.Fatalf("expected the default format, got %v", state.OssieFormat)
	}
}

func TestOntologyMappingResource_ImportStateRejectsInvalidID(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	r, _ := newServer(t, ok("{}"))
	for _, id := range []string{"ml.flights.aviation", "ml.flights.aviation..mapping"} {
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseMappingModel(t))}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("expected an invalid import ID diagnostic for %q", id)
		}
	}
}

func TestOntologyMappingResource_RejectsOlderServer(t *testing.T) {
	ctx := context.Background()
	s := mappingSchema(t)

	apiCalls := 0
	r, _ := newServer(t, func(request *http.Request, _ []byte) (int, string) {
		if request.URL.Path == "/api/version" {
			return http.StatusOK, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`
		}
		apiCalls++
		return http.StatusOK, testMappingResponse("runway_mapping", "Flights")
	})

	if err := r.Client.DetectServerVersion(ctx); err != nil {
		t.Fatalf("failed to detect the server version: %v", err)
	}

	plan := baseMappingModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version-gate diagnostic on a 1.3.1 server")
	}
	if apiCalls != 0 {
		t.Fatalf("expected no mapping API call, got %d", apiCalls)
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "requires Gravitino >= 2.0.0") {
		t.Fatalf("unexpected diagnostic detail: %q", resp.Diagnostics[0].Detail())
	}
}
