package kb_article_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	kbarticle "github.com/gravitino/terraform-provider-gravitino/internal/resources/kb_article"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// testArticleAudit is the audit block of an ArticleMetadata example.
func testArticleAudit() *models.Audit {
	create, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	return &models.Audit{
		Creator:          "gravitino",
		CreateTime:       &create,
		LastModifier:     "gravitino",
		LastModifiedTime: &create,
	}
}

// testArticleMetadata returns the metadata the mock server reports for
// revenue-guide. The term and asset previews match the create payload, so the
// applied state is equal to the plan.
func testArticleMetadata(name string) models.ArticleMetadata {
	return models.ArticleMetadata{
		Name:    name,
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
		Audit:           testArticleAudit(),
		RevisionToken:   "rev-1",
	}
}

func testArticleBody() models.ArticleBody {
	return models.ArticleBody{Format: models.ArticleFormatMarkdown, Content: "Revenue excludes refunds."}
}

func newKbArticleResource(t *testing.T, serverURL string) *kbarticle.KbArticleResource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	r := kbarticle.NewKbArticleResource().(*kbarticle.KbArticleResource)
	r.SetClient(c)
	return r
}

func kbArticleSchema(t *testing.T, r *kbarticle.KbArticleResource) rschema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func kbArticleObjectType(t *testing.T, schemaObj rschema.Schema) types.ObjectType {
	t.Helper()
	objType, ok := schemaObj.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("expected object type, got %T", schemaObj.Type())
	}
	return objType
}

func stringSetValue(values ...string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func stringListValue(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

func articleObjectsValue(t *testing.T, ctx context.Context, objects ...models.ArticleObjectTFSDK) types.List {
	t.Helper()
	var diags diag.Diagnostics
	value := models.ArticleObjectsToList(ctx, objects, &diags)
	if diags.HasError() {
		t.Fatalf("failed to build objects: %v", diags)
	}
	return value
}

func articleBodyValue(t *testing.T, ctx context.Context, body models.ArticleBody) types.Object {
	t.Helper()
	var diags diag.Diagnostics
	value := models.ArticleBodyToObject(ctx, models.ArticleBodyToTFSDK(body), &diags)
	if diags.HasError() {
		t.Fatalf("failed to build body: %v", diags)
	}
	return value
}

// articleCreateModel builds a plan that mirrors the ArticleCreateRequest
// example in kb-articles.yaml.
func articleCreateModel(t *testing.T, ctx context.Context) models.KbArticleResourceTFModel {
	t.Helper()
	return models.KbArticleResourceTFModel{
		ID:       types.StringUnknown(),
		Metalake: types.StringValue("ml"),
		Name:     types.StringValue("revenue-guide"),
		Title:    types.StringValue("Revenue guide"),
		Body:     articleBodyValue(t, ctx, testArticleBody()),
		Status:   types.StringValue(models.ArticleStatusPublished),
		Domains:  stringSetValue("Finance"),
		Terms:    stringSetValue("net-revenue"),
		Objects: articleObjectsValue(t, ctx, models.ArticleObjectTFSDK{
			Type:      types.StringValue("TABLE"),
			Namespace: stringListValue("iceberg", "sales"),
			Name:      types.StringValue("orders"),
		}),
		Comment:         types.StringValue("Guide"),
		Synonyms:        stringSetValue("revenue"),
		SourceReference: types.StringValue("https://example.com/revenue"),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{
			"team": types.StringValue("finance"),
		}),
		Owner:         types.ObjectUnknown(models.ArticleOwnerAttrTypes()),
		Audit:         types.ObjectUnknown(models.AuditAttrTypes),
		RevisionToken: types.StringUnknown(),
	}
}

// articleStateModel builds the prior state for an update or read.
func articleStateModel(t *testing.T, ctx context.Context) models.KbArticleResourceTFModel {
	t.Helper()
	state := articleCreateModel(t, ctx)
	state.ID = types.StringValue("ml.revenue-guide")
	state.Owner = types.ObjectValueMust(models.ArticleOwnerAttrTypes(), map[string]attr.Value{
		"name": types.StringValue("finance-team"),
		"type": types.StringValue("GROUP"),
	})
	state.Audit = types.ObjectValueMust(models.AuditAttrTypes, map[string]attr.Value{
		"creator":            types.StringValue("gravitino"),
		"create_time":        types.StringValue("2026-01-01T00:00:00Z"),
		"last_modifier":      types.StringValue("gravitino"),
		"last_modified_time": types.StringValue("2026-01-01T00:00:00Z"),
	})
	state.RevisionToken = types.StringValue("rev-1")
	return state
}

func TestKbArticleResourceMetadata(t *testing.T) {
	r := kbarticle.NewKbArticleResource()
	var resp resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{}, &resp)
	if resp.TypeName != "gravitino_kb_article" {
		t.Errorf("type name = %q, want gravitino_kb_article", resp.TypeName)
	}
}

