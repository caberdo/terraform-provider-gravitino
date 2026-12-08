package semantic_model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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

// testSemanticModel is the SemanticModelResponse example of
// semantic-models.yaml.
func testSemanticModel() models.SemanticModel {
	emptyFields := []models.SemanticModelField{}
	emptyRelationships := []models.SemanticModelRelationship{}
	emptyMetrics := []models.SemanticModelMetric{}
	emptyExtensions := []models.SemanticModelCustomExtension{}
	return models.SemanticModel{
		Revision:    2,
		Status:      models.SemanticModelStatusPublished,
		PublishedBy: "gravitino",
		PublishedAt: "2026-01-02T00:00:00Z",
		Name:        "sales_model",
		Comment:     "Governed sales definitions",
		Definition: models.SemanticModelDefinition{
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
		},
		Properties: map[string]string{"domain": "sales"},
		Audit:      testAudit(),
	}
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
	_ = json.NewEncoder(w).Encode(value)
}

func newDataSource(t *testing.T, serverURL string, factory func() datasource.DataSource) datasource.DataSource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	d := factory()
	if configurable, ok := d.(datasource.DataSourceWithConfigure); ok {
		configureResp := &datasource.ConfigureResponse{}
		configurable.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: c}, configureResp)
		if configureResp.Diagnostics.HasError() {
			t.Fatalf("configure diagnostics: %v", configureResp.Diagnostics)
		}
	}
	return d
}

func readSchema(t *testing.T, d datasource.DataSource) dsschema.Schema {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func configRaw(t *testing.T, ctx context.Context, schemaObj dsschema.Schema, model any) tftypes.Value {
	t.Helper()
	objType, ok := schemaObj.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("expected object type, got %T", schemaObj.Type())
	}
	object, diags := types.ObjectValueFrom(ctx, objType.AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build config object: %v", diags)
	}
	raw, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert config: %v", err)
	}
	return raw
}

// runRead invokes Read with the given config model and returns the response.
func runRead(t *testing.T, ctx context.Context, d datasource.DataSource, config any) *datasource.ReadResponse {
	t.Helper()
	schemaObj := readSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configRaw(t, ctx, schemaObj, config)}}, resp)
	return resp
}

func TestSemanticModelDataSourceModelsMatchSchema(t *testing.T) {
	d := NewDataSource()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, models.SemanticModelDataSourceTFModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	listResp := &datasource.SchemaResponse{}
	NewListDataSource().Schema(context.Background(), datasource.SchemaRequest{}, listResp)
	modeltest.AssertSchemaMatches(t, models.SemanticModelsDataSourceTFModel{}, listResp.Schema.Attributes, listResp.Schema.Blocks)
	modeltest.AssertAttributesMatch(t, models.SemanticModelListEntryTFModel{}, modeltest.Keys(models.SemanticModelListEntryAttrTypes()))

	revisionResp := &datasource.SchemaResponse{}
	NewRevisionsDataSource().Schema(context.Background(), datasource.SchemaRequest{}, revisionResp)
	modeltest.AssertSchemaMatches(t, models.SemanticModelRevisionsDataSourceTFModel{}, revisionResp.Schema.Attributes, revisionResp.Schema.Blocks)

	metricsResp := &datasource.SchemaResponse{}
	NewMetricsDataSource().Schema(context.Background(), datasource.SchemaRequest{}, metricsResp)
	modeltest.AssertSchemaMatches(t, models.SemanticModelMetricsDataSourceTFModel{}, metricsResp.Schema.Attributes, metricsResp.Schema.Blocks)

	datasetsResp := &datasource.SchemaResponse{}
	NewDatasetsDataSource().Schema(context.Background(), datasource.SchemaRequest{}, datasetsResp)
	modeltest.AssertSchemaMatches(t, models.SemanticModelDatasetsDataSourceTFModel{}, datasetsResp.Schema.Attributes, datasetsResp.Schema.Blocks)

	ossieResp := &datasource.SchemaResponse{}
	NewOssieDataSource().Schema(context.Background(), datasource.SchemaRequest{}, ossieResp)
	modeltest.AssertSchemaMatches(t, models.SemanticModelOssieDataSourceTFModel{}, ossieResp.Schema.Attributes, ossieResp.Schema.Blocks)
}

func TestSemanticModelDataSourceRead(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel()})
	}))
	defer server.Close()

	d := newDataSource(t, server.URL, NewDataSource)
	resp := runRead(t, ctx, d, models.SemanticModelDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Name:        types.StringValue("sales_model"),
		Comment:     types.StringNull(),
		Definition:  types.ObjectNull(models.SemanticModelDefinitionAttrTypes()),
		Properties:  types.MapNull(types.StringType),
		Revision:    types.Int64Null(),
		Status:      types.StringNull(),
		PublishedBy: types.StringNull(),
		PublishedAt: types.StringNull(),
		Audit:       types.ObjectNull(models.AuditAttrTypes),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.SemanticModelDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Revision.ValueInt64() != 2 {
		t.Errorf("revision = %d, want 2", state.Revision.ValueInt64())
	}
	if state.Status.ValueString() != models.SemanticModelStatusPublished {
		t.Errorf("status = %q, want PUBLISHED", state.Status.ValueString())
	}
	if state.Definition.IsNull() || state.Definition.IsUnknown() {
		t.Error("definition must be populated")
	}
	if state.Properties.IsNull() {
		t.Error("properties must be populated")
	}
	if state.Audit.IsNull() {
		t.Error("audit must be populated")
	}
}

