package kb_article_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/datasources/kb_article"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func newDataSource(t *testing.T, constructor func() datasource.DataSource, serverURL string) datasource.DataSource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	d := constructor()
	if configurable, ok := d.(datasource.DataSourceWithConfigure); ok {
		configureResp := &datasource.ConfigureResponse{}
		configurable.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: c}, configureResp)
		if configureResp.Diagnostics.HasError() {
			t.Fatalf("configure diagnostics: %v", configureResp.Diagnostics)
		}
	}
	return d
}

func dataSourceSchema(t *testing.T, d datasource.DataSource) dschema.Schema {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func dataSourceObjectType(t *testing.T, schemaObj dschema.Schema) types.ObjectType {
	t.Helper()
	objType, ok := schemaObj.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("expected object type, got %T", schemaObj.Type())
	}
	return objType
}

func testMetadata() models.ArticleMetadata {
	return models.ArticleMetadata{
		Name:    "revenue-guide",
		Title:   "Revenue guide",
		Status:  models.ArticleStatusPublished,
		Domains: []string{"Finance"},
		Terms: []models.ArticleTerm{
			{Name: "net-revenue", Status: "APPROVED"},
		},
		Objects: []models.ArticleObjectIdentifier{
			{Type: "TABLE", Namespace: []string{"iceberg", "sales"}, Name: "orders"},
		},
		Comment:         "Guide",
		Synonyms:        []string{"revenue"},
		SourceReference: "https://example.com/revenue",
		Properties:      map[string]string{"team": "finance"},
		Owner:           &models.ArticleOwner{Name: "finance-team", Type: "group"},
		RevisionToken:   "rev-1",
	}
}

func getDataSourceConfig(schemaObj dschema.Schema) models.KbArticleDataSourceTFModel {
	return models.KbArticleDataSourceTFModel{
		Metalake:        types.StringValue("ml"),
		Name:            types.StringValue("revenue-guide"),
		Title:           types.StringNull(),
		Body:            types.ObjectNull(models.ArticleBodyAttrTypes()),
		Status:          types.StringNull(),
		Domains:         types.SetNull(types.StringType),
		Terms:           types.SetNull(types.StringType),
		Objects:         types.ListNull(types.ObjectType{AttrTypes: models.ArticleObjectAttrTypes()}),
		Comment:         types.StringNull(),
		Synonyms:        types.SetNull(types.StringType),
		SourceReference: types.StringNull(),
		Properties:      types.MapNull(types.StringType),
		Owner:           types.ObjectNull(models.ArticleOwnerAttrTypes()),
		Audit:           types.ObjectNull(models.AuditAttrTypes),
		RevisionToken:   types.StringNull(),
	}
}

func TestKbArticleDataSourceMetadata(t *testing.T) {
	tests := []struct {
		constructor func() datasource.DataSource
		want        string
	}{
		{kb_article.NewDataSource, "gravitino_kb_article"},
		{kb_article.NewListDataSource, "gravitino_kb_articles"},
		{kb_article.NewTermsDataSource, "gravitino_kb_article_terms"},
		{kb_article.NewObjectsDataSource, "gravitino_kb_article_objects"},
	}

	for _, tt := range tests {
		d := tt.constructor()
		var resp datasource.MetadataResponse
		d.Metadata(context.Background(), datasource.MetadataRequest{}, &resp)
		if resp.TypeName != tt.want {
			t.Errorf("type name = %q, want %q", resp.TypeName, tt.want)
		}
	}
}

