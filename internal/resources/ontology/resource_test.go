package ontology_test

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
	ontology "github.com/gravitino/terraform-provider-gravitino/internal/resources/ontology"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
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

// testOntologyDefinition exercises every documented field of
// ontologies.yaml#/OntologyDefinition.
func testOntologyDefinition() models.OntologyDefinition {
	return models.OntologyDefinition{
		AIContext:   json.RawMessage(`"Sales concepts"`),
		Prefixes:    map[string]string{"ex": "https://example.com/"},
		Requires:    []string{"COUNT[Customer] > 0"},
		Annotations: map[string]json.RawMessage{"decimal": json.RawMessage(`1.234567890123456789`)},
		Ontology: []models.OntologyConcept{
			{
				Concept:     "Customer",
				Type:        models.OntologyConceptTypeEntity,
				Description: stringPtr("A customer"),
				IdentifyBy:  []string{"id"},
				Relationships: []models.OntologyRelationship{
					{
						Name:         "id",
						Roles:        []models.OntologyRole{{Concept: "CustomerId", Name: stringPtr("customer")}},
						Multiplicity: stringPtr(models.OntologyMultiplicityOneToOne),
						Verbalizes:   []string{"{Customer} is identified by {CustomerId}"},
						Annotations:  map[string]json.RawMessage{"source": json.RawMessage(`"ossie"`)},
					},
				},
				Annotations: map[string]json.RawMessage{"iri": json.RawMessage(`"https://example.com/Customer"`)},
			},
			{
				Concept: "CustomerId",
				Type:    models.OntologyConceptTypeValue,
				Extends: []string{"String"},
			},
		},
	}
}

