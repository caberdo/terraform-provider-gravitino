package term_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/term"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// termResponseExample is a TermResponse for the fields of terms.yaml. The spec
// has no `examples:` section, so the payload follows the component schemas.
const termResponseExample = `{
  "code": 0,
  "term": {
    "name": "session.events",
    "definition": "A user session event.",
    "synonyms": ["session event", "event"],
    "status": "APPROVED",
    "domains": ["General"],
    "broader": ["event"],
    "related": ["page_view"],
    "links": [{"label": "Docs", "url": "https://example.com/session"}],
    "sourceRef": "https://example.com/spec",
    "properties": {"owner": "analytics"},
    "contains": ["login"],
    "replacedBy": "session.activity",
    "narrower": ["login"],
    "owner": {"name": "analyst", "type": "user"},
    "audit": {
      "creator": "analyst",
      "createTime": "2026-01-01T00:00:00Z",
      "lastModifier": "analyst",
      "lastModifiedTime": "2026-01-02T00:00:00Z"
    },
    "version": 3,
    "revisionToken": "term:42:rev:3"
  }
}`

const termRevisionResponseExample = `{
  "code": 0,
  "term": {
    "name": "session.events",
    "definition": "A user session event.",
    "synonyms": ["session event"],
    "status": "APPROVED",
    "publication": {
      "termId": "42",
      "revisionId": 7,
      "state": "PUBLISHED",
      "publishedRevisionId": 7,
      "candidateRevisionId": null
    },
    "domains": ["General"],
    "broader": [],
    "related": [],
    "links": [],
    "sourceRef": null,
    "properties": {},
    "narrower": [],
    "owner": null,
    "audit": {"creator": "analyst", "createTime": "2026-01-01T00:00:00Z"},
    "version": 4,
    "revisionToken": "term:42:rev:7"
  }
}`

func newDataSource(t *testing.T, constructor func() datasource.DataSource, handler http.HandlerFunc) datasource.DataSource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	d := constructor()
	d.(interface{ SetClient(*client.Client) }).SetClient(c)
	return d
}

func dataSourceSchema(t *testing.T, d datasource.DataSource) (datasource.SchemaResponse, types.ObjectType) {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return *resp, resp.Schema.Type().(types.ObjectType)
}

func configFrom(t *testing.T, sch datasource.SchemaResponse, attrTypes map[string]attr.Type, model any) tfsdk.Config {
	t.Helper()
	obj, diags := types.ObjectValueFrom(context.Background(), attrTypes, model)
	if diags.HasError() {
		t.Fatalf("failed to create config object: %v", diags)
	}
	raw, err := obj.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("failed to convert to terraform value: %v", err)
	}
	return tfsdk.Config{Schema: sch.Schema, Raw: raw}
}

func readDataSource(t *testing.T, d datasource.DataSource, model any) *datasource.ReadResponse {
	t.Helper()
	sch, objType := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
	d.Read(context.Background(), datasource.ReadRequest{Config: configFrom(t, sch, objType.AttributeTypes(), model)}, resp)
	return resp
}

// newTermDataSourceModel initialises every computed attribute with its element
// type; a zero-value types.Set/Map has no element type and cannot be converted.
func newTermDataSourceModel(metalake, name string) ds.TermDataSourceModel {
	return ds.TermDataSourceModel{
		Metalake:      types.StringValue(metalake),
		Name:          types.StringValue(name),
		Definition:    types.StringNull(),
		Synonyms:      types.SetNull(types.StringType),
		Status:        types.StringNull(),
		Domains:       types.SetNull(types.StringType),
		Broader:       types.SetNull(types.StringType),
		Related:       types.SetNull(types.StringType),
		Links:         types.ListNull(types.ObjectType{AttrTypes: models.TermLinkAttrTypes}),
		SourceRef:     types.StringNull(),
		Properties:    types.MapNull(types.StringType),
		Contains:      types.SetNull(types.StringType),
		ReplacedBy:    types.StringNull(),
		Narrower:      types.SetNull(types.StringType),
		Owner:         types.ObjectNull(models.TermOwnerAttrTypes),
		Version:       types.Int64Null(),
		RevisionToken: types.StringNull(),
		Audit:         types.ObjectNull(models.AuditAttrTypes),
	}
}