func TestKbArticleDataSourcesModelsMatchSchema(t *testing.T) {
	tests := []struct {
		name        string
		constructor func() datasource.DataSource
		model       any
	}{
		{"get", kb_article.NewDataSource, models.KbArticleDataSourceTFModel{}},
		{"list", kb_article.NewListDataSource, models.KbArticlesDataSourceTFModel{}},
		{"terms", kb_article.NewTermsDataSource, models.KbArticleTermsDataSourceTFModel{}},
		{"objects", kb_article.NewObjectsDataSource, models.KbArticleObjectsDataSourceTFModel{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schemaObj := dataSourceSchema(t, tt.constructor())
			modeltest.AssertSchemaMatches(t, tt.model, schemaObj.Attributes, schemaObj.Blocks)
		})
	}

	modeltest.AssertAttributesMatch(t, models.KbArticleSummaryTFModel{}, modeltest.Keys(models.ArticleSummaryAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.ArticleTermTFSDK{}, modeltest.Keys(models.ArticleTermAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.ArticleBodyTFSDK{}, modeltest.Keys(models.ArticleBodyAttrTypes()))
}

func TestKbArticleDataSourceRead(t *testing.T) {
	ctx := context.Background()
	var paths []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.URL.Path {
		case "/api/metalakes/ml/kb-articles/revenue-guide":
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testMetadata()})
		case "/api/metalakes/ml/kb-articles/revenue-guide/content":
			_ = json.NewEncoder(w).Encode(models.ArticleContentResponse{
				Code:          0,
				Body:          models.ArticleBody{Format: models.ArticleFormatMarkdown, Content: "# Revenue\n\nExcludes refunds."},
				RevisionToken: "rev-content",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	d := newDataSource(t, kb_article.NewDataSource, server.URL)
	schemaObj := dataSourceSchema(t, d)
	config := getDataSourceConfig(schemaObj)
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.KbArticleDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Title.ValueString() != "Revenue guide" {
		t.Errorf("title = %q", state.Title.ValueString())
	}
	if state.RevisionToken.ValueString() != "rev-content" {
		t.Errorf("revision_token = %q, want the content snapshot token", state.RevisionToken.ValueString())
	}
	var bodyDiags diag.Diagnostics
	body := models.ArticleBodyFromObject(ctx, state.Body, &bodyDiags)
	if bodyDiags.HasError() {
		t.Fatalf("body diagnostics: %v", bodyDiags)
	}
	if body == nil || body.Content.ValueString() != "# Revenue\n\nExcludes refunds." {
		t.Errorf("body = %#v", body)
	}
	if len(setStrings(state.Terms)) != 1 {
		t.Errorf("terms = %v", setStrings(state.Terms))
	}
	var objectDiags diag.Diagnostics
	objects := models.ArticleObjectsFromList(ctx, state.Objects, &objectDiags)
	if objectDiags.HasError() {
		t.Fatalf("object diagnostics: %v", objectDiags)
	}
	if len(objects) != 1 || objects[0].Name.ValueString() != "orders" {
		t.Errorf("objects = %#v", objects)
	}
	if len(paths) != 2 {
		t.Errorf("requests = %v, want metadata + content", paths)
	}
}

func TestKbArticleDataSourceListFilters(t *testing.T) {
	ctx := context.Background()
	var query string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/kb-articles" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(models.ArticleListResponse{
			Code:    0,
			HasMore: true,
			Articles: []models.ArticleSummary{
				{
					Name:         "revenue-guide",
					Title:        "Revenue guide",
					Status:       models.ArticleStatusPublished,
					Domains:      []string{"Finance"},
					Owner:        &models.ArticleOwner{Name: "finance-team", Type: "group"},
					Terms:        []models.ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}},
					TermsHasMore: true,
				},
			},
		})
	}))
	defer server.Close()

	d := newDataSource(t, kb_article.NewListDataSource, server.URL)
	schemaObj := dataSourceSchema(t, d)
	config := models.KbArticlesDataSourceTFModel{
		Metalake:          types.StringValue("ml"),
		Q:                 types.StringValue("revenue"),
		Domain:            types.StringValue("Finance"),
		Status:            types.StringValue(models.ArticleStatusPublished),
		Owner:             types.StringValue("group:Finance"),
		Term:              types.StringValue("net-revenue"),
		ObjectType:        types.StringValue("TABLE"),
		Namespace:         stringList("iceberg", "sales"),
		Name:              types.StringValue("orders"),
		IncludeDeprecated: types.BoolValue(true),
		Limit:             types.Int64Value(5),
		Offset:            types.Int64Value(10),
		Articles:          types.ListNull(types.ObjectType{AttrTypes: models.ArticleSummaryAttrTypes()}),
		HasMore:           types.BoolNull(),
	}
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	const want = "domain=Finance&includeDeprecated=true&limit=5&name=orders&namespace=iceberg&namespace=sales&objectType=TABLE&offset=10&owner=group%3AFinance&q=revenue&status=PUBLISHED&term=net-revenue"
	if query != want {
		t.Errorf("query = %q, want %q", query, want)
	}

	var state models.KbArticlesDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !state.HasMore.ValueBool() {
		t.Error("has_more must be true")
	}
	entries := state.Articles.Elements()
	if len(entries) != 1 {
		t.Fatalf("articles = %d, want 1", len(entries))
	}
	entry, ok := entries[0].(types.Object)
	if !ok {
		t.Fatalf("article entry = %T", entries[0])
	}
	if entry.Attributes()["name"].(types.String).ValueString() != "revenue-guide" {
		t.Errorf("name = %v", entry.Attributes()["name"])
	}
	if !entry.Attributes()["terms_has_more"].(types.Bool).ValueBool() {
		t.Error("terms_has_more must be exposed")
	}
}