func TestKbArticleResourceSchema(t *testing.T) {
	schemaObj := kbArticleSchema(t, newKbArticleResource(t, "http://127.0.0.1:1"))

	for _, name := range []string{
		"id", "metalake", "name", "title", "body", "status", "domains", "terms", "objects",
		"comment", "synonyms", "source_reference", "properties", "owner", "audit", "revision_token",
	} {
		if _, ok := schemaObj.Attributes[name]; !ok {
			t.Errorf("schema is missing attribute %q", name)
		}
	}

	body, ok := schemaObj.Attributes["body"].(rschema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("body = %T, want schema.SingleNestedAttribute", schemaObj.Attributes["body"])
	}
	if !body.Required {
		t.Error("body must be required (ArticleCreateRequest requires title and body)")
	}
	for _, name := range []string{"format", "content"} {
		if _, ok := body.Attributes[name]; !ok {
			t.Errorf("body is missing %q", name)
		}
	}
	if len(body.Attributes["format"].(rschema.StringAttribute).Validators) == 0 {
		t.Error("body.format must enforce MARKDOWN/HTML")
	}
	if len(body.Attributes["content"].(rschema.StringAttribute).Validators) == 0 {
		t.Error("body.content must reject an empty body")
	}

	objects, ok := schemaObj.Attributes["objects"].(rschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("objects = %T, want schema.ListNestedAttribute", schemaObj.Attributes["objects"])
	}
	if !objects.Optional || !objects.Computed {
		t.Error("objects must be optional+computed")
	}
	for _, name := range []string{"type", "namespace", "name"} {
		if _, ok := objects.NestedObject.Attributes[name]; !ok {
			t.Errorf("objects is missing %q", name)
		}
	}
	if len(objects.NestedObject.Attributes["type"].(rschema.StringAttribute).Validators) == 0 {
		t.Error("objects.type must enforce the ArticleObjectIdentifier enum")
	}

	status := schemaObj.Attributes["status"].(rschema.StringAttribute)
	if status.Default == nil {
		t.Error("status must default to PUBLISHED")
	}
	if len(status.Validators) == 0 {
		t.Error("status must enforce the ArticleStatus enum")
	}

	domains := schemaObj.Attributes["domains"].(rschema.SetAttribute)
	if !domains.Optional || !domains.Computed {
		t.Error("domains must be optional+computed")
	}
	if len(domains.Validators) == 0 {
		t.Error("domains must enforce GoverningDomain maxItems 1")
	}

	if !schemaObj.Attributes["name"].(rschema.StringAttribute).Computed {
		t.Error("name must be computed because the server generates it when omitted")
	}
}

// TestKbArticleResourceModelsMatchSchema keeps the resource model and every
// nested model in lockstep with the schema.
func TestKbArticleResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	kbarticle.NewKbArticleResource().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}

	modeltest.AssertSchemaMatches(t, models.KbArticleResourceTFModel{}, resp.Schema.Attributes, resp.Schema.Blocks)
	modeltest.AssertAttributesMatch(t, models.ArticleBodyTFSDK{}, modeltest.Keys(models.ArticleBodyAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.ArticleObjectTFSDK{}, modeltest.Keys(models.ArticleObjectAttrTypes()))
	modeltest.AssertAttributesMatch(t, models.ArticleOwnerTFSDK{}, modeltest.Keys(models.ArticleOwnerAttrTypes()))
}