// testOntologyResponse is the payload the mock returns; it mirrors
// ontologies.yaml#/OntologyResponse.
func testOntologyResponse(name, comment string, properties map[string]string) string {
	response := map[string]any{
		"code": 0,
		"ontology": map[string]any{
			"name":       name,
			"comment":    comment,
			"definition": testOntologyDefinition(),
			"properties": properties,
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

func ontologySchema(t *testing.T) rschema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	ontology.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	return resp.Schema
}

func tfValue(t *testing.T, ctx context.Context, s rschema.Schema, model any) tftypes.Value {
	t.Helper()
	return resourcetest.TFValue(t, ctx, s, model)
}

// definitionObject builds the Terraform `definition` object from the wire
// definition.
func definitionObject(t *testing.T, definition models.OntologyDefinition) types.Object {
	t.Helper()
	var diags diag.Diagnostics
	obj := models.OntologyDefinitionToObject(context.Background(), &definition, &diags)
	if diags.HasError() {
		t.Fatalf("failed to build the definition object: %v", diags)
	}
	return obj
}

func baseOntologyModel(t *testing.T) ontology.OntologyResourceModel {
	return ontology.OntologyResourceModel{
		Metalake:   types.StringValue("my_test_metalake"),
		Name:       types.StringValue("Sales"),
		Comment:    types.StringNull(),
		Properties: types.MapNull(types.StringType),
		Definition: definitionObject(t, testOntologyDefinition()),
		Audit:      types.ObjectUnknown(models.AuditAttrTypes),
	}
}

// recordedRequest captures one request the resource sent.
type recordedRequest struct {
	Method      string
	Path        string
	Body        map[string]any
	RawBody     []byte
	ContentType string
	Accept      string
}

// newServer starts an httptest server and returns the resource wired to it plus
// the requests it received.
func newServer(t *testing.T, respond func(*http.Request, []byte) (int, string)) (*ontology.OntologyResource, *[]recordedRequest) {
	t.Helper()

	recorded := make([]recordedRequest, 0, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		recorded = append(recorded, recordedRequest{
			Method:      req.Method,
			Path:        req.URL.Path,
			Body:        body,
			RawBody:     raw,
			ContentType: req.Header.Get("Content-Type"),
			Accept:      req.Header.Get("Accept"),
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
	r := ontology.New().(*ontology.OntologyResource)
	r.SetClient(c)
	return r, &recorded
}

func ok(body string) func(*http.Request, []byte) (int, string) {
	return func(*http.Request, []byte) (int, string) { return http.StatusOK, body }
}

func TestOntologyResource_Metadata(t *testing.T) {
	r := ontology.New()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_ontology" {
		t.Fatalf("expected gravitino_ontology, got %s", resp.TypeName)
	}
}

func TestOntologyResource_Schema(t *testing.T) {
	s := ontologySchema(t)
	modeltest.AssertSchemaMatches(t, ontology.OntologyResourceModel{}, s.Attributes, s.Blocks)

	definition, ok := s.Attributes["definition"].(rschema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("definition attribute = %T, want schema.SingleNestedAttribute", s.Attributes["definition"])
	}
	modeltest.AssertAttributesMatch(t, models.OntologyDefinitionTFSDK{}, modeltest.Keys(definition.Attributes))

	concepts, ok := definition.Attributes["ontology"].(rschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("definition.ontology attribute = %T, want ListNestedAttribute", definition.Attributes["ontology"])
	}
	modeltest.AssertAttributesMatch(t, models.OntologyConceptTFSDK{}, modeltest.Keys(concepts.NestedObject.Attributes))

	relationships, ok := concepts.NestedObject.Attributes["relationships"].(rschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("concept.relationships attribute = %T, want ListNestedAttribute", concepts.NestedObject.Attributes["relationships"])
	}
	modeltest.AssertAttributesMatch(t, models.OntologyRelationshipTFSDK{}, modeltest.Keys(relationships.NestedObject.Attributes))

	roles, ok := relationships.NestedObject.Attributes["roles"].(rschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("relationship.roles attribute = %T, want ListNestedAttribute", relationships.NestedObject.Attributes["roles"])
	}
	modeltest.AssertAttributesMatch(t, models.OntologyRoleTFSDK{}, modeltest.Keys(roles.NestedObject.Attributes))

	if !definition.Optional || !definition.Computed {
		t.Fatal("definition must be Optional and Computed: an Ossie import fills it during apply")
	}
}

// TestOntologyResource_SchemaUpdatePolicy locks in which attributes may change in
// place (per ontologies.yaml) and which force a replacement.
func TestOntologyResource_SchemaUpdatePolicy(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	metalake := s.Attributes["metalake"].(rschema.StringAttribute)
	if _, requiresReplace := stringPlan(ctx, metalake, types.StringValue("old"), types.StringValue("new")); !requiresReplace {
		t.Fatal("metalake: changing this value must force a replacement")
	}

	// name, comment and properties all have an in-place update.
	for _, name := range []string{"name", "comment"} {
		attr := s.Attributes[name].(rschema.StringAttribute)
		if _, requiresReplace := stringPlan(ctx, attr, types.StringValue("old"), types.StringValue("new")); requiresReplace {
			t.Fatalf("%s: must be updateable in place, but RequiresReplace is set", name)
		}
	}

	ossieDocument := s.Attributes["ossie_document"].(rschema.StringAttribute)
	if _, requiresReplace := stringPlan(ctx, ossieDocument, types.StringValue("old"), types.StringValue("new")); !requiresReplace {
		t.Fatal("ossie_document: changing the imported document must replace the ontology")
	}

	ossieFormat := s.Attributes["ossie_format"].(rschema.StringAttribute)
	if ossieFormat.Default == nil {
		t.Fatal("ossie_format: expected a default of yaml")
	}

	// The definition is replaced through the API's replaceDefinition update.
	definition := s.Attributes["definition"].(rschema.SingleNestedAttribute)
	prior := definitionObject(t, testOntologyDefinition())
	unknown := types.ObjectUnknown(models.OntologyDefinitionAttrTypes())
	planned, requiresReplace := objectPlan(ctx, definition, prior, unknown)
	if requiresReplace {
		t.Fatal("definition: must be updateable in place through replaceDefinition")
	}
	if planned.IsUnknown() || !planned.Equal(prior) {
		t.Fatalf("definition: expected the prior value to be kept for an unknown plan, got %v", planned)
	}

	// Enum validators come from the OpenAPI document.
	concepts := definition.Attributes["ontology"].(rschema.ListNestedAttribute)
	conceptType := concepts.NestedObject.Attributes["type"].(rschema.StringAttribute)
	vResp := &validator.StringResponse{}
	for _, v := range conceptType.Validators {
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("RecordType"), Path: path.Root("definition").AtListIndex(0).AtName("type")}, vResp)
	}
	if !vResp.Diagnostics.HasError() {
		t.Fatal("concept type: expected an enum validator rejecting an unknown type")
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

func objectPlan(ctx context.Context, attr rschema.SingleNestedAttribute, state, plan types.Object) (types.Object, bool) {
	req := planmodifier.ObjectRequest{
		State:       tfsdk.State{Raw: nonNullRaw},
		Plan:        tfsdk.Plan{Raw: nonNullRaw},
		Config:      tfsdk.Config{Raw: nonNullRaw},
		StateValue:  state,
		PlanValue:   plan,
		ConfigValue: types.ObjectNull(models.OntologyDefinitionAttrTypes()),
	}
	resp := &planmodifier.ObjectResponse{PlanValue: plan}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyObject(ctx, req, resp)
	}
	return resp.PlanValue, resp.RequiresReplace
}

// TestOntologyResource_Create asserts the create body follows the
// OntologyCreateRequest schema of ontologies.yaml.
func TestOntologyResource_Create(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(testOntologyResponse("Sales", "Sales ontology", map[string]string{"team": "sales"})))

	plan := baseOntologyModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 {
		t.Fatalf("expected exactly one request, got %+v", *requests)
	}
	request := (*requests)[0]
	if request.Method != http.MethodPost || request.Path != "/api/metalakes/my_test_metalake/ontologies" {
		t.Fatalf("unexpected request %s %s", request.Method, request.Path)
	}
	resourcetest.AssertJSONEqualUnordered(t, `{
		"name": "Sales",
		"definition": {
			"aiContext": "Sales concepts",
			"prefixes": {"ex": "https://example.com/"},
			"requires": ["COUNT[Customer] > 0"],
			"annotations": {"decimal": 1.234567890123456789},
			"ontology": [
				{
					"concept": "Customer",
					"type": "EntityType",
					"description": "A customer",
					"identifyBy": ["id"],
					"relationships": [
						{
							"name": "id",
							"roles": [{"concept": "CustomerId", "name": "customer"}],
							"multiplicity": "OneToOne",
							"verbalizes": ["{Customer} is identified by {CustomerId}"],
							"annotations": {"source": "ossie"}
						}
					],
					"annotations": {"iri": "https://example.com/Customer"}
				},
				{"concept": "CustomerId", "type": "ValueType", "extends": ["String"]}
			]
		}
	}`, request.RawBody)

	var state ontology.OntologyResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.ID.ValueString() != "my_test_metalake.Sales" {
		t.Fatalf("unexpected id: %s", state.ID.ValueString())
	}
	if state.Comment.ValueString() != "Sales ontology" {
		t.Fatalf("unexpected comment: %v", state.Comment)
	}
	if state.Properties.IsUnknown() || state.Audit.IsUnknown() || state.Audit.IsNull() {
		t.Fatalf("computed attributes must be known after create: %v", state)
	}
	if !state.Definition.Equal(plan.Definition) {
		t.Fatalf("a native definition must survive the create untouched")
	}
	if len(state.Properties.Elements()) != 1 {
		t.Fatalf("unexpected properties: %v", state.Properties)
	}
}

// TestOntologyResource_CreateFromOssie covers the Ossie import path: the
// document is sent verbatim and the definition is filled during apply.
func TestOntologyResource_CreateFromOssie(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	document := "version: 0.3.0.dev0\nname: Sales\nontology:\n- concept: Customer\n  type: EntityType\n"

	r, requests := newServer(t, func(request *http.Request, _ []byte) (int, string) {
		if request.URL.Path == "/api/metalakes/my_test_metalake/ontologies/ossie" {
			return http.StatusOK, testOntologyResponse("Sales", "Sales ontology", map[string]string{"team": "sales"})
		}
		t.Fatalf("unexpected request %s %s", request.Method, request.URL.Path)
		return http.StatusNotFound, ""
	})

	plan := ontology.OntologyResourceModel{
		Metalake:      types.StringValue("my_test_metalake"),
		Name:          types.StringValue("Sales"),
		Comment:       types.StringNull(),
		Properties:    types.MapNull(types.StringType),
		Definition:    types.ObjectUnknown(models.OntologyDefinitionAttrTypes()),
		OssieDocument: types.StringValue(document),
		OssieFormat:   types.StringValue(models.OssieFormatYAML),
		Audit:         types.ObjectUnknown(models.AuditAttrTypes),
	}
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	request := (*requests)[0]
	if request.ContentType != "application/yaml" {
		t.Fatalf("unexpected Content-Type %q, want application/yaml", request.ContentType)
	}
	if string(request.RawBody) != document {
		t.Fatalf("the Ossie document was re-encoded:\n want %q\n  got %q", document, string(request.RawBody))
	}

	var state ontology.OntologyResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Definition.IsNull() || state.Definition.IsUnknown() {
		t.Fatalf("an Ossie import must fill the definition during apply: %v", state.Definition)
	}
	if state.OssieDocument.ValueString() != document {
		t.Fatalf("the imported document must remain in state")
	}
}

func TestOntologyResource_CreateRequiresASource(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(testOntologyResponse("Sales", "", nil)))

	plan := baseOntologyModel(t)
	plan.Definition = types.ObjectNull(models.OntologyDefinitionAttrTypes())
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when neither definition nor ossie_document is set")
	}
	if len(*requests) != 0 {
		t.Fatalf("expected no API call, got %+v", *requests)
	}
}