func TestKbArticleTermsDataSourcePagination(t *testing.T) {
	ctx := context.Background()
	var query string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/kb-articles/revenue-guide/terms" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{
			Code:    0,
			HasMore: true,
			Terms:   []models.ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}},
		})
	}))
	defer server.Close()

	d := newDataSource(t, kb_article.NewTermsDataSource, server.URL)
	schemaObj := dataSourceSchema(t, d)
	config := models.KbArticleTermsDataSourceTFModel{
		Metalake: types.StringValue("ml"),
		Name:     types.StringValue("revenue-guide"),
		Limit:    types.Int64Value(50),
		Offset:   types.Int64Value(100),
		Terms:    types.ListNull(types.ObjectType{AttrTypes: models.ArticleTermAttrTypes()}),
		HasMore:  types.BoolNull(),
	}
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if query != "limit=50&offset=100" {
		t.Errorf("query = %q, want limit=50&offset=100", query)
	}

	var state models.KbArticleTermsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !state.HasMore.ValueBool() {
		t.Error("has_more must be true")
	}
	if len(state.Terms.Elements()) != 1 {
		t.Errorf("terms = %d, want 1", len(state.Terms.Elements()))
	}
}

func TestKbArticleObjectsDataSourcePagination(t *testing.T) {
	ctx := context.Background()
	var query string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/kb-articles/revenue-guide/objects" {
			http.NotFound(w, r)
			return
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(models.ArticleAssetBindingsResponse{
			Code:    0,
			HasMore: false,
			Objects: []models.ArticleObjectIdentifier{{Type: "COLUMN", Namespace: []string{"iceberg", "sales", "orders"}, Name: "total.amount"}},
		})
	}))
	defer server.Close()

	d := newDataSource(t, kb_article.NewObjectsDataSource, server.URL)
	schemaObj := dataSourceSchema(t, d)
	config := models.KbArticleObjectsDataSourceTFModel{
		Metalake: types.StringValue("ml"),
		Name:     types.StringValue("revenue-guide"),
		Limit:    types.Int64Null(),
		Offset:   types.Int64Null(),
		Objects:  types.ListNull(types.ObjectType{AttrTypes: models.ArticleObjectAttrTypes()}),
		HasMore:  types.BoolNull(),
	}
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if query != "" {
		t.Errorf("query = %q, want no limit/offset when unset", query)
	}

	var state models.KbArticleObjectsDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.HasMore.ValueBool() {
		t.Error("has_more must be false")
	}
	objects := state.Objects.Elements()
	if len(objects) != 1 {
		t.Fatalf("objects = %d, want 1", len(objects))
	}
	namespace := objects[0].(types.Object).Attributes()["namespace"].(types.List)
	if len(namespace.Elements()) != 3 {
		t.Errorf("namespace = %v, want three components", namespace)
	}
}

