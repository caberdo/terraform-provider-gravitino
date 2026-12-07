package semantic_model_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	semanticmodel "github.com/gravitino/terraform-provider-gravitino/internal/resources/semantic_model"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func testAudit() *models.Audit {
	create, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	return &models.Audit{
		Creator:          "gravitino",
		CreateTime:       &create,
		LastModifier:     "gravitino",
		LastModifiedTime: &create,
	}
}

// testDefinition is the SemanticModelCreateRequest example of
// semantic-models.yaml, converted to the API structs.
func testDefinition() models.SemanticModelDefinition {
	emptyExtensions := []models.SemanticModelCustomExtension{}
	isTime := true
	primaryKey := []string{"order_id"}
	return models.SemanticModelDefinition{
		AIContext: json.RawMessage(`{"instructions":"Use certified sales metrics for revenue questions","synonyms":["sales semantics"],"confidence":0.95}`),
		Datasets: []models.SemanticModelDataset{
			{
				Name:        "orders",
				Source:      models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "orders"},
				PrimaryKey:  &primaryKey,
				UniqueKeys:  &[][]string{},
				Description: stringPtr("Governed order facts"),
				AIContext:   json.RawMessage(`"Use completed orders for revenue"`),
				Fields: &[]models.SemanticModelField{
					{
						Name:       "order_time",
						Expression: expression("ANSI_SQL", "order_time"),
						Dimension:  &models.SemanticModelDimension{IsTime: &isTime},
						Label:      stringPtr("Order time"),
						Datatype:   "DateTimeTz",
					},
					{
						Name:        "order_amount",
						Expression:  expression("TRINO", "order_amount"),
						Description: stringPtr("Order amount before refunds"),
						Datatype:    "Decimal",
						CustomExtensions: &[]models.SemanticModelCustomExtension{
							{VendorName: "example", Data: `{"semantic_type":"money"}`},
						},
					},
					{Name: "order_id", Expression: expression("ANSI_SQL", "order_id")},
					{Name: "customer_id", Expression: expression("ANSI_SQL", "customer_id")},
				},
				CustomExtensions: &emptyExtensions,
			},
			{
				Name:   "customers",
				Source: models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "customers"},
				Fields: &[]models.SemanticModelField{
					{Name: "customer_id", Expression: expression("ANSI_SQL", "customer_id")},
				},
			},
		},
		Relationships: &[]models.SemanticModelRelationship{
			{
				Name:        "orders_to_customers",
				From:        "orders",
				To:          "customers",
				FromColumns: []string{"customer_id"},
				ToColumns:   []string{"customer_id"},
			},
		},
		Metrics: &[]models.SemanticModelMetric{
			{
				Name:        "total_revenue",
				Expression:  expression("ANSI_SQL", "SUM(orders.order_amount)"),
				Description: stringPtr("Total revenue across all orders"),
				Datatype:    "Decimal",
				AIContext:   json.RawMessage(`{"examples":["What was revenue last month?"]}`),
			},
		},
		CustomExtensions: &[]models.SemanticModelCustomExtension{
			{VendorName: "example", Data: `{"certified":true}`},
		},
	}
}

// testResponseDefinition is the SemanticModelResponse definition example: a
// single dataset, an explicit empty field list and empty relation, metric and
// extension lists.
func testResponseDefinition() models.SemanticModelDefinition {
	emptyFields := []models.SemanticModelField{}
	emptyRelationships := []models.SemanticModelRelationship{}
	emptyMetrics := []models.SemanticModelMetric{}
	emptyExtensions := []models.SemanticModelCustomExtension{}
	return models.SemanticModelDefinition{
		AIContext: json.RawMessage(`"Use certified sales definitions"`),
		Datasets: []models.SemanticModelDataset{
			{
				Name:   "orders",
				Source: models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "orders"},
				Fields: &emptyFields,
			},
		},
		Relationships:    &emptyRelationships,
		Metrics:          &emptyMetrics,
		CustomExtensions: &emptyExtensions,
	}
}