func TestSemanticModelDataSourceReadError(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, models.ErrorResponse{Code: 1003, Type: "NoSuchSemanticModelException", Message: "Semantic Model does not exist"})
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewDataSource), models.SemanticModelDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Name:        types.StringValue("sales_model"),
		Comment:     types.StringNull(),
		Definition:  types.ObjectNull(models.SemanticModelDefinitionAttrTypes()),
		Properties:  types.MapNull(types.StringType),
		Revision:    types.Int64Null(),
		Status:      types.StringNull(),
		PublishedBy: types.StringNull(),
		PublishedAt: types.StringNull(),
		Audit:       types.ObjectNull(models.AuditAttrTypes),
	})
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a missing model")
	}
}

func TestSemanticModelsDataSourceRead(t *testing.T) {
	ctx := context.Background()
	gets := make([]string, 0, 2)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models" {
			writeJSON(w, models.SemanticModelListResponse{Code: 0, Identifiers: []models.NameIdentifier{
				{Namespace: []string{"ml", "sales", "mart"}, Name: "sales_model"},
				{Namespace: []string{"ml", "sales", "mart"}, Name: "finance_model"},
			}})
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/") {
			gets = append(gets, r.URL.Path)
			writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel()})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewListDataSource), models.SemanticModelsDataSourceTFModel{
		Metalake:       types.StringValue("ml"),
		Catalog:        types.StringValue("sales"),
		Schema:         types.StringValue("mart"),
		SemanticModels: types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelListEntryAttrTypes()}),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got models.SemanticModelsDataSourceTFModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(got.SemanticModels.Elements()) != 2 {
		t.Fatalf("semantic_models entries = %d, want 2", len(got.SemanticModels.Elements()))
	}
	if len(gets) != 2 {
		t.Errorf("per-model reads = %v, want two", gets)
	}
}

func TestSemanticModelOssieDataSourceRead(t *testing.T) {
	ctx := context.Background()
	document := []byte("version: \"0.2.0.dev0\"\nname: sales_model\ndatasets: []\n")
	query := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model/ossie" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(document)
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewOssieDataSource), models.SemanticModelOssieDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Name:        types.StringValue("sales_model"),
		Revision:    types.StringNull(),
		Format:      types.StringNull(),
		Document:    types.StringNull(),
		ContentType: types.StringNull(),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.SemanticModelOssieDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Document.ValueString() != string(document) {
		t.Errorf("document was re-encoded\n got: %q\nwant: %q", state.Document.ValueString(), string(document))
	}
	if state.ContentType.ValueString() != "application/yaml" {
		t.Errorf("content_type = %q, want application/yaml", state.ContentType.ValueString())
	}
	if state.Revision.ValueString() != "latest" || state.Format.ValueString() != "yaml" {
		t.Errorf("revision/format = %q/%q, want latest/yaml", state.Revision.ValueString(), state.Format.ValueString())
	}
	if query != "format=yaml" {
		t.Errorf("query = %q, want format=yaml", query)
	}
}

func TestSemanticModelOssieDataSourceReadRevisionJSON(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model/revisions/1/ossie" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("format") != "json" {
			http.Error(w, "missing format", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.2.0.dev0","name":"sales_model","datasets":[]}`))
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewOssieDataSource), models.SemanticModelOssieDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Name:        types.StringValue("sales_model"),
		Revision:    types.StringValue("1"),
		Format:      types.StringValue("json"),
		Document:    types.StringNull(),
		ContentType: types.StringNull(),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
}

func TestSemanticModelRevisionsDataSourceRead(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model/revisions" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, models.SemanticModelRevisionListResponse{Code: 0, Revisions: []models.SemanticModelRevision{
			{Revision: 2, Status: models.SemanticModelStatusPublished, PublishedBy: "gravitino", PublishedAt: "2026-01-02T00:00:00Z", Audit: testAudit()},
			{Revision: 1, Status: models.SemanticModelStatusDraft, Audit: testAudit()},
		}})
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewRevisionsDataSource), models.SemanticModelRevisionsDataSourceTFModel{
		Metalake:  types.StringValue("ml"),
		Catalog:   types.StringValue("sales"),
		Schema:    types.StringValue("mart"),
		Name:      types.StringValue("sales_model"),
		Revisions: types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelRevisionAttrTypes()}),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.SemanticModelRevisionsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Revisions.Elements()) != 2 {
		t.Fatalf("revisions = %d, want 2", len(state.Revisions.Elements()))
	}
}