func TestOntologyResource_CreateRejectsBothSources(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(testOntologyResponse("Sales", "", nil)))

	plan := baseOntologyModel(t)
	plan.OssieDocument = types.StringValue("name: Sales\n")
	plan.OssieFormat = types.StringValue(models.OssieFormatYAML)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when both definition and ossie_document are set")
	}
	if len(*requests) != 0 {
		t.Fatalf("expected no API call, got %+v", *requests)
	}
}

func TestOntologyResource_CreateRejectsMismatchedOssieName(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, _ := newServer(t, ok(testOntologyResponse("Other", "", nil)))

	plan := baseOntologyModel(t)
	plan.Definition = types.ObjectNull(models.OntologyDefinitionAttrTypes())
	plan.OssieDocument = types.StringValue("name: Other\n")
	plan.OssieFormat = types.StringValue(models.OssieFormatJSON)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when the document names another ontology")
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "Other") {
		t.Fatalf("unexpected diagnostic: %v", resp.Diagnostics[0])
	}
}

func TestOntologyResource_Read(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(testOntologyResponse("Sales", "Sales ontology", map[string]string{"team": "sales"})))

	state := ontology.OntologyResourceModel{
		ID:         types.StringValue("my_test_metalake.Sales"),
		Metalake:   types.StringValue("my_test_metalake"),
		Name:       types.StringValue("Sales"),
		Comment:    types.StringNull(),
		Properties: types.MapNull(types.StringType),
		Definition: types.ObjectNull(models.OntologyDefinitionAttrTypes()),
		Audit:      types.ObjectNull(models.AuditAttrTypes),
	}
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 || (*requests)[0].Path != "/api/metalakes/my_test_metalake/ontologies/Sales" {
		t.Fatalf("unexpected requests: %+v", *requests)
	}

	var got ontology.OntologyResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if got.Comment.ValueString() != "Sales ontology" {
		t.Fatalf("unexpected comment: %v", got.Comment)
	}
	if !got.Definition.Equal(definitionObject(t, testOntologyDefinition())) {
		t.Fatalf("unexpected definition in state")
	}
	var definition models.OntologyDefinitionTFSDK
	if diags := got.Definition.As(ctx, &definition, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("failed to decode the definition: %v", diags)
	}
	if definition.AIContext.ValueString() != `"Sales concepts"` {
		t.Fatalf("unexpected ai_context: %v", definition.AIContext)
	}
	if got.Audit.IsNull() || got.Audit.IsUnknown() {
		t.Fatalf("expected a known audit block, got %v", got.Audit)
	}
}