// testSemanticModel is the SemanticModelResponse example with revision 2.
func testSemanticModel(name string) models.SemanticModel {
	return models.SemanticModel{
		Revision:    2,
		Status:      models.SemanticModelStatusPublished,
		PublishedBy: "gravitino",
		PublishedAt: "2026-01-02T00:00:00Z",
		Name:        name,
		Comment:     "Governed sales definitions",
		Definition:  testResponseDefinition(),
		Properties:  map[string]string{"domain": "sales"},
		Audit:       testAudit(),
	}
}

func expression(dialect, text string) models.SemanticModelExpression {
	return models.SemanticModelExpression{
		Dialects: []models.SemanticModelDialectExpression{{Dialect: dialect, Expression: text}},
	}
}

func stringPtr(value string) *string { return &value }

func definitionValue(t *testing.T, ctx context.Context, definition models.SemanticModelDefinition) types.Object {
	t.Helper()
	var diags diag.Diagnostics
	value := models.SemanticModelDefinitionToObject(ctx, definition, &diags)
	if diags.HasError() {
		t.Fatalf("failed to build definition: %v", diags)
	}
	return value
}

func newResource(t *testing.T, serverURL string) *semanticmodel.SemanticModelResource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	r := semanticmodel.New().(*semanticmodel.SemanticModelResource)
	r.SetClient(c)
	return r
}

func resourceSchema(t *testing.T, r *semanticmodel.SemanticModelResource) rschema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func objectType(t *testing.T, schemaObj rschema.Schema) types.ObjectType {
	t.Helper()
	objType, ok := schemaObj.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("expected object type, got %T", schemaObj.Type())
	}
	return objType
}

// createModel builds a plan that mirrors the SemanticModelCreateRequest
// example.
func createModel(t *testing.T, ctx context.Context) models.SemanticModelResourceTFModel {
	t.Helper()
	return models.SemanticModelResourceTFModel{
		ID:         types.StringUnknown(),
		Metalake:   types.StringValue("ml"),
		Catalog:    types.StringValue("sales"),
		Schema:     types.StringValue("mart"),
		Name:       types.StringValue("sales_model"),
		Comment:    types.StringValue("Governed sales definitions"),
		Definition: definitionValue(t, ctx, testDefinition()),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{
			"domain": types.StringValue("sales"),
		}),
		Revision:    types.Int64Unknown(),
		Status:      types.StringUnknown(),
		PublishedBy: types.StringUnknown(),
		PublishedAt: types.StringUnknown(),
		Audit:       types.ObjectUnknown(models.AuditAttrTypes),
	}
}

// stateModel builds the prior state for a read or update.
func stateModel(t *testing.T, ctx context.Context) models.SemanticModelResourceTFModel {
	t.Helper()
	state := createModel(t, ctx)
	state.ID = types.StringValue("ml.sales.mart.sales_model")
	state.Definition = definitionValue(t, ctx, testResponseDefinition())
	state.Revision = types.Int64Value(2)
	state.Status = types.StringValue(models.SemanticModelStatusPublished)
	state.PublishedBy = types.StringValue("gravitino")
	state.PublishedAt = types.StringValue("2026-01-02T00:00:00Z")
	state.Audit = types.ObjectValueMust(models.AuditAttrTypes, map[string]attr.Value{
		"creator":            types.StringValue("gravitino"),
		"create_time":        types.StringValue("2026-01-01T00:00:00Z"),
		"last_modifier":      types.StringValue("gravitino"),
		"last_modified_time": types.StringValue("2026-01-01T00:00:00Z"),
	})
	return state
}

func planValue(t *testing.T, ctx context.Context, schemaObj rschema.Schema, model models.SemanticModelResourceTFModel) tfsdk.Plan {
	t.Helper()
	object, diags := types.ObjectValueFrom(ctx, objectType(t, schemaObj).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build plan object: %v", diags)
	}
	raw, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert plan: %v", err)
	}
	return tfsdk.Plan{Schema: schemaObj, Raw: raw}
}