func TestSemanticModelMetricsDataSourceRead(t *testing.T) {
	ctx := context.Background()
	query := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-model-metrics" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		writeJSON(w, models.SemanticModelMetricListResponse{Code: 0, Identifiers: []models.NameIdentifier{
			{Namespace: []string{"ml", "sales", "mart", "sales_model"}, Name: "total_revenue"},
		}})
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewMetricsDataSource), models.SemanticModelMetricsDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Details:     types.BoolValue(false),
		Identifiers: types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelIdentifierAttrTypes()}),
		Metrics:     types.ListNull(types.ObjectType{AttrTypes: metricInfoAttrTypes()}),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if query != "" {
		t.Errorf("query = %q, want none for details=false", query)
	}
	var state models.SemanticModelMetricsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Identifiers.Elements()) != 1 {
		t.Errorf("identifiers = %d, want 1", len(state.Identifiers.Elements()))
	}
	if !state.Metrics.IsNull() {
		t.Error("metrics must be null when details is false")
	}
}

func TestSemanticModelMetricsDataSourceReadDetails(t *testing.T) {
	ctx := context.Background()
	query := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		writeJSON(w, models.SemanticModelMetricListResponse{Code: 0, Metrics: []models.SemanticModelMetricInfo{
			{
				Namespace: []string{"ml", "sales", "mart", "sales_model"},
				Metric: models.SemanticModelMetric{
					Name:       "total_revenue",
					Expression: models.SemanticModelExpression{Dialects: []models.SemanticModelDialectExpression{{Dialect: "ANSI_SQL", Expression: "SUM(orders.amount)"}}},
				},
			},
		}})
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewMetricsDataSource), models.SemanticModelMetricsDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Details:     types.BoolValue(true),
		Identifiers: types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelIdentifierAttrTypes()}),
		Metrics:     types.ListNull(types.ObjectType{AttrTypes: metricInfoAttrTypes()}),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if query != "details=true" {
		t.Errorf("query = %q, want details=true", query)
	}
	var state models.SemanticModelMetricsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Metrics.Elements()) != 1 {
		t.Errorf("metrics = %d, want 1", len(state.Metrics.Elements()))
	}
	if !state.Identifiers.IsNull() {
		t.Error("identifiers must be null when details is true")
	}
}

func TestSemanticModelDatasetsDataSourceRead(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/objects/table/sales.mart.orders/semantic-model-datasets" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, models.IdentifiersResponse{Code: 0, Identifiers: []models.NameIdentifier{
			{Namespace: []string{"ml", "sales", "mart", "sales_model"}, Name: "orders"},
			{Namespace: []string{"ml", "sales", "mart", "sales_model"}, Name: "manager"},
		}})
	}))
	defer server.Close()

	resp := runRead(t, ctx, newDataSource(t, server.URL, NewDatasetsDataSource), models.SemanticModelDatasetsDataSourceTFModel{
		Metalake:       types.StringValue("ml"),
		ObjectType:     types.StringValue("table"),
		ObjectFullName: types.StringValue("sales.mart.orders"),
		Datasets:       types.ListNull(types.ObjectType{AttrTypes: models.SemanticModelIdentifierAttrTypes()}),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	var state models.SemanticModelDatasetsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Datasets.Elements()) != 2 {
		t.Errorf("datasets = %d, want 2", len(state.Datasets.Elements()))
	}
	first, ok := state.Datasets.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("dataset entry = %T, want types.Object", state.Datasets.Elements()[0])
	}
	name, ok := first.Attributes()["name"].(types.String)
	if !ok || name.ValueString() != "orders" {
		t.Errorf("first dataset name = %v, want orders", first.Attributes()["name"])
	}
}

func TestSemanticModelDataSourcesRejectedBeforeGravitino200(t *testing.T) {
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

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	if _, err := c.ResolveServerVersion(ctx); err != nil {
		t.Fatalf("ResolveServerVersion() error = %v", err)
	}
	d := NewDataSource().(*SemanticModelDataSource)
	d.SetClient(c)

	resp := runRead(t, ctx, d, models.SemanticModelDataSourceTFModel{
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Name:        types.StringValue("sales_model"),
		Comment:     types.StringNull(),
		Definition:  types.ObjectNull(models.SemanticModelDefinitionAttrTypes()),
		Properties:  types.MapNull(types.StringType),
		Revision:    types.Int64Null(),
		Status:      types.StringNull(),
		PublishedBy: types.StringNull(),
		PublishedAt: types.StringNull(),
		Audit:       types.ObjectNull(models.AuditAttrTypes),
	})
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

// diagnosticsContain reports whether any diagnostic summary or detail contains
// want.
func diagnosticsContain(diags diag.Diagnostics, want string) bool {
	for _, diagnostic := range diags {
		if strings.Contains(diagnostic.Summary(), want) || strings.Contains(diagnostic.Detail(), want) {
			return true
		}
	}
	return false
}