func newTermsDataSourceModel() ds.TermsDataSourceModel {
	return ds.TermsDataSourceModel{
		Metalake:     types.StringValue("ml"),
		Domain:       types.StringNull(),
		NameContains: types.StringNull(),
		Status:       types.StringNull(),
		Match:        types.SetNull(types.StringType),
		Terms:        types.ListNull(types.ObjectType{AttrTypes: ds.TermItemAttrTypes}),
	}
}

func newBindingsDataSourceModel() ds.TermBindingsDataSourceModel {
	return ds.TermBindingsDataSourceModel{
		Metalake: types.StringValue("ml"),
		Term:     types.StringValue("session.events"),
		Kind:     types.StringNull(),
		Types:    types.SetNull(types.StringType),
		Status:   types.StringNull(),
		Bindings: types.ListNull(types.ObjectType{AttrTypes: ds.BindingItemAttrTypes}),
	}
}

func newHierarchyDataSourceModel() ds.TermHierarchyDataSourceModel {
	return ds.TermHierarchyDataSourceModel{
		Metalake:  types.StringValue("ml"),
		Term:      types.StringValue("session.events"),
		Direction: types.StringNull(),
		Status:    types.StringNull(),
		Terms:     types.ListNull(types.ObjectType{AttrTypes: ds.TermItemAttrTypes}),
	}
}

func newRevisionDataSourceModel() ds.TermRevisionDataSourceModel {
	return ds.TermRevisionDataSourceModel{
		Metalake:      types.StringValue("ml"),
		Term:          types.StringValue("session.events"),
		Revision:      types.Int64Null(),
		Definition:    types.StringNull(),
		Synonyms:      types.SetNull(types.StringType),
		Status:        types.StringNull(),
		Domains:       types.SetNull(types.StringType),
		Broader:       types.SetNull(types.StringType),
		Related:       types.SetNull(types.StringType),
		Links:         types.ListNull(types.ObjectType{AttrTypes: models.TermLinkAttrTypes}),
		SourceRef:     types.StringNull(),
		Properties:    types.MapNull(types.StringType),
		Contains:      types.SetNull(types.StringType),
		ReplacedBy:    types.StringNull(),
		Narrower:      types.SetNull(types.StringType),
		Owner:         types.ObjectNull(models.TermOwnerAttrTypes),
		Version:       types.Int64Null(),
		RevisionToken: types.StringNull(),
		Audit:         types.ObjectNull(models.AuditAttrTypes),
		Publication:   types.ObjectNull(models.TermPublicationAttrTypes),
	}
}

func TestTermDataSources_Metadata(t *testing.T) {
	cases := map[string]struct {
		d    datasource.DataSource
		name string
	}{
		"get":       {ds.New(), "gravitino_term"},
		"list":      {ds.NewTermsDataSource(), "gravitino_terms"},
		"bindings":  {ds.NewBindingsDataSource(), "gravitino_term_bindings"},
		"hierarchy": {ds.NewHierarchyDataSource(), "gravitino_term_hierarchy"},
		"revision":  {ds.NewRevisionDataSource(), "gravitino_term_revision"},
	}
	for label, tc := range cases {
		resp := &datasource.MetadataResponse{}
		tc.d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
		if resp.TypeName != tc.name {
			t.Errorf("%s: TypeName = %q, want %q", label, resp.TypeName, tc.name)
		}
	}
}

func TestTermDataSources_ModelsMatchSchema(t *testing.T) {
	cases := map[string]struct {
		d     datasource.DataSource
		model any
	}{
		"get":       {ds.New(), ds.TermDataSourceModel{}},
		"list":      {ds.NewTermsDataSource(), ds.TermsDataSourceModel{}},
		"bindings":  {ds.NewBindingsDataSource(), ds.TermBindingsDataSourceModel{}},
		"hierarchy": {ds.NewHierarchyDataSource(), ds.TermHierarchyDataSourceModel{}},
		"revision":  {ds.NewRevisionDataSource(), ds.TermRevisionDataSourceModel{}},
	}
	for label, tc := range cases {
		resp := &datasource.SchemaResponse{}
		tc.d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("%s: schema diagnostics: %v", label, resp.Diagnostics)
		}
		modeltest.AssertSchemaMatches(t, tc.model, resp.Schema.Attributes, resp.Schema.Blocks)
	}
}