// TestKbArticleResourceCreatePayload asserts the exact request body sent to
// Gravitino. The expectation is the ArticleCreateRequest example from
// kb-articles.yaml.
func TestKbArticleResourceCreatePayload(t *testing.T) {
	ctx := context.Background()
	var received []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/metalakes/ml/kb-articles" {
			http.NotFound(w, r)
			return
		}
		received, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testArticleMetadata("revenue-guide")})
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	planModel := articleCreateModel(t, ctx)

	planObj, diags := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), planModel)
	if diags.HasError() {
		t.Fatalf("failed to build plan: %v", diags)
	}
	planVal, err := planObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert plan: %v", err)
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: planVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	const want = `{
		"name": "revenue-guide",
		"title": "Revenue guide",
		"body": {"format": "MARKDOWN", "content": "Revenue excludes refunds."},
		"status": "PUBLISHED",
		"domains": ["Finance"],
		"terms": ["net-revenue"],
		"objects": [{"type": "TABLE", "namespace": ["iceberg", "sales"], "name": "orders"}],
		"comment": "Guide",
		"synonyms": ["revenue"],
		"sourceReference": "https://example.com/revenue",
		"properties": {"team": "finance"}
	}`
	assertJSONEqual(t, want, received)

	var state models.KbArticleResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.ID.ValueString() != "ml.revenue-guide" {
		t.Errorf("id = %q, want ml.revenue-guide", state.ID.ValueString())
	}
	if state.Name.ValueString() != "revenue-guide" {
		t.Errorf("name = %q, want revenue-guide", state.Name.ValueString())
	}
	if state.RevisionToken.ValueString() != "rev-1" {
		t.Errorf("revision_token = %q, want rev-1", state.RevisionToken.ValueString())
	}
	if state.Owner.IsNull() {
		t.Error("owner must be populated from the response")
	}
	if state.Audit.IsNull() {
		t.Error("audit must be populated from the response")
	}
}

// TestKbArticleResourceCreateGeneratesName covers the server-generated name:
// an omitted name is left out of the request and read back into state.
func TestKbArticleResourceCreateGeneratesName(t *testing.T) {
	ctx := context.Background()
	var received []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/metalakes/ml/kb-articles" {
			http.NotFound(w, r)
			return
		}
		received, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testArticleMetadata("revenue-guide-generated")})
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	planModel := articleCreateModel(t, ctx)
	planModel.Name = types.StringUnknown()

	planObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), planModel)
	planVal, err := planObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert plan: %v", err)
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: planVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	var request models.ArticleCreateRequest
	if err := json.Unmarshal(received, &request); err != nil {
		t.Fatalf("invalid request body: %v", err)
	}
	if request.Name != "" {
		t.Errorf("name = %q, want it omitted so the server generates one", request.Name)
	}

	var state models.KbArticleResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Name.ValueString() != "revenue-guide-generated" {
		t.Errorf("name = %q, want the generated name", state.Name.ValueString())
	}
	if state.ID.ValueString() != "ml.revenue-guide-generated" {
		t.Errorf("id = %q", state.ID.ValueString())
	}
}