func TestOntologyResource_ReadNotFoundRemovesState(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, _ := newServer(t, func(*http.Request, []byte) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchOntologyException", "message": "no such ontology"}`
	})

	state := baseOntologyModel(t)
	state.ID = types.StringValue("my_test_metalake.Sales")
	state.Comment = types.StringNull()
	state.Properties = types.MapNull(types.StringType)
	state.Audit = types.ObjectNull(models.AuditAttrTypes)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 must remove the resource, got %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected the state to be removed")
	}
}

func TestOntologyResource_Update(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	updatedDefinition := testOntologyDefinition()
	updatedDefinition.Requires = []string{"COUNT[Customer] > 0", "COUNT[CustomerId] > 0"}

	r, requests := newServer(t, func(*http.Request, []byte) (int, string) {
		return http.StatusOK, testOntologyResponse("SalesV2", "New comment", map[string]string{"team": "analytics", "region": "eu"})
	})

	state := ontology.OntologyResourceModel{
		ID:         types.StringValue("my_test_metalake.Sales"),
		Metalake:   types.StringValue("my_test_metalake"),
		Name:       types.StringValue("Sales"),
		Comment:    types.StringValue("Sales ontology"),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("sales"), "legacy": types.StringValue("1")}),
		Definition: definitionObject(t, testOntologyDefinition()),
		Audit:      types.ObjectNull(models.AuditAttrTypes),
	}
	plan := ontology.OntologyResourceModel{
		ID:         types.StringUnknown(),
		Metalake:   types.StringValue("my_test_metalake"),
		Name:       types.StringValue("SalesV2"),
		Comment:    types.StringValue("New comment"),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("analytics"), "region": types.StringValue("eu")}),
		Definition: definitionObject(t, updatedDefinition),
		Audit:      types.ObjectUnknown(models.AuditAttrTypes),
	}

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 {
		t.Fatalf("expected exactly one request, got %+v", *requests)
	}
	request := (*requests)[0]
	if request.Method != http.MethodPut || request.Path != "/api/metalakes/my_test_metalake/ontologies/Sales" {
		t.Fatalf("unexpected request %s %s", request.Method, request.Path)
	}
	updates, _ := request.Body["updates"].([]any)
	if len(updates) != 6 {
		t.Fatalf("expected rename, comment, two setProperty, removeProperty and replaceDefinition, got %d: %v", len(updates), request.Body)
	}
	typesSeen := map[string]bool{}
	for _, update := range updates {
		entry, _ := update.(map[string]any)
		typesSeen[fmt.Sprint(entry["@type"])] = true
	}
	for _, want := range []string{"rename", "updateComment", "setProperty", "removeProperty", "replaceDefinition"} {
		if !typesSeen[want] {
			t.Fatalf("missing %s update in %v", want, request.Body)
		}
	}

	var got ontology.OntologyResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if got.Name.ValueString() != "SalesV2" || got.ID.ValueString() != "my_test_metalake.SalesV2" {
		t.Fatalf("unexpected identity after rename: %s %s", got.Name, got.ID)
	}
	if !got.Definition.Equal(plan.Definition) {
		t.Fatal("a definition sent through replaceDefinition must survive the update untouched")
	}
}