func TestTermDataSource_Read(t *testing.T) {
	d := newDataSource(t, ds.New, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/terms/session.events" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(termResponseExample))
	})

	model := newTermDataSourceModel("ml", "session.events")
	resp := readDataSource(t, d, model)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got ds.TermDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Status.ValueString() != "APPROVED" {
		t.Errorf("status = %q", got.Status.ValueString())
	}
	if got.RevisionToken.ValueString() != "term:42:rev:3" {
		t.Errorf("revision_token = %q", got.RevisionToken.ValueString())
	}
	if got.Owner.IsNull() {
		t.Error("owner must be reported")
	}
	if got.Contains.IsNull() || len(got.Contains.Elements()) != 1 {
		t.Errorf("contains = %v", got.Contains)
	}
	if got.ReplacedBy.ValueString() != "session.activity" {
		t.Errorf("replaced_by = %q", got.ReplacedBy.ValueString())
	}
	if got.Links.IsNull() || len(got.Links.Elements()) != 1 {
		t.Errorf("links = %v", got.Links)
	}
}

func TestTermDataSource_Read_NotFound(t *testing.T) {
	d := newDataSource(t, ds.New, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":1003,"type":"NoSuchTermException","message":"missing"}`))
	})

	resp := readDataSource(t, d, newTermDataSourceModel("ml", "session.events"))
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 404 must be reported as an error diagnostic")
	}
}

func TestTermDataSource_VersionGate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("detect version: %v", err)
	}

	d := ds.New().(*ds.TermDataSource)
	d.SetClient(c)

	resp := readDataSource(t, d, newTermDataSourceModel("ml", "session.events"))
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 1.3.1 server must produce a version diagnostic")
	}
	found := false
	for _, entry := range resp.Diagnostics.Errors() {
		if entry.Summary() == "Gravitino 2.0.0 or newer required" {
			found = true
		}
	}
	if !found {
		t.Errorf("missing the version-gate diagnostic: %v", resp.Diagnostics)
	}
}

func TestTermsDataSource_Read_Filters(t *testing.T) {
	var gotQuery url.Values
	d := newDataSource(t, ds.NewTermsDataSource, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"code":0,"terms":[
		  {"name":"session.events","definition":"A user session event.","synonyms":[],"status":"APPROVED","domains":["General"],"broader":[],"related":[],"links":[],"properties":{},"narrower":[],"version":1,"revisionToken":"term:42:rev:1","audit":{"creator":"analyst"}},
		  {"name":"page.view","definition":null,"synonyms":[],"status":"DRAFT","domains":["General"],"broader":[],"related":[],"links":[],"properties":{},"narrower":[],"version":1,"revisionToken":"term:43:rev:1","audit":{"creator":"analyst"}}
		]}`))
	})

	match := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("session"), types.StringValue("event")})
	model := newTermsDataSourceModel()
	model.Domain = types.StringValue("General")
	model.NameContains = types.StringValue("session")
	model.Status = types.StringValue("APPROVED")
	model.Match = match
	resp := readDataSource(t, d, model)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if got := gotQuery.Get("details"); got != "true" {
		t.Errorf("details = %q, want true: the data source always asks for definitions", got)
	}
	if got := gotQuery.Get("domain"); got != "General" {
		t.Errorf("domain = %q", got)
	}
	if got := gotQuery.Get("nameContains"); got != "session" {
		t.Errorf("nameContains = %q", got)
	}
	if got := gotQuery.Get("status"); got != "APPROVED" {
		t.Errorf("status = %q", got)
	}
	if got := gotQuery["match"]; !reflect.DeepEqual(got, []string{"session", "event"}) {
		t.Errorf("match = %v", got)
	}

	var got ds.TermsDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if len(got.Terms.Elements()) != 2 {
		t.Fatalf("terms = %v, want two entries", got.Terms)
	}
}

func TestTermsDataSource_Read_Empty(t *testing.T) {
	d := newDataSource(t, ds.NewTermsDataSource, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"terms":[]}`))
	})

	resp := readDataSource(t, d, newTermsDataSourceModel())
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	var got ds.TermsDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Terms.IsNull() || got.Terms.IsUnknown() || len(got.Terms.Elements()) != 0 {
		t.Fatalf("expected a known empty list, got %v", got.Terms)
	}
}

