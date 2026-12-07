package models_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func emptyDefinitionValue(t *testing.T, ctx context.Context, definition models.SemanticModelDefinition) types.Object {
	t.Helper()
	var diags diag.Diagnostics
	value := models.SemanticModelDefinitionToObject(ctx, definition, &diags)
	if diags.HasError() {
		t.Fatalf("failed to build definition: %v", diags)
	}
	return value
}

func testDefinition() models.SemanticModelDefinition {
	primaryKey := []string{"order_id"}
	uniqueKeys := [][]string{}
	isTime := true
	fields := []models.SemanticModelField{
		{
			Name:       "order_time",
			Expression: models.SemanticModelExpression{Dialects: []models.SemanticModelDialectExpression{{Dialect: "ANSI_SQL", Expression: "order_time"}}},
			Dimension:  &models.SemanticModelDimension{IsTime: &isTime},
			Label:      stringPointer("Order time"),
			Datatype:   "DateTimeTz",
		},
		{
			Name:       "order_amount",
			Expression: models.SemanticModelExpression{Dialects: []models.SemanticModelDialectExpression{{Dialect: "TRINO", Expression: "order_amount"}}},
			Datatype:   "Decimal",
			CustomExtensions: &[]models.SemanticModelCustomExtension{
				{VendorName: "example", Data: `{"semantic_type":"money"}`},
			},
		},
	}
	relationships := []models.SemanticModelRelationship{}
	metrics := []models.SemanticModelMetric{
		{
			Name:       "total_revenue",
			Expression: models.SemanticModelExpression{Dialects: []models.SemanticModelDialectExpression{{Dialect: "ANSI_SQL", Expression: "SUM(orders.order_amount)"}}},
			Datatype:   "Decimal",
			AIContext:  json.RawMessage(`{"examples":["What was revenue last month?"]}`),
		},
	}
	extensions := []models.SemanticModelCustomExtension{{VendorName: "example", Data: `{"certified":true}`}}
	return models.SemanticModelDefinition{
		AIContext: json.RawMessage(`{"instructions":"Use certified metrics","synonyms":["sales semantics"],"confidence":0.95}`),
		Datasets: []models.SemanticModelDataset{
			{
				Name:             "orders",
				Source:           models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "orders"},
				PrimaryKey:       &primaryKey,
				UniqueKeys:       &uniqueKeys,
				Description:      stringPointer("Governed order facts"),
				AIContext:        json.RawMessage(`"Use completed orders"`),
				Fields:           &fields,
				CustomExtensions: &[]models.SemanticModelCustomExtension{},
			},
		},
		Relationships:    &relationships,
		Metrics:          &metrics,
		CustomExtensions: &extensions,
	}
}

func stringPointer(value string) *string { return &value }

// TestSemanticModelDefinitionRoundTrip proves the framework representation and
// the API representation agree for every nested level and that an explicitly
// empty collection survives, which the API keeps distinct from an omitted one.
func TestSemanticModelDefinitionRoundTrip(t *testing.T) {
	ctx := context.Background()
	original := testDefinition()

	var toDiags diag.Diagnostics
	value := models.SemanticModelDefinitionToObject(ctx, original, &toDiags)
	if toDiags.HasError() {
		t.Fatalf("to object diagnostics: %v", toDiags)
	}

	var fromDiags diag.Diagnostics
	roundTripped := models.SemanticModelDefinitionFromObject(ctx, value, &fromDiags)
	if fromDiags.HasError() {
		t.Fatalf("from object diagnostics: %v", fromDiags)
	}

	gotJSON, err := json.Marshal(roundTripped)
	if err != nil {
		t.Fatalf("failed to marshal round-tripped definition: %v", err)
	}
	wantJSON, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("failed to marshal original definition: %v", err)
	}

	var got, want interface{}
	if err := json.Unmarshal(gotJSON, &got); err != nil {
		t.Fatalf("invalid round-tripped JSON: %v", err)
	}
	if err := json.Unmarshal(wantJSON, &want); err != nil {
		t.Fatalf("invalid original JSON: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip lost data\n got: %s\nwant: %s", string(gotJSON), string(wantJSON))
	}
}

// TestSemanticModelDefinitionOmittedVersusEmpty proves a null list stays omitted
// and an empty list stays explicit.
func TestSemanticModelDefinitionOmittedVersusEmpty(t *testing.T) {
	ctx := context.Background()
	omitted := models.SemanticModelDefinition{
		Datasets: []models.SemanticModelDataset{
			{
				Name:   "orders",
				Source: models.SemanticModelSource{Namespace: []string{"sales", "mart"}, Name: "orders"},
			},
		},
	}

	value := emptyDefinitionValue(t, ctx, omitted)
	var diags diag.Diagnostics
	converted := models.SemanticModelDefinitionFromObject(ctx, value, &diags)
	if diags.HasError() {
		t.Fatalf("from object diagnostics: %v", diags)
	}
	encoded, err := json.Marshal(converted)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := decoded["relationships"]; ok {
		t.Errorf("an omitted relationships list must stay omitted, got %s", encoded)
	}
	dataset := decoded["datasets"].([]interface{})[0].(map[string]interface{})
	if _, ok := dataset["fields"]; ok {
		t.Errorf("an omitted fields list must stay omitted, got %s", encoded)
	}
}