func TestOntologyResource_UpdateWithoutChangesReadsBack(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(testOntologyResponse("Sales", "Sales ontology", map[string]string{"team": "sales"})))

	plan := baseOntologyModel(t)
	plan.Comment = types.StringValue("Sales ontology")
	state := plan

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(*requests) != 1 || (*requests)[0].Method != http.MethodGet {
		t.Fatalf("expected one read-back, got %+v", *requests)
	}
}

func TestOntologyResource_Delete(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, requests := newServer(t, ok(`{"code": 0, "dropped": true}`))
	state := baseOntologyModel(t)

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(*requests) != 1 || (*requests)[0].Method != http.MethodDelete {
		t.Fatalf("unexpected requests: %+v", *requests)
	}
}

func TestOntologyResource_DeleteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	responses := []func(*http.Request, []byte) (int, string){
		func(*http.Request, []byte) (int, string) {
			return http.StatusNotFound, `{"code": 1003, "type": "NoSuchOntologyException", "message": "no such ontology"}`
		},
		ok(`{"code": 0, "dropped": false}`),
	}
	for index, respond := range responses {
		r, _ := newServer(t, respond)
		state := baseOntologyModel(t)
		resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
		r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("case %d: delete must treat an absent ontology as success: %v", index, resp.Diagnostics)
		}
	}
}