func TestTermBindingsDataSource_Read(t *testing.T) {
	var gotQuery url.Values
	d := newDataSource(t, ds.NewBindingsDataSource, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/terms/session.events/objects" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"code":0,"bindings":[
		  {"kind":"implemented_by","object":{"fullName":"cat.sch.events","type":"table"}},
		  {"kind":"used_by","object":{"fullName":"cat.sch.model","type":"semantic_model"},"metric":"sessions"}
		]}`))
	})

	model := newBindingsDataSourceModel()
	model.Kind = types.StringValue("USED_BY")
	model.Types = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("SEMANTIC_MODEL")})
	model.Status = types.StringValue("APPROVED")
	resp := readDataSource(t, d, model)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotQuery.Get("kind") != "USED_BY" {
		t.Errorf("kind = %q", gotQuery.Get("kind"))
	}
	if got := gotQuery["types"]; !reflect.DeepEqual(got, []string{"SEMANTIC_MODEL"}) {
		t.Errorf("types = %v", got)
	}
	if gotQuery.Get("status") != "APPROVED" {
		t.Errorf("status = %q", gotQuery.Get("status"))
	}

	var got ds.TermBindingsDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if len(got.Bindings.Elements()) != 2 {
		t.Fatalf("bindings = %v, want two entries", got.Bindings)
	}
}

func TestTermHierarchyDataSource_Read(t *testing.T) {
	var gotQuery url.Values
	d := newDataSource(t, ds.NewHierarchyDataSource, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/terms/session.events/hierarchy" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"code":0,"terms":[
		  {"name":"login","definition":null,"synonyms":[],"status":"APPROVED","domains":["General"],"broader":["session.events"],"related":[],"links":[],"properties":{},"narrower":[],"version":1,"revisionToken":"term:44:rev:1","audit":{"creator":"analyst"}}
		]}`))
	})

	model := newHierarchyDataSourceModel()
	model.Direction = types.StringValue("NARROWER")
	model.Status = types.StringValue("APPROVED")
	resp := readDataSource(t, d, model)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotQuery.Get("direction") != "NARROWER" || gotQuery.Get("status") != "APPROVED" {
		t.Errorf("unexpected query: %v", gotQuery)
	}

	var got ds.TermHierarchyDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if len(got.Terms.Elements()) != 1 {
		t.Fatalf("terms = %v, want one entry", got.Terms)
	}
}

func TestTermRevisionDataSource_Read_Latest(t *testing.T) {
	var gotPaths []string
	d := newDataSource(t, ds.NewRevisionDataSource, func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)
		switch r.URL.Path {
		case "/api/metalakes/ml/terms/session.events/revisions":
			_, _ = w.Write([]byte(`{"code":0,"revisions":[7,5]}`))
		case "/api/metalakes/ml/terms/session.events/revisions/7":
			_, _ = w.Write([]byte(termRevisionResponseExample))
		default:
			http.NotFound(w, r)
		}
	})

	resp := readDataSource(t, d, newRevisionDataSourceModel())
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	want := []string{
		"/api/metalakes/ml/terms/session.events/revisions",
		"/api/metalakes/ml/terms/session.events/revisions/7",
	}
	if !reflect.DeepEqual(gotPaths, want) {
		t.Fatalf("paths = %v, want %v", gotPaths, want)
	}

	var got ds.TermRevisionDataSourceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Revision.ValueInt64() != 7 {
		t.Errorf("revision = %d, want 7", got.Revision.ValueInt64())
	}
	if got.Publication.IsNull() {
		t.Error("publication must be reported")
	}
}

func TestTermRevisionDataSource_Read_Explicit(t *testing.T) {
	d := newDataSource(t, ds.NewRevisionDataSource, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/metalakes/ml/terms/session.events/revisions/5" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(termRevisionResponseExample))
	})

	model := newRevisionDataSourceModel()
	model.Revision = types.Int64Value(5)
	resp := readDataSource(t, d, model)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestTermRevisionDataSource_Read_NoRevisions(t *testing.T) {
	d := newDataSource(t, ds.NewRevisionDataSource, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"revisions":[]}`))
	})

	resp := readDataSource(t, d, newRevisionDataSourceModel())
	if !resp.Diagnostics.HasError() {
		t.Fatal("an empty revision list must produce a diagnostic")
	}
}

func TestTermItemAttrTypesMatchNestedModels(t *testing.T) {
	modeltest.AssertAttributesMatch(t, models.TermOwnerTFSDK{}, modeltest.Keys(models.TermOwnerAttrTypes))
	modeltest.AssertAttributesMatch(t, models.TermPublicationTFSDK{}, modeltest.Keys(models.TermPublicationAttrTypes))
}