// TestKbArticleResourceBodyRoundTrip proves the body content is carried as a
// plain string: quotes, backslashes, newlines and non-ASCII text survive the
// request and the content read without being JSON encoded a second time.
func TestKbArticleResourceBodyRoundTrip(t *testing.T) {
	ctx := context.Background()
	const content = "# Revenue\n\nA \"quote\", a backslash \\ and an em dash — ✓."
	body := models.ArticleBody{Format: models.ArticleFormatMarkdown, Content: content}

	var received []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/kb-articles":
			received, _ = io.ReadAll(r.Body)
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testArticleMetadata("revenue-guide")})
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/kb-articles/revenue-guide":
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: testArticleMetadata("revenue-guide")})
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/kb-articles/revenue-guide/content":
			_ = json.NewEncoder(w).Encode(models.ArticleContentResponse{Code: 0, Body: body, RevisionToken: "rev-1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	attrTypes := kbArticleObjectType(t, schemaObj).AttributeTypes()

	planModel := articleCreateModel(t, ctx)
	planModel.Body = articleBodyValue(t, ctx, body)
	planObj, _ := types.ObjectValueFrom(ctx, attrTypes, planModel)
	planVal, _ := planObj.ToTerraformValue(ctx)

	createResp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: planVal}}, createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", createResp.Diagnostics)
	}

	var request models.ArticleCreateRequest
	if err := json.Unmarshal(received, &request); err != nil {
		t.Fatalf("invalid request body: %v", err)
	}
	if request.Body.Content != content {
		t.Errorf("request body.content = %q, want %q", request.Body.Content, content)
	}
	if request.Body.Format != models.ArticleFormatMarkdown {
		t.Errorf("request body.format = %q", request.Body.Format)
	}
	// A double-encoded body would arrive as a JSON string beginning with a
	// quote; the plain content must not.
	if strings.HasPrefix(request.Body.Content, `"`) {
		t.Errorf("body.content looks re-encoded: %q", request.Body.Content)
	}

	stateModel := articleStateModel(t, ctx)
	stateObj, _ := types.ObjectValueFrom(ctx, attrTypes, stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)
	readResp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", readResp.Diagnostics)
	}

	var state models.KbArticleResourceTFModel
	if diags := readResp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	var bodyDiags diag.Diagnostics
	got := models.ArticleBodyFromObject(ctx, state.Body, &bodyDiags)
	if bodyDiags.HasError() {
		t.Fatalf("body diagnostics: %v", bodyDiags)
	}
	if got == nil || got.Content.ValueString() != content {
		t.Errorf("state body.content = %#v, want %q", got, content)
	}
	if got.Format.ValueString() != models.ArticleFormatMarkdown {
		t.Errorf("state body.format = %q", got.Format.ValueString())
	}
}

// TestKbArticleResourceCreate_RejectsServerBefore200 asserts the knowledge base
// API is refused with a version diagnostic on Gravitino 1.3.1, before the
// article is created.
func TestKbArticleResourceCreate_RejectsServerBefore200(t *testing.T) {
	ctx := context.Background()
	var posts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/version":
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1"}}`))
		case r.Method == http.MethodPost:
			posts++
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	if err := c.DetectServerVersion(ctx); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	r := kbarticle.NewKbArticleResource().(*kbarticle.KbArticleResource)
	r.SetClient(c)
	schemaObj := kbArticleSchema(t, r)

	planModel := articleCreateModel(t, ctx)
	planObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), planModel)
	planVal, _ := planObj.ToTerraformValue(ctx)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: planVal}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic before the knowledge base API is called")
	}
	first := resp.Diagnostics[0]
	if !strings.Contains(first.Summary(), "2.0.0") {
		t.Errorf("summary = %q, want the required server version", first.Summary())
	}
	if !strings.Contains(first.Detail(), "1.3.1") {
		t.Errorf("detail = %q, want the detected server version", first.Detail())
	}
	if posts != 0 {
		t.Errorf("the article must not be created, got %d POST requests", posts)
	}
}