func TestOntologyResource_ImportState(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	for _, id := range []string{"my_test_metalake.Sales", "my_test_metalake.session.events"} {
		r, _ := newServer(t, ok("{}"))
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseOntologyModel(t))}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("%s: unexpected diagnostics: %v", id, resp.Diagnostics)
		}
		var state ontology.OntologyResourceModel
		if diags := resp.State.Get(ctx, &state); diags.HasError() {
			t.Fatalf("%s: failed to read state: %v", id, diags)
		}
		if state.Metalake.ValueString() != "my_test_metalake" {
			t.Fatalf("%s: unexpected metalake: %v", id, state.Metalake)
		}
		if state.Name.ValueString() != strings.SplitN(id, ".", 2)[1] {
			t.Fatalf("%s: names may contain dots, got %q", id, state.Name.ValueString())
		}
		if state.OssieFormat.ValueString() != models.OssieFormatYAML {
			t.Fatalf("%s: expected the default format, got %v", id, state.OssieFormat)
		}
	}
}

func TestOntologyResource_ImportStateRejectsInvalidID(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	r, _ := newServer(t, ok("{}"))
	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseOntologyModel(t))}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "only-a-metalake"}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an invalid import ID diagnostic")
	}
}

func TestOntologyResource_RejectsOlderServer(t *testing.T) {
	ctx := context.Background()
	s := ontologySchema(t)

	apiCalls := 0
	r, _ := newServer(t, func(request *http.Request, _ []byte) (int, string) {
		if request.URL.Path == "/api/version" {
			return http.StatusOK, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`
		}
		apiCalls++
		return http.StatusOK, testOntologyResponse("Sales", "", nil)
	})

	if err := r.Client.DetectServerVersion(ctx); err != nil {
		t.Fatalf("failed to detect the server version: %v", err)
	}

	plan := baseOntologyModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version-gate diagnostic on a 1.3.1 server")
	}
	if apiCalls != 0 {
		t.Fatalf("expected no ontology API call, got %d", apiCalls)
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "requires Gravitino >= 2.0.0") {
		t.Fatalf("unexpected diagnostic detail: %q", resp.Diagnostics[0].Detail())
	}
}

// TestOntologyDefinitionRoundTrip asserts that a definition converted to the
// wire shape and back is unchanged, including the free-form JSON parts.
func TestOntologyDefinitionRoundTrip(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	obj := definitionObject(t, testOntologyDefinition())
	definition := models.OntologyDefinitionFromObject(ctx, obj, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	encoded, err := json.Marshal(definition)
	if err != nil {
		t.Fatalf("failed to marshal the definition: %v", err)
	}
	var decoded models.OntologyDefinition
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("failed to unmarshal the definition: %v", err)
	}
	reencoded, err := json.Marshal(&decoded)
	if err != nil {
		t.Fatalf("failed to re-marshal the definition: %v", err)
	}
	if string(encoded) != string(reencoded) {
		t.Fatalf("definition round trip changed the document:\n want %s\n  got %s", encoded, reencoded)
	}
	if string(definition.AIContext) != `"Sales concepts"` {
		t.Fatalf("aiContext must stay a JSON string, got %s", definition.AIContext)
	}
	if string(definition.Annotations["decimal"]) != `1.234567890123456789` {
		t.Fatalf("annotations must keep the JSON number, got %s", definition.Annotations["decimal"])
	}
	if !json.Valid(definition.Ontology[0].Relationships[0].Annotations["source"]) {
		t.Fatal("relationship annotations must stay JSON")
	}
	_ = jsontypes.NormalizedType{}
}