func TestKbArticleDataSourcesRejectServerBefore200(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1"}}`))
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	if err := c.DetectServerVersion(ctx); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	d := kb_article.NewListDataSource().(*kb_article.KbArticlesDataSource)
	d.SetClient(c)
	schemaObj := dataSourceSchema(t, d)
	config := models.KbArticlesDataSourceTFModel{
		Metalake:          types.StringValue("ml"),
		Q:                 types.StringNull(),
		Domain:            types.StringNull(),
		Status:            types.StringNull(),
		Owner:             types.StringNull(),
		Term:              types.StringNull(),
		ObjectType:        types.StringNull(),
		Namespace:         types.ListNull(types.StringType),
		Name:              types.StringNull(),
		IncludeDeprecated: types.BoolNull(),
		Limit:             types.Int64Null(),
		Offset:            types.Int64Null(),
		Articles:          types.ListNull(types.ObjectType{AttrTypes: models.ArticleSummaryAttrTypes()}),
		HasMore:           types.BoolNull(),
	}
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	first := resp.Diagnostics[0]
	if !strings.Contains(first.Summary(), "2.0.0") || !strings.Contains(first.Detail(), "1.3.1") {
		t.Errorf("diagnostic = %q / %q, want 2.0.0 required and 1.3.1 detected", first.Summary(), first.Detail())
	}
}

func setStrings(value types.Set) []string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]string, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		result = append(result, element.(types.String).ValueString())
	}
	return result
}