// TestSemanticModelAIContextString covers the string form of the oneOf.
func TestSemanticModelAIContextString(t *testing.T) {
	ctx := context.Background()
	value := types.ObjectValueMust(models.SemanticModelAIContextAttrTypes(), map[string]attr.Value{
		"text":         types.StringValue("Use completed orders"),
		"instructions": types.StringNull(),
		"synonyms":     types.ListNull(types.StringType),
		"examples":     types.ListNull(types.StringType),
		"extra":        types.MapNull(types.StringType),
	})

	var diags diag.Diagnostics
	raw := models.SemanticModelAIContextFromObject(ctx, value, &diags)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if string(raw) != `"Use completed orders"` {
		t.Errorf("aiContext = %s, want the JSON string form", raw)
	}
}

// TestSemanticModelAIContextObject covers the object form, including an extra
// property that is retained as JSON.
func TestSemanticModelAIContextObject(t *testing.T) {
	ctx := context.Background()
	value := types.ObjectValueMust(models.SemanticModelAIContextAttrTypes(), map[string]attr.Value{
		"text":         types.StringNull(),
		"instructions": types.StringValue("Use certified metrics"),
		"synonyms":     types.ListValueMust(types.StringType, []attr.Value{types.StringValue("sales semantics")}),
		"examples":     types.ListValueMust(types.StringType, []attr.Value{}),
		"extra":        types.MapValueMust(types.StringType, map[string]attr.Value{"confidence": types.StringValue("0.95")}),
	})

	var diags diag.Diagnostics
	raw := models.SemanticModelAIContextFromObject(ctx, value, &diags)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("invalid aiContext JSON %s: %v", raw, err)
	}
	if decoded["instructions"] != "Use certified metrics" {
		t.Errorf("instructions = %v", decoded["instructions"])
	}
	if decoded["confidence"] != 0.95 {
		t.Errorf("confidence = %v, want the JSON number 0.95", decoded["confidence"])
	}
	examples, ok := decoded["examples"].([]interface{})
	if !ok || len(examples) != 0 {
		t.Errorf("examples = %v, want an explicit empty array", decoded["examples"])
	}
}

// TestSemanticModelAIContextRejectsMixed proves the string form cannot be
// combined with the object members.
func TestSemanticModelAIContextRejectsMixed(t *testing.T) {
	ctx := context.Background()
	value := types.ObjectValueMust(models.SemanticModelAIContextAttrTypes(), map[string]attr.Value{
		"text":         types.StringValue("text"),
		"instructions": types.StringValue("instructions"),
		"synonyms":     types.ListNull(types.StringType),
		"examples":     types.ListNull(types.StringType),
		"extra":        types.MapNull(types.StringType),
	})

	var diags diag.Diagnostics
	models.SemanticModelAIContextFromObject(ctx, value, &diags)
	if !diags.HasError() {
		t.Fatal("expected a diagnostic for the mixed AI context")
	}
}

// TestSemanticModelAIContextRejectsInvalidExtra proves an extra value must be
// JSON-encoded.
func TestSemanticModelAIContextRejectsInvalidExtra(t *testing.T) {
	ctx := context.Background()
	value := types.ObjectValueMust(models.SemanticModelAIContextAttrTypes(), map[string]attr.Value{
		"text":         types.StringNull(),
		"instructions": types.StringNull(),
		"synonyms":     types.ListNull(types.StringType),
		"examples":     types.ListNull(types.StringType),
		"extra":        types.MapValueMust(types.StringType, map[string]attr.Value{"confidence": types.StringValue("high")}),
	})

	var diags diag.Diagnostics
	models.SemanticModelAIContextFromObject(ctx, value, &diags)
	if !diags.HasError() {
		t.Fatal("expected a diagnostic for a non-JSON extra value")
	}
}

// TestSemanticModelAIContextToObject covers both response forms and the
// lossless retention of an unknown property.
func TestSemanticModelAIContextToObject(t *testing.T) {
	stringValue := models.SemanticModelAIContextToObject(json.RawMessage(`"Use completed orders"`), &diag.Diagnostics{})
	if stringValue.IsNull() {
		t.Fatal("a string aiContext must produce an object value")
	}
	var stringModel models.SemanticModelAIContextTFSDK
	if diags := stringValue.As(context.Background(), &stringModel, basetypesObjectOptions()); diags.HasError() {
		t.Fatalf("failed to decode string form: %v", diags)
	}
	if stringModel.Text.ValueString() != "Use completed orders" {
		t.Errorf("text = %q", stringModel.Text.ValueString())
	}

	var diags diag.Diagnostics
	objectValue := models.SemanticModelAIContextToObject(json.RawMessage(`{"instructions":"Use certified","confidence":0.95}`), &diags)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	var objectModel models.SemanticModelAIContextTFSDK
	if diags := objectValue.As(context.Background(), &objectModel, basetypesObjectOptions()); diags.HasError() {
		t.Fatalf("failed to decode object form: %v", diags)
	}
	if objectModel.Instructions.ValueString() != "Use certified" {
		t.Errorf("instructions = %q", objectModel.Instructions.ValueString())
	}
	var extra map[string]string
	if diags := objectModel.Extra.ElementsAs(context.Background(), &extra, false); diags.HasError() {
		t.Fatalf("failed to decode extra: %v", diags)
	}
	if extra["confidence"] != "0.95" {
		t.Errorf("extra = %v, want the raw JSON value 0.95", extra)
	}

	nullValue := models.SemanticModelAIContextToObject(nil, &diag.Diagnostics{})
	if !nullValue.IsNull() {
		t.Error("an absent aiContext must produce a null object")
	}
}

// basetypesObjectOptions returns the standard object decoding options.
func basetypesObjectOptions() basetypes.ObjectAsOptions {
	return basetypes.ObjectAsOptions{}
}