// TestKbArticleResourceReadCompletesPaginatedBindings proves a truncated
// metadata preview is completed through the paginated binding endpoints.
func TestKbArticleResourceReadCompletesPaginatedBindings(t *testing.T) {
	ctx := context.Background()
	var termQueries, objectQueries []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.URL.Path {
		case "/api/metalakes/ml/kb-articles/revenue-guide":
			metadata := testArticleMetadata("revenue-guide")
			metadata.Terms = []models.ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}}
			metadata.TermsHasMore = true
			metadata.Objects = []models.ArticleObjectIdentifier{{Type: "TABLE", Namespace: []string{"iceberg", "sales"}, Name: "orders"}}
			metadata.ObjectsHasMore = true
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: metadata})
		case "/api/metalakes/ml/kb-articles/revenue-guide/content":
			_ = json.NewEncoder(w).Encode(models.ArticleContentResponse{Code: 0, Body: testArticleBody(), RevisionToken: "rev-1"})
		case "/api/metalakes/ml/kb-articles/revenue-guide/terms":
			termQueries = append(termQueries, r.URL.RawQuery)
			if r.URL.Query().Get("offset") == "" {
				_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{Code: 0, Terms: []models.ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}}, HasMore: true})
				return
			}
			_ = json.NewEncoder(w).Encode(models.ArticleTermBindingsResponse{Code: 0, Terms: []models.ArticleTerm{{Name: "revenue-recognition", Status: "APPROVED"}}})
		case "/api/metalakes/ml/kb-articles/revenue-guide/objects":
			objectQueries = append(objectQueries, r.URL.RawQuery)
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

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	stateModel := articleStateModel(t, ctx)
	stateObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var state models.KbArticleResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	gotTerms := setStrings(state.Terms)
	sort.Strings(gotTerms)
	if strings.Join(gotTerms, ",") != "net-revenue,revenue-recognition" {
		t.Errorf("terms = %v, want both pages", gotTerms)
	}
	var objectDiags diag.Diagnostics
	objects := models.ArticleObjectsFromList(ctx, state.Objects, &objectDiags)
	if objectDiags.HasError() {
		t.Fatalf("object diagnostics: %v", objectDiags)
	}
	if len(objects) != 2 {
		t.Errorf("objects = %d, want both pages", len(objects))
	}
	if len(termQueries) != 2 || len(objectQueries) != 2 {
		t.Errorf("binding requests = %d terms / %d objects, want 2 each", len(termQueries), len(objectQueries))
	}
	if termQueries[1] != "limit=1000&offset=1" {
		t.Errorf("second term query = %q, want limit=1000&offset=1", termQueries[1])
	}
}

func TestKbArticleResourceReadNotFoundRemovesState(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":1003,"type":"NoSuchArticleException","message":"article is gone"}`))
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	stateModel := articleStateModel(t, ctx)
	stateObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("a 404 must remove the article from state")
	}
}