func stateValue(t *testing.T, ctx context.Context, schemaObj rschema.Schema, model models.SemanticModelResourceTFModel) tfsdk.State {
	t.Helper()
	object, diags := types.ObjectValueFrom(ctx, objectType(t, schemaObj).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build state object: %v", diags)
	}
	raw, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert state: %v", err)
	}
	return tfsdk.State{Schema: schemaObj, Raw: raw}
}

func assertJSONEqual(t *testing.T, want string, got []byte) {
	t.Helper()
	if len(got) == 0 {
		t.Fatal("no request body was captured")
	}
	var wantMap, gotMap interface{}
	if err := json.Unmarshal([]byte(want), &wantMap); err != nil {
		t.Fatalf("invalid expectation: %v", err)
	}
	if err := json.Unmarshal(got, &gotMap); err != nil {
		t.Fatalf("invalid request body %s: %v", string(got), err)
	}
	if !reflect.DeepEqual(wantMap, gotMap) {
		t.Errorf("request body mismatch\n got: %s\nwant: %s", string(got), want)
	}
}

func TestSemanticModelResourceMetadata(t *testing.T) {
	var resp resource.MetadataResponse
	semanticmodel.New().Metadata(context.Background(), resource.MetadataRequest{}, &resp)
	if resp.TypeName != "gravitino_semantic_model" {
		t.Errorf("type name = %q, want gravitino_semantic_model", resp.TypeName)
	}
}

func TestSemanticModelResourceSchema(t *testing.T) {
	schemaObj := resourceSchema(t, newResource(t, "http://127.0.0.1:1"))

	if !strings.Contains(schemaObj.Description, "Requires Gravitino >= 2.0.0") {
		t.Errorf("resource description must name the version gate, got %q", schemaObj.Description)
	}

	for _, name := range []string{
		"id", "metalake", "catalog", "schema", "name", "comment", "definition",
		"properties", "revision", "status", "published_by", "published_at", "audit",
	} {
		if _, ok := schemaObj.Attributes[name]; !ok {
			t.Errorf("schema is missing attribute %q", name)
		}
	}

	definition, ok := schemaObj.Attributes["definition"].(rschema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("definition = %T, want schema.SingleNestedAttribute", schemaObj.Attributes["definition"])
	}
	if !definition.Required {
		t.Error("definition must be required on the native resource")
	}
	for _, name := range []string{"ai_context", "datasets", "relationships", "metrics", "custom_extensions"} {
		if _, ok := definition.Attributes[name]; !ok {
			t.Errorf("definition is missing %q", name)
		}
	}
	datasets := definition.Attributes["datasets"].(rschema.ListNestedAttribute)
	if len(datasets.Validators) == 0 {
		t.Error("datasets must enforce a non-empty list")
	}
	for _, name := range []string{"name", "source", "primary_key", "unique_keys", "description", "ai_context", "fields", "custom_extensions"} {
		if _, ok := datasets.NestedObject.Attributes[name]; !ok {
			t.Errorf("datasets is missing %q", name)
		}
	}

	relationships := definition.Attributes["relationships"].(rschema.ListNestedAttribute)
	for _, name := range []string{"name", "from", "to", "from_columns", "to_columns", "ai_context", "custom_extensions"} {
		if _, ok := relationships.NestedObject.Attributes[name]; !ok {
			t.Errorf("relationships is missing %q", name)
		}
	}

	metrics := definition.Attributes["metrics"].(rschema.ListNestedAttribute)
	datatype := metrics.NestedObject.Attributes["datatype"].(rschema.StringAttribute)
	if len(datatype.Validators) == 0 {
		t.Error("metrics.datatype must enforce the SemanticModelDataType enum")
	}

	if !schemaObj.Attributes["schema"].(rschema.StringAttribute).Required {
		t.Error("schema must be required: it is part of the creation path")
	}
}