func stringList(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

// TestKbArticleDataSourceReadCompletesPaginatedBindings proves the get data
// source follows a truncated metadata preview through the binding endpoints.
func TestKbArticleDataSourceReadCompletesPaginatedBindings(t *testing.T) {
	ctx := context.Background()
	var termOffsets, objectOffsets int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.URL.Path {
		case "/api/metalakes/ml/kb-articles/revenue-guide":
			metadata := testMetadata()
			metadata.TermsHasMore = true
			metadata.ObjectsHasMore = true
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: metadata})
		case "/api/metalakes/ml/kb-articles/revenue-guide/content":
			_ = json.NewEncoder(w).Encode(models.ArticleContentResponse{Code: 0, Body: models.ArticleBody{Format: "MARKDOWN", Content: "body"}, RevisionToken: "rev"})
		case "/api/metalakes/ml/kb-articles/revenue-guide/terms":
			termOffsets++
			if r.URL.Query().Get("offset") == "" {
				_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{Code: 0, Terms: []models.ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}}, HasMore: true})
				return
			}
			_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{Code: 0, Terms: []models.ArticleTerm{{Name: "revenue-recognition", Status: "APPROVED"}}})
		case "/api/metalakes/ml/kb-articles/revenue-guide/objects":
			objectOffsets++
			if r.URL.Query().Get("offset") == "" {
				_ = json.NewEncoder(w).Encode(models.ArticleAssetBindingsResponse{Code: 0, Objects: []models.ArticleObjectIdentifier{{Type: "TABLE", Namespace: []string{"iceberg", "sales"}, Name: "orders"}}, HasMore: true})
				return
			}
			_ = json.NewEncoder(w).Encode(models.ArticleAssetBindingsResponse{Code: 0, Objects: []models.ArticleObjectIdentifier{{Type: "COLUMN", Namespace: []string{"iceberg", "sales", "orders"}, Name: "total.amount"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	d := newDataSource(t, kb_article.NewDataSource, server.URL)
	schemaObj := dataSourceSchema(t, d)
	config := getDataSourceConfig(schemaObj)
	configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), config)
	configVal, _ := configObj.ToTerraformValue(ctx)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	var state models.KbArticleDataSourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if terms := setStrings(state.Terms); len(terms) != 2 {
		t.Errorf("terms = %v, want both pages", terms)
	}
	var diags diag.Diagnostics
	if objects := models.ArticleObjectsFromList(ctx, state.Objects, &diags); len(objects) != 2 {
		t.Errorf("objects = %d, want both pages", len(objects))
	}
	if termOffsets != 2 || objectOffsets != 2 {
		t.Errorf("binding requests = %d terms / %d objects, want 2 each", termOffsets, objectOffsets)
	}
}

// TestKbArticleDataSourceReadReportsErrors covers the API failure paths of the
// get, list and binding data sources.
func TestKbArticleDataSourceReadReportsErrors(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		constructor func() datasource.DataSource
		config      func(dschema.Schema) any
		handler     http.HandlerFunc
	}{
		{
			name:        "get metadata",
			constructor: kb_article.NewDataSource,
			config: func(schemaObj dschema.Schema) any {
				return getDataSourceConfig(schemaObj)
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
		{
			name:        "get content",
			constructor: kb_article.NewDataSource,
			config: func(schemaObj dschema.Schema) any {
				return getDataSourceConfig(schemaObj)
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				if strings.HasSuffix(r.URL.Path, "/content") {
					http.Error(w, "boom", http.StatusInternalServerError)
					return
				}
				_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testMetadata()})
			},
		},
		{
			name:        "list",
			constructor: kb_article.NewListDataSource,
			config: func(schemaObj dschema.Schema) any {
				return models.KbArticlesDataSourceTFModel{
					Metalake:          types.StringValue("ml"),
					Q:                 types.StringNull(),
					Domain:            types.StringNull(),
					Status:            types.StringNull(),
					Owner:             types.StringNull(),
					Term:              types.StringNull(),
					ObjectType:        types.StringNull(),
					Namespace:         types.ListNull(types.StringType),
					Name:              types.StringNull(),
					IncludeDeprecated: types.BoolNull(),
					Limit:             types.Int64Null(),
					Offset:            types.Int64Null(),
					Articles:          types.ListNull(types.ObjectType{AttrTypes: models.ArticleSummaryAttrTypes()}),
					HasMore:           types.BoolNull(),
				}
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
		{
			name:        "terms",
			constructor: kb_article.NewTermsDataSource,
			config: func(schemaObj dschema.Schema) any {
				return models.KbArticleTermsDataSourceTFModel{
					Metalake: types.StringValue("ml"),
					Name:     types.StringValue("revenue-guide"),
					Limit:    types.Int64Null(),
					Offset:   types.Int64Null(),
					Terms:    types.ListNull(types.ObjectType{AttrTypes: models.ArticleTermAttrTypes()}),
					HasMore:  types.BoolNull(),
				}
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
		{
			name:        "objects",
			constructor: kb_article.NewObjectsDataSource,
			config: func(schemaObj dschema.Schema) any {
				return models.KbArticleObjectsDataSourceTFModel{
					Metalake: types.StringValue("ml"),
					Name:     types.StringValue("revenue-guide"),
					Limit:    types.Int64Null(),
					Offset:   types.Int64Null(),
					Objects:  types.ListNull(types.ObjectType{AttrTypes: models.ArticleObjectAttrTypes()}),
					HasMore:  types.BoolNull(),
				}
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()

			d := newDataSource(t, tt.constructor, server.URL)
			schemaObj := dataSourceSchema(t, d)
			configObj, _ := types.ObjectValueFrom(ctx, dataSourceObjectType(t, schemaObj).AttributeTypes(), tt.config(schemaObj))
			configVal, _ := configObj.ToTerraformValue(ctx)

			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}
			d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: configVal}}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
		})
	}
}