// TestKbArticleResourceUpdatePayload asserts every update operation, including
// the grown governing domain, in one atomic PUT.
func TestKbArticleResourceUpdatePayload(t *testing.T) {
	ctx := context.Background()
	var received []byte
	var deleted []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
			_, _ = w.Write([]byte(`{"code":0}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/metalakes/ml/kb-articles/revenue-guide":
			received, _ = io.ReadAll(r.Body)
			metadata := testArticleMetadata("revenue-guide")
			metadata.Title = "Revenue guide v2"
			metadata.Status = models.ArticleStatusDraft
			metadata.Comment = "Updated"
			metadata.SourceReference = "https://example.com/revenue/v2"
			metadata.Synonyms = []string{"turnover"}
			metadata.Domains = []string{"Legal"}
			metadata.Properties = map[string]string{"team": "finance", "audience": "analysts"}
			metadata.Terms = []models.ArticleTerm{{Name: "revenue-recognition", Status: "APPROVED"}}
			metadata.Objects = []models.ArticleObjectIdentifier{
				{Type: "TABLE", Namespace: []string{"iceberg", "sales"}, Name: "orders"},
				{Type: "COLUMN", Namespace: []string{"iceberg", "sales", "orders"}, Name: "total.amount"},
			}
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: metadata})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	attrTypes := kbArticleObjectType(t, schemaObj).AttributeTypes()
	stateModel := articleStateModel(t, ctx)
	stateModel.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"team": types.StringValue("finance"),
		"drop": types.StringValue("old"),
	})
	stateModel.Terms = stringSetValue("net-revenue")
	stateModel.Objects = articleObjectsValue(t, ctx,
		models.ArticleObjectTFSDK{Type: types.StringValue("TABLE"), Namespace: stringListValue("iceberg", "sales"), Name: types.StringValue("orders")},
	)

	planModel := articleStateModel(t, ctx)
	planModel.Title = types.StringValue("Revenue guide v2")
	planModel.Body = articleBodyValue(t, ctx, models.ArticleBody{Format: models.ArticleFormatHTML, Content: "<p>Revenue includes refunds.</p>"})
	planModel.Status = types.StringValue(models.ArticleStatusDraft)
	planModel.Comment = types.StringValue("Updated")
	planModel.SourceReference = types.StringValue("https://example.com/revenue/v2")
	planModel.Synonyms = stringSetValue("turnover")
	planModel.Domains = stringSetValue("Legal")
	planModel.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"team":     types.StringValue("finance"),
		"audience": types.StringValue("analysts"),
	})
	planModel.Terms = stringSetValue("revenue-recognition")
	planModel.Objects = articleObjectsValue(t, ctx,
		models.ArticleObjectTFSDK{Type: types.StringValue("TABLE"), Namespace: stringListValue("iceberg", "sales"), Name: types.StringValue("orders")},
		models.ArticleObjectTFSDK{Type: types.StringValue("COLUMN"), Namespace: stringListValue("iceberg", "sales", "orders"), Name: types.StringValue("total.amount")},
	)
	planModel.RevisionToken = types.StringUnknown()

	stateObj, _ := types.ObjectValueFrom(ctx, attrTypes, stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)
	planObj, _ := types.ObjectValueFrom(ctx, attrTypes, planModel)
	planVal, _ := planObj.ToTerraformValue(ctx)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		State: tfsdk.State{Schema: schemaObj, Raw: stateVal},
		Plan:  tfsdk.Plan{Schema: schemaObj, Raw: planVal},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	const want = `{
		"updates": [
			{"@type": "updateTitle", "newTitle": "Revenue guide v2"},
			{"@type": "updateBody", "newBody": {"format": "HTML", "content": "<p>Revenue includes refunds.</p>"}},
			{"@type": "updateStatus", "newStatus": "DRAFT"},
			{"@type": "updateComment", "newComment": "Updated"},
			{"@type": "updateSynonyms", "newSynonyms": ["turnover"]},
			{"@type": "updateSourceReference", "newSourceReference": "https://example.com/revenue/v2"},
			{"@type": "removeProperty", "property": "drop"},
			{"@type": "setProperty", "property": "audience", "value": "analysts"},
			{"@type": "addTerms", "terms": ["revenue-recognition"]},
			{"@type": "removeTerms", "terms": ["net-revenue"]},
			{"@type": "addObjects", "objects": [{"type": "COLUMN", "namespace": ["iceberg", "sales", "orders"], "name": "total.amount"}]},
			{"@type": "updateDomains", "newDomains": ["Legal"]}
		]
	}`
	assertJSONEqual(t, want, received)
	if len(deleted) != 1 || deleted[0] != "/api/metalakes/ml/kb-articles/revenue-guide/domains/Finance" {
		t.Errorf("deleted domains = %v, want the documented detach path", deleted)
	}

	var state models.KbArticleResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Body.IsNull() {
		t.Error("the body must stay in state after an update")
	}
}

// TestKbArticleResourceUpdateShrinksDomain asserts a shrunk domain set sends the
// documented DELETE request instead of updateDomains.
func TestKbArticleResourceUpdateShrinksDomain(t *testing.T) {
	ctx := context.Background()
	var methods []string
	var deletedPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch r.Method {
		case http.MethodDelete:
			deletedPath = r.URL.Path
			_, _ = w.Write([]byte(`{"code":0}`))
		case http.MethodGet:
			metadata := testArticleMetadata("revenue-guide")
			metadata.Domains = nil
			_ = json.NewEncoder(w).Encode(models.ArticleResponse{Code: 0, Article: metadata})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	attrTypes := kbArticleObjectType(t, schemaObj).AttributeTypes()
	stateModel := articleStateModel(t, ctx)
	planModel := articleStateModel(t, ctx)
	planModel.Domains = stringSetValue()
	planModel.RevisionToken = types.StringUnknown()
	planModel.Owner = types.ObjectUnknown(models.ArticleOwnerAttrTypes())
	planModel.Audit = types.ObjectUnknown(models.AuditAttrTypes)

	stateObj, _ := types.ObjectValueFrom(ctx, attrTypes, stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)
	planObj, _ := types.ObjectValueFrom(ctx, attrTypes, planModel)
	planVal, _ := planObj.ToTerraformValue(ctx)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{
		State: tfsdk.State{Schema: schemaObj, Raw: stateVal},
		Plan:  tfsdk.Plan{Schema: schemaObj, Raw: planVal},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	if deletedPath != "/api/metalakes/ml/kb-articles/revenue-guide/domains/Finance" {
		t.Errorf("deleted path = %q, want the documented domain detach", deletedPath)
	}
	for _, call := range methods {
		if strings.HasPrefix(call, http.MethodPut) {
			t.Errorf("a shrunk domain set must not send updateDomains; calls = %v", methods)
		}
	}
	var state models.KbArticleResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(setStrings(state.Domains)) != 0 {
		t.Errorf("domains = %v, want an empty set", setStrings(state.Domains))
	}
}

func TestKbArticleResourceDelete(t *testing.T) {
	ctx := context.Background()
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch calls {
		case 1:
			_ = json.NewEncoder(w).Encode(models.ArticleDroppedResponse{Code: 0, Dropped: true})
		case 2:
			// Already gone: the API reports dropped=false.
			_ = json.NewEncoder(w).Encode(models.ArticleDroppedResponse{Code: 0, Dropped: false})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":1003,"type":"NoSuchMetalakeException","message":"gone"}`))
		}
	}))
	defer server.Close()

	r := newKbArticleResource(t, server.URL)
	schemaObj := kbArticleSchema(t, r)
	stateModel := articleStateModel(t, ctx)
	stateObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), stateModel)
	stateVal, _ := stateObj.ToTerraformValue(ctx)

	for range 3 {
		resp := &resource.DeleteResponse{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}
		r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: schemaObj, Raw: stateVal}}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
		}
	}
	if calls != 3 {
		t.Errorf("delete calls = %d, want 3", calls)
	}
}