// TestSemanticModelResourceModelsMatchSchema keeps the resource model and every
// nested model in lockstep with the schema.
func TestSemanticModelResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	semanticmodel.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}

	modeltest.AssertSchemaMatches(t, models.SemanticModelResourceTFModel{}, resp.Schema.Attributes, resp.Schema.Blocks)
	modeltest.AssertAttributesMatch(t, models.SemanticModelDefinitionTFSDK{}, modeltest.Keys(models.SemanticModelDefinitionAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelDatasetTFSDK{}, modeltest.Keys(models.SemanticModelDatasetAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelFieldTFSDK{}, modeltest.Keys(models.SemanticModelFieldAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelExpressionTFSDK{}, modeltest.Keys(models.SemanticModelExpressionAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelDialectExpressionTFSDK{}, modeltest.Keys(models.SemanticModelDialectExpressionAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelDimensionTFSDK{}, modeltest.Keys(models.SemanticModelDimensionAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelSourceTFSDK{}, modeltest.Keys(models.SemanticModelSourceAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelRelationshipTFSDK{}, modeltest.Keys(models.SemanticModelRelationshipAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelMetricTFSDK{}, modeltest.Keys(models.SemanticModelMetricAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelAIContextTFSDK{}, modeltest.Keys(models.SemanticModelAIContextAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.SemanticModelCustomExtensionTFSDK{}, modeltest.Keys(models.SemanticModelCustomExtensionAttrTypes()))
}

// TestSemanticModelResourceCreatePayload asserts the exact request body: it is
// the SemanticModelCreateRequest example of semantic-models.yaml.
func TestSemanticModelResourceCreatePayload(t *testing.T) {
	ctx := context.Background()
	var received []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models" {
			http.NotFound(w, r)
			return
		}
		received, _ = io.ReadAll(r.Body)
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: planValue(t, ctx, schemaObj, createModel(t, ctx))}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	const want = `{
		"name": "sales_model",
		"comment": "Governed sales definitions",
		"definition": {
			"aiContext": {
				"instructions": "Use certified sales metrics for revenue questions",
				"synonyms": ["sales semantics"],
				"confidence": 0.95
			},
			"datasets": [
				{
					"name": "orders",
					"source": {"namespace": ["sales", "mart"], "name": "orders"},
					"primaryKey": ["order_id"],
					"uniqueKeys": [],
					"description": "Governed order facts",
					"aiContext": "Use completed orders for revenue",
					"fields": [
						{
							"name": "order_time",
							"expression": {"dialects": [{"dialect": "ANSI_SQL", "expression": "order_time"}]},
							"dimension": {"isTime": true},
							"label": "Order time",
							"datatype": "DateTimeTz"
						},
						{
							"name": "order_amount",
							"expression": {"dialects": [{"dialect": "TRINO", "expression": "order_amount"}]},
							"description": "Order amount before refunds",
							"datatype": "Decimal",
							"customExtensions": [{"vendorName": "example", "data": "{\"semantic_type\":\"money\"}"}]
						},
						{
							"name": "order_id",
							"expression": {"dialects": [{"dialect": "ANSI_SQL", "expression": "order_id"}]}
						},
						{
							"name": "customer_id",
							"expression": {"dialects": [{"dialect": "ANSI_SQL", "expression": "customer_id"}]}
						}
					],
					"customExtensions": []
				},
				{
					"name": "customers",
					"source": {"namespace": ["sales", "mart"], "name": "customers"},
					"fields": [
						{
							"name": "customer_id",
							"expression": {"dialects": [{"dialect": "ANSI_SQL", "expression": "customer_id"}]}
						}
					]
				}
			],
			"relationships": [
				{
					"name": "orders_to_customers",
					"from": "orders",
					"to": "customers",
					"fromColumns": ["customer_id"],
					"toColumns": ["customer_id"]
				}
			],
			"metrics": [
				{
					"name": "total_revenue",
					"expression": {"dialects": [{"dialect": "ANSI_SQL", "expression": "SUM(orders.order_amount)"}]},
					"description": "Total revenue across all orders",
					"datatype": "Decimal",
					"aiContext": {"examples": ["What was revenue last month?"]}
				}
			],
			"customExtensions": [{"vendorName": "example", "data": "{\"certified\":true}"}]
		},
		"properties": {"domain": "sales"}
	}`
	assertJSONEqual(t, want, received)

	var state models.SemanticModelResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.ID.ValueString() != "ml.sales.mart.sales_model" {
		t.Errorf("id = %q, want ml.sales.mart.sales_model", state.ID.ValueString())
	}
	if state.Revision.ValueInt64() != 2 {
		t.Errorf("revision = %d, want 2", state.Revision.ValueInt64())
	}
	if state.Status.ValueString() != models.SemanticModelStatusPublished {
		t.Errorf("status = %q, want PUBLISHED", state.Status.ValueString())
	}
	if state.Definition.IsNull() {
		t.Error("definition must be populated in state")
	}
	if state.Audit.IsNull() {
		t.Error("audit must be populated in state")
	}
}

// TestSemanticModelResourceReadNotFound proves a model the server reports as
// gone is removed from state.
func TestSemanticModelResourceReadNotFound(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, models.ErrorResponse{Code: 1003, Type: "NoSuchSemanticModelException", Message: "Semantic Model does not exist"})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	resp := &resource.ReadResponse{State: stateValue(t, ctx, schemaObj, state)}
	r.Read(ctx, resource.ReadRequest{State: stateValue(t, ctx, schemaObj, state)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("a 404 must remove the resource from state")
	}
}

// TestSemanticModelResourceReadRefreshesDefinition proves Read writes the
// server definition, status and revision into state.
func TestSemanticModelResourceReadRefreshesDefinition(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	state.Revision = types.Int64Value(1)
	resp := &resource.ReadResponse{State: stateValue(t, ctx, schemaObj, state)}
	r.Read(ctx, resource.ReadRequest{State: stateValue(t, ctx, schemaObj, state)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var refreshed models.SemanticModelResourceTFModel
	if diags := resp.State.Get(ctx, &refreshed); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if refreshed.Revision.ValueInt64() != 2 {
		t.Errorf("revision = %d, want 2", refreshed.Revision.ValueInt64())
	}
	if refreshed.PublishedBy.ValueString() != "gravitino" {
		t.Errorf("published_by = %q, want gravitino", refreshed.PublishedBy.ValueString())
	}
	if refreshed.Definition.IsNull() {
		t.Error("definition must be refreshed from the server")
	}
}

// TestSemanticModelResourceUpdateReplacesDefinition proves a changed definition
// is sent as replaceDefinition with the revision last read as expectedRevision.
func TestSemanticModelResourceUpdateReplacesDefinition(t *testing.T) {
	ctx := context.Background()
	var received []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model" {
			http.NotFound(w, r)
			return
		}
		received, _ = io.ReadAll(r.Body)
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	plan := state
	plan.Definition = definitionValue(t, ctx, testDefinition())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planValue(t, ctx, schemaObj, plan),
		State: stateValue(t, ctx, schemaObj, state),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	var body struct {
		ExpectedRevision int32                    `json:"expectedRevision"`
		Updates          []map[string]interface{} `json:"updates"`
	}
	if err := json.Unmarshal(received, &body); err != nil {
		t.Fatalf("invalid request body %s: %v", string(received), err)
	}
	if body.ExpectedRevision != 2 {
		t.Errorf("expectedRevision = %d, want 2", body.ExpectedRevision)
	}
	if len(body.Updates) != 1 {
		t.Fatalf("updates = %v, want exactly replaceDefinition", body.Updates)
	}
	if body.Updates[0]["@type"] != "replaceDefinition" {
		t.Errorf("update type = %v, want replaceDefinition", body.Updates[0]["@type"])
	}
	if _, ok := body.Updates[0]["definition"]; !ok {
		t.Error("replaceDefinition must carry the definition")
	}
}

// TestSemanticModelResourceUpdateConflict proves a 409 from a stale revision
// becomes an actionable diagnostic instead of the server's opaque conflict.
func TestSemanticModelResourceUpdateConflict(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, models.ErrorResponse{Code: 1012, Type: "OptimisticLockException", Message: "The Semantic Model changed during the internal transaction"})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	plan := state
	plan.Definition = definitionValue(t, ctx, testDefinition())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planValue(t, ctx, schemaObj, plan),
		State: stateValue(t, ctx, schemaObj, state),
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a conflict diagnostic")
	}
	if !diagnosticsContain(resp.Diagnostics, "changed after revision 2 was read") {
		t.Errorf("diagnostics = %v, want the revision conflict message", resp.Diagnostics)
	}
}

// TestSemanticModelResourceUpdateRenameAndMove proves a rename/move is sent as
// the only update of its batch and the following read uses the new path.
func TestSemanticModelResourceUpdateRenameAndMove(t *testing.T) {
	ctx := context.Background()
	var (
		renameBody []byte
		readPath   string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model":
			renameBody, _ = io.ReadAll(r.Body)
			moved := testSemanticModel("sales_model_v2")
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: moved})
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/catalogs/sales/schemas/curated/semantic-models/sales_model_v2":
			readPath = r.URL.Path
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model_v2")})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	plan := state
	plan.Name = types.StringValue("sales_model_v2")
	plan.Schema = types.StringValue("curated")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planValue(t, ctx, schemaObj, plan),
		State: stateValue(t, ctx, schemaObj, state),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	var body struct {
		Updates []map[string]interface{} `json:"updates"`
	}
	if err := json.Unmarshal(renameBody, &body); err != nil {
		t.Fatalf("invalid rename body %s: %v", string(renameBody), err)
	}
	if len(body.Updates) != 1 {
		t.Fatalf("rename batch = %v, want exactly one rename update", body.Updates)
	}
	update := body.Updates[0]
	if update["@type"] != "rename" || update["newName"] != "sales_model_v2" || update["newSchemaName"] != "curated" {
		t.Errorf("rename update = %v, want newName/newSchemaName", update)
	}

	if readPath == "" {
		t.Error("the model must be read back from the new path after the move")
	}

	var updated models.SemanticModelResourceTFModel
	if diags := resp.State.Get(ctx, &updated); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if updated.ID.ValueString() != "ml.sales.curated.sales_model_v2" {
		t.Errorf("id = %q, want ml.sales.curated.sales_model_v2", updated.ID.ValueString())
	}
}

// TestSemanticModelResourceUpdateCommentAndProperties proves comment and
// property changes share one batch and use the documented update types.
func TestSemanticModelResourceUpdateCommentAndProperties(t *testing.T) {
	ctx := context.Background()
	var received []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.NotFound(w, r)
			return
		}
		received, _ = io.ReadAll(r.Body)
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	plan := state
	plan.Comment = types.StringNull()
	plan.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"domain": types.StringValue("commerce"),
		"team":   types.StringValue("sales"),
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planValue(t, ctx, schemaObj, plan),
		State: stateValue(t, ctx, schemaObj, state),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	var body struct {
		ExpectedRevision int32                    `json:"expectedRevision"`
		Updates          []map[string]interface{} `json:"updates"`
	}
	if err := json.Unmarshal(received, &body); err != nil {
		t.Fatalf("invalid body %s: %v", string(received), err)
	}
	if body.ExpectedRevision != 2 {
		t.Errorf("expectedRevision = %d, want 2", body.ExpectedRevision)
	}
	types := make([]string, 0, len(body.Updates))
	for _, update := range body.Updates {
		types = append(types, update["@type"].(string))
	}
	sortStrings(types)
	want := []string{"setProperty", "setProperty", "updateComment"}
	if !reflect.DeepEqual(types, want) {
		t.Errorf("update types = %v, want %v", types, want)
	}
	for _, update := range body.Updates {
		if update["@type"] == "updateComment" {
			if value, ok := update["newComment"]; !ok || value != nil {
				t.Errorf("newComment = %v (present %v), want JSON null to clear it", value, ok)
			}
		}
	}
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// TestSemanticModelResourceUpdateNoChangesReadsBack proves an apply without an
// API update still refreshes the computed fields.
func TestSemanticModelResourceUpdateNoChangesReadsBack(t *testing.T) {
	ctx := context.Background()
	reads := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			reads++
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	schemaObj := resourceSchema(t, r)

	state := stateModel(t, ctx)
	plan := state
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planValue(t, ctx, schemaObj, plan),
		State: stateValue(t, ctx, schemaObj, state),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}
	if reads == 0 {
		t.Error("an update without API changes must read the model back")
	}
}

// TestSemanticModelResourceDelete proves a drop is sent and an already-missing
// model is treated as success.
func TestSemanticModelResourceDelete(t *testing.T) {
	ctx := context.Background()

	for _, testCase := range []struct {
		name       string
		statusCode int
	}{
		{name: "dropped", statusCode: http.StatusOK},
		{name: "already gone", statusCode: http.StatusNotFound},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			called := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model" {
					http.NotFound(w, r)
					return
				}
				called = true
				w.WriteHeader(testCase.statusCode)
				writeJSON(w, models.DropResponse{Code: 0, Dropped: true})
			}))
			defer server.Close()

			r := newResource(t, server.URL)
			schemaObj := resourceSchema(t, r)
			state := stateModel(t, ctx)

			resp := &resource.DeleteResponse{State: stateValue(t, ctx, schemaObj, state)}
			r.Delete(ctx, resource.DeleteRequest{State: stateValue(t, ctx, schemaObj, state)}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
			}
			if !called {
				t.Error("the drop request was not sent")
			}
		})
	}
}

func TestSemanticModelResourceImportState(t *testing.T) {
	ctx := context.Background()
	schemaObj := resourceSchema(t, newResource(t, "http://127.0.0.1:1"))

	for _, testCase := range []struct {
		id        string
		wantParts []string
		expectErr bool
	}{
		{id: "ml.sales.mart.sales_model", wantParts: []string{"ml", "sales", "mart", "sales_model"}},
		{id: "ml.sales.mart", expectErr: true},
		{id: "ml..mart.sales_model", expectErr: true},
	} {
		raw, err := types.ObjectNull(objectType(t, schemaObj).AttributeTypes()).ToTerraformValue(ctx)
		if err != nil {
			t.Fatalf("failed to build empty state: %v", err)
		}
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schemaObj, Raw: raw}}
		r := newResource(t, "http://127.0.0.1:1")
		r.ImportState(ctx, resource.ImportStateRequest{ID: testCase.id}, resp)

		if testCase.expectErr {
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for import id %q", testCase.id)
			}
			continue
		}
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected error for import id %q: %v", testCase.id, resp.Diagnostics)
		}
		for i, attribute := range []string{"metalake", "catalog", "schema", "name"} {
			var got types.String
			if diags := resp.State.GetAttribute(ctx, path.Root(attribute), &got); diags.HasError() {
				t.Fatalf("failed to read %s: %v", attribute, diags)
			}
			if got.ValueString() != testCase.wantParts[i] {
				t.Errorf("%s = %q, want %q", attribute, got.ValueString(), testCase.wantParts[i])
			}
		}
	}
}

// TestSemanticModelResourceRejectedBeforeGravitino200 proves the version gate
// fails with an explicit diagnostic.
func TestSemanticModelResourceRejectedBeforeGravitino200(t *testing.T) {
	ctx := context.Background()
	called := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/version" {
			writeJSON(w, models.VersionResponse{Code: 0, Version: models.Version{Version: "1.3.1"}})
			return
		}
		called = true
		http.NotFound(w, r)
	}))
	defer server.Close()

	r := newResource(t, server.URL)
	_, _ = r.Client.ResolveServerVersion(ctx)
	schemaObj := resourceSchema(t, r)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: planValue(t, ctx, schemaObj, createModel(t, ctx))}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	if !diagnosticsContain(resp.Diagnostics, "requires Gravitino >= 2.0.0") {
		t.Errorf("diagnostics = %v, want the 2.0.0 gate", resp.Diagnostics)
	}
	if called {
		t.Error("no API request may be sent to an unsupported server")
	}
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
	_ = json.NewEncoder(w).Encode(value)
}