func TestKbArticleImportIDParsing(t *testing.T) {
	tests := []struct {
		id          string
		wantParts   []string
		expectError bool
	}{
		{"ml.revenue-guide", []string{"ml", "revenue-guide"}, false},
		{"metalake.article", []string{"metalake", "article"}, false},
		{"ml.revenue.guide", nil, true},
		{"ml", nil, true},
		{"", nil, true},
		{".article", nil, true},
		{"ml.", nil, true},
	}

	r := newKbArticleResource(t, "http://127.0.0.1:1")
	ctx := context.Background()
	schemaObj := kbArticleSchema(t, r)

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			nullObj, _ := types.ObjectValueFrom(ctx, kbArticleObjectType(t, schemaObj).AttributeTypes(), models.KbArticleResourceTFModel{
				ID:              types.StringNull(),
				Metalake:        types.StringNull(),
				Name:            types.StringNull(),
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
			})
			raw, err := nullObj.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("failed to build null state: %v", err)
			}

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schemaObj, Raw: raw}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: tt.id}, resp)

			if tt.expectError {
				if !resp.Diagnostics.HasError() {
					t.Fatalf("expected an error for import id %q", tt.id)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for import id %q: %v", tt.id, resp.Diagnostics)
			}
			for i, attribute := range []string{"metalake", "name"} {
				var got types.String
				if diags := resp.State.GetAttribute(ctx, path.Root(attribute), &got); diags.HasError() {
					t.Fatalf("failed to read %s: %v", attribute, diags)
				}
				if got.ValueString() != tt.wantParts[i] {
					t.Errorf("%s = %q, want %q", attribute, got.ValueString(), tt.wantParts[i])
				}
			}
			var id types.String
			if diags := resp.State.GetAttribute(ctx, path.Root("id"), &id); diags.HasError() {
				t.Fatalf("failed to read id: %v", diags)
			}
			if id.ValueString() != tt.id {
				t.Errorf("id = %q, want %q", id.ValueString(), tt.id)
			}
		})
	}
}

func assertJSONEqual(t *testing.T, want string, got []byte) {
	t.Helper()
	if len(got) == 0 {
		t.Fatal("no request body was captured")
	}
	var wantValue, gotValue interface{}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("invalid expectation: %v", err)
	}
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("invalid request body %s: %v", string(got), err)
	}
	if !reflect.DeepEqual(wantValue, gotValue) {
		t.Errorf("request body mismatch\n got: %s\nwant: %s", string(got), want)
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
