package term_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/term"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const termBasePath = "/api/metalakes/ml/terms"

// termWriteResponse is the TermWriteResponse shape of terms.yaml: a Term plus
// the publication metadata that a write returns. The spec has no `examples:`
// section, so the payload follows the component schemas exactly.
const termWriteResponse = `{
  "code": 0,
  "term": {
    "name": "session.events",
    "definition": "A user session event.",
    "synonyms": ["session event", "event"],
    "status": "APPROVED",
    "publication": {
      "termId": "42",
      "revisionId": 3,
      "state": "PUBLISHED",
      "publishedRevisionId": 3,
      "candidateRevisionId": null
    },
    "domains": ["General"],
    "broader": ["event"],
    "related": ["page_view"],
    "links": [{"label": "Docs", "url": "https://example.com/session"}],
    "sourceRef": "https://example.com/spec",
    "properties": {"owner": "analytics"},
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

const termBindingsResponse = `{
  "code": 0,
  "bindings": [
    {"kind": "implemented_by", "object": {"fullName": "cat.sch.events", "type": "table"}},
    {"kind": "used_by", "object": {"fullName": "cat.sch.model", "type": "semantic_model"}, "metric": "sessions"}
  ]
}`

const termConflictResponse = `{
  "code": 1002,
  "type": "ConflictException",
  "message": "The expected revision is stale",
  "stack": ["org.apache.gravitino.glossary.ConflictException: The expected revision is stale"]
}`

// termRecorder records the requests a mock server receives.
type termRecorder struct {
	mu       sync.Mutex
	requests []recordedRequest
	bodies   map[string][]byte
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
}

func (rec *termRecorder) record(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.requests = append(rec.requests, recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery})
	if rec.bodies == nil {
		rec.bodies = map[string][]byte{}
	}
	if len(body) > 0 {
		rec.bodies[r.Method+" "+r.URL.Path] = body
	}
}

func (rec *termRecorder) find(t *testing.T, method, path string) recordedRequest {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, req := range rec.requests {
		if req.Method == method && req.Path == path {
			return req
		}
	}
	t.Fatalf("no %s %s request, got %v", method, path, rec.requests)
	return recordedRequest{}
}

func (rec *termRecorder) body(method, path string) []byte {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return rec.bodies[method+" "+path]
}

func newTermResource(t *testing.T, rec *termRecorder, handler func(w http.ResponseWriter, r *http.Request)) *res.TermResource {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	r := res.New()
	r.(*res.TermResource).SetClient(c)
	return r.(*res.TermResource)
}

func termSchema(t *testing.T) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	res.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func termValue(t *testing.T, s schema.Schema, model res.TermResourceModel) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	obj, diags := types.ObjectValueFrom(ctx, s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build object: %v", diags)
	}
	value, err := obj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert to terraform value: %v", err)
	}
	return value
}

func stringSet(values ...string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func stringMap(values map[string]string) types.Map {
	elements := make(map[string]attr.Value, len(values))
	for key, value := range values {
		elements[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, elements)
}

func linkList(t *testing.T, links ...models.TermLinkTFSDK) types.List {
	t.Helper()
	ctx := context.Background()
	value, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: models.TermLinkAttrTypes}, links)
	if diags.HasError() {
		t.Fatalf("failed to build links: %v", diags)
	}
	return value
}

func publicationObject(t *testing.T) types.Object {
	t.Helper()
	ctx := context.Background()
	value, diags := types.ObjectValueFrom(ctx, models.TermPublicationAttrTypes, models.TermPublicationTFSDK{
		TermID:              types.StringValue("42"),
		RevisionID:          types.Int64Value(3),
		State:               types.StringValue("PUBLISHED"),
		PublishedRevisionID: types.Int64Value(3),
		CandidateRevisionID: types.Int64Null(),
	})
	if diags.HasError() {
		t.Fatalf("failed to build publication: %v", diags)
	}
	return value
}

func bindingsList(t *testing.T) types.List {
	t.Helper()
	ctx := context.Background()
	value, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: models.TermBindingAttrTypes}, []models.TermBindingTFSDK{
		{Kind: types.StringValue("implemented_by"), ObjectType: types.StringValue("table"), ObjectFullName: types.StringValue("cat.sch.events"), Metric: types.StringNull()},
		{Kind: types.StringValue("used_by"), ObjectType: types.StringValue("semantic_model"), ObjectFullName: types.StringValue("cat.sch.model"), Metric: types.StringValue("sessions")},
	})
	if diags.HasError() {
		t.Fatalf("failed to build bindings: %v", diags)
	}
	return value
}

func baseTermModel(t *testing.T) res.TermResourceModel {
	t.Helper()
	audit, diags := models.AuditToObjectValue(context.Background(), &models.Audit{
		Creator:      "analyst",
		LastModifier: "analyst",
	})
	if diags.HasError() {
		t.Fatalf("audit: %v", diags)
	}
	owner, diags := types.ObjectValueFrom(context.Background(), models.TermOwnerAttrTypes, models.TermOwnerTFSDK{
		Name: types.StringValue("analyst"),
		Type: types.StringValue("user"),
	})
	if diags.HasError() {
		t.Fatalf("owner: %v", diags)
	}

	return res.TermResourceModel{
		ID:                types.StringValue("ml.session.events"),
		Metalake:          types.StringValue("ml"),
		Name:              types.StringValue("session.events"),
		Definition:        types.StringValue("A user session event."),
		Synonyms:          stringSet("session event", "event"),
		Status:            types.StringValue("APPROVED"),
		Domains:           stringSet("General"),
		Broader:           stringSet("event"),
		Related:           stringSet("page_view"),
		Links:             linkList(t, models.TermLinkTFSDK{Label: types.StringValue("Docs"), URL: types.StringValue("https://example.com/session")}),
		SourceRef:         types.StringValue("https://example.com/spec"),
		Properties:        stringMap(map[string]string{"owner": "analytics"}),
		Publication:       publicationObject(t),
		MatchedBy:         types.ListNull(types.ObjectType{AttrTypes: models.TermMatchAttrTypes}),
		Bindings:          bindingsList(t),
		BindingsTruncated: types.BoolNull(),
		Contains:          types.SetNull(types.StringType),
		ReplacedBy:        types.StringNull(),
		Narrower:          stringSet("login"),
		Owner:             owner,
		Version:           types.Int64Value(3),
		RevisionToken:     types.StringValue("term:42:rev:3"),
		Audit:             audit,
	}
}

// createTermModel is the plan of a create: every computed attribute is null.
func createTermModel(t *testing.T) res.TermResourceModel {
	t.Helper()
	return res.TermResourceModel{
		ID:                types.StringNull(),
		Metalake:          types.StringValue("ml"),
		Name:              types.StringValue("session.events"),
		Definition:        types.StringValue("A user session event."),
		Synonyms:          stringSet("session event", "event"),
		Status:            types.StringValue("APPROVED"),
		Domains:           stringSet("General"),
		Broader:           stringSet("event"),
		Related:           stringSet("page_view"),
		Links:             linkList(t, models.TermLinkTFSDK{Label: types.StringValue("Docs"), URL: types.StringValue("https://example.com/session")}),
		SourceRef:         types.StringValue("https://example.com/spec"),
		Properties:        stringMap(map[string]string{"owner": "analytics"}),
		Publication:       types.ObjectNull(models.TermPublicationAttrTypes),
		MatchedBy:         types.ListNull(types.ObjectType{AttrTypes: models.TermMatchAttrTypes}),
		Bindings:          types.ListNull(types.ObjectType{AttrTypes: models.TermBindingAttrTypes}),
		BindingsTruncated: types.BoolNull(),
		Contains:          types.SetNull(types.StringType),
		ReplacedBy:        types.StringNull(),
		Narrower:          types.SetNull(types.StringType),
		Owner:             types.ObjectNull(models.TermOwnerAttrTypes),
		Version:           types.Int64Null(),
		RevisionToken:     types.StringNull(),
		Audit:             types.ObjectNull(models.AuditAttrTypes),
	}
}

func TestTermResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	res.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, res.TermResourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	links := resp.Schema.Attributes["links"].(schema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.TermLinkTFSDK{}, modeltest.Keys(links.NestedObject.Attributes))

	publication := resp.Schema.Attributes["publication"].(schema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.TermPublicationTFSDK{}, modeltest.Keys(publication.Attributes))

	owner := resp.Schema.Attributes["owner"].(schema.SingleNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.TermOwnerTFSDK{}, modeltest.Keys(owner.Attributes))

	matches := resp.Schema.Attributes["matched_by"].(schema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.TermMatchTFSDK{}, modeltest.Keys(matches.NestedObject.Attributes))

	bindings := resp.Schema.Attributes["bindings"].(schema.ListNestedAttribute)
	modeltest.AssertAttributesMatch(t, models.TermBindingTFSDK{}, modeltest.Keys(bindings.NestedObject.Attributes))

	audit := resp.Schema.Attributes["audit"].(schema.ObjectAttribute)
	modeltest.AssertAttributesMatch(t, models.AuditTFSDK{}, modeltest.Keys(audit.AttributeTypes))
}

func TestTermResource_MetadataAndSchema(t *testing.T) {
	r := res.New()
	meta := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, meta)
	if meta.TypeName != "gravitino_term" {
		t.Fatalf("expected gravitino_term, got %s", meta.TypeName)
	}

	s := termSchema(t)
	for _, name := range []string{
		"id", "metalake", "name", "definition", "synonyms", "status", "domains", "broader", "related",
		"links", "source_ref", "properties", "publication", "matched_by", "bindings", "bindings_truncated",
		"contains", "replaced_by", "narrower", "owner", "version", "revision_token", "audit",
	} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}

	metalake := s.Attributes["metalake"].(schema.StringAttribute)
	if len(metalake.PlanModifiers) == 0 {
		t.Error("metalake must require replacement")
	}
	for _, name := range []string{"name", "definition", "source_ref"} {
		attr := s.Attributes[name].(schema.StringAttribute)
		if len(attr.PlanModifiers) != 0 {
			// name is renameable in place; definition and source_ref are
			// cleared with an explicit null through an update request.
			t.Errorf("%s must be updateable in place", name)
		}
	}
	status := s.Attributes["status"].(schema.StringAttribute)
	if !status.Optional || !status.Computed {
		t.Error("status must be optional and computed: the server's approval policy can assign it")
	}

	id := s.Attributes["id"].(schema.StringAttribute)
	if len(id.PlanModifiers) != 1 {
		t.Fatalf("id plan modifiers = %v", id.PlanModifiers)
	}
	modifier, ok := id.PlanModifiers[0].(models.CompoundIDPlanModifier)
	if !ok || len(modifier.Components) != 2 || modifier.Components[0] != "metalake" || modifier.Components[1] != "name" {
		t.Errorf("id plan modifier = %#v", id.PlanModifiers[0])
	}
}

func TestTermResource_Create_SendsSpecPayload(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == termBasePath:
			io.WriteString(w, termWriteResponse)
		case r.Method == http.MethodGet && r.URL.Path == termBasePath+"/session.events/objects":
			io.WriteString(w, termBindingsResponse)
		default:
			http.NotFound(w, r)
		}
	})

	ctx := context.Background()
	s := termSchema(t)
	plan := createTermModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: termValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	want := `{
	  "name": "session.events",
	  "definition": "A user session event.",
	  "synonyms": ["session event", "event"],
	  "status": "APPROVED",
	  "domains": ["General"],
	  "broader": ["event"],
	  "related": ["page_view"],
	  "links": [{"label": "Docs", "url": "https://example.com/session"}],
	  "sourceRef": "https://example.com/spec",
	  "properties": {"owner": "analytics"}
	}`
	assertJSONEqual(t, want, rec.body(http.MethodPost, termBasePath))

	rec.find(t, http.MethodGet, termBasePath+"/session.events/objects")

	var got res.TermResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "ml.session.events" {
		t.Errorf("id = %q, want ml.session.events (a dotted term name is one segment)", got.ID.ValueString())
	}
	if got.RevisionToken.ValueString() != "term:42:rev:3" {
		t.Errorf("revision_token = %q", got.RevisionToken.ValueString())
	}
	if got.Publication.IsNull() {
		t.Fatal("publication must be recorded from the write response")
	}
	if got.Bindings.IsNull() || len(got.Bindings.Elements()) != 2 {
		t.Fatalf("bindings = %v, want two entries", got.Bindings)
	}
	if got.Status.ValueString() != "APPROVED" {
		t.Errorf("status = %q", got.Status.ValueString())
	}
	if got.Version.ValueInt64() != 3 {
		t.Errorf("version = %d", got.Version.ValueInt64())
	}
}

func TestTermResource_Create_Conflict(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, termConflictResponse)
	})

	ctx := context.Background()
	s := termSchema(t)
	plan := createTermModel(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: termValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 409 must produce an error diagnostic")
	}
	assertDiagnostic(t, resp.Diagnostics, "already exists")
}

func TestTermResource_Read_NotFound(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"code":1003,"type":"NoSuchTermException","message":"term does not exist"}`)
	})

	ctx := context.Background()
	s := termSchema(t)
	state := baseTermModel(t)
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 must remove the resource, not fail: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("state must be removed after a 404")
	}
}

func TestTermResource_Update_SendsEveryUpdateKind(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == termBasePath+"/session.events":
			io.WriteString(w, termWriteResponse)
		case r.Method == http.MethodGet && r.URL.Path == termBasePath+"/session.events/objects":
			io.WriteString(w, termBindingsResponse)
		default:
			http.NotFound(w, r)
		}
	})

	state := baseTermModel(t)
	plan := baseTermModel(t)
	plan.Name = types.StringValue("session.events.v2")
	plan.Definition = types.StringValue("A revised definition.")
	plan.Status = types.StringValue("DEPRECATED")
	plan.Synonyms = stringSet("session event", "click")
	plan.Domains = stringSet("marketing")
	plan.Broader = stringSet("activity")
	plan.Related = stringSet("page_view", "checkout")
	plan.Links = linkList(t, models.TermLinkTFSDK{URL: types.StringValue("https://example.com/new")})
	plan.SourceRef = types.StringNull()
	plan.Properties = stringMap(map[string]string{"owner": "marketing", "retention": "30d"})
	plan.ID = types.StringUnknown()
	plan.Publication = types.ObjectUnknown(models.TermPublicationAttrTypes)
	plan.Bindings = types.ListUnknown(types.ObjectType{AttrTypes: models.TermBindingAttrTypes})
	plan.MatchedBy = types.ListUnknown(types.ObjectType{AttrTypes: models.TermMatchAttrTypes})
	plan.Narrower = types.SetUnknown(types.StringType)
	plan.Owner = types.ObjectUnknown(models.TermOwnerAttrTypes)
	plan.Version = types.Int64Unknown()
	plan.RevisionToken = types.StringUnknown()
	plan.Audit = types.ObjectUnknown(models.AuditAttrTypes)

	ctx := context.Background()
	s := termSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: termValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var body struct {
		ExpectedRevision string                   `json:"expectedRevision"`
		Updates          []map[string]interface{} `json:"updates"`
	}
	if err := json.Unmarshal(rec.body(http.MethodPut, termBasePath+"/session.events"), &body); err != nil {
		t.Fatalf("decode update request: %v", err)
	}
	if body.ExpectedRevision != "term:42:rev:3" {
		t.Errorf("expectedRevision = %q, want the token from state", body.ExpectedRevision)
	}

	want := []map[string]interface{}{
		{"@type": "rename", "newName": "session.events.v2"},
		{"@type": "updateDefinition", "newDefinition": "A revised definition."},
		{"@type": "setStatus", "status": "DEPRECATED"},
		{"@type": "addSynonym", "synonym": "click"},
		{"@type": "removeSynonym", "synonym": "event"},
		{"@type": "addDomain", "domain": "marketing"},
		{"@type": "removeDomain", "domain": "General"},
		{"@type": "addBroader", "broader": "activity"},
		{"@type": "removeBroader", "broader": "event"},
		{"@type": "addRelated", "related": "checkout"},
		{"@type": "updateLinks", "links": []interface{}{map[string]interface{}{"url": "https://example.com/new"}}},
		{"@type": "setSourceRef", "sourceRef": nil},
		{"@type": "setProperty", "property": "owner", "value": "marketing"},
		{"@type": "setProperty", "property": "retention", "value": "30d"},
	}
	if !sameUpdates(body.Updates, want) {
		t.Errorf("unexpected updates:\ngot  %s\nwant %s", marshal(body.Updates), marshal(want))
	}

	var got res.TermResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "ml.session.events" {
		t.Errorf("id = %q, want the server name (the mock does not apply the rename)", got.ID.ValueString())
	}
	if got.RevisionToken.IsUnknown() {
		t.Error("revision_token must be known after an update")
	}
	if got.Publication.IsNull() {
		t.Error("publication must be known after an update")
	}
}

func TestTermResource_Update_RevisionConflict(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, termConflictResponse)
	})

	state := baseTermModel(t)
	plan := baseTermModel(t)
	plan.Definition = types.StringValue("A concurrent edit.")

	ctx := context.Background()
	s := termSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: termValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("a stale expectedRevision must produce an error diagnostic")
	}
	assertDiagnostic(t, resp.Diagnostics, "revision conflict")
	assertDiagnostic(t, resp.Diagnostics, "changed after it was last read")
}

func TestTermResource_Update_NoChangesRefreshes(t *testing.T) {
	rec := &termRecorder{}
	r := newTermResource(t, rec, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == termBasePath+"/session.events":
			io.WriteString(w, termWriteResponse)
		case r.Method == http.MethodGet && r.URL.Path == termBasePath+"/session.events/objects":
			io.WriteString(w, termBindingsResponse)
		default:
			http.NotFound(w, r)
		}
	})

	state := baseTermModel(t)
	plan := baseTermModel(t)
	plan.Publication = types.ObjectUnknown(models.TermPublicationAttrTypes)
	plan.Bindings = types.ListUnknown(types.ObjectType{AttrTypes: models.TermBindingAttrTypes})
	plan.Version = types.Int64Unknown()

	ctx := context.Background()
	s := termSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: termValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(rec.body(http.MethodPut, termBasePath+"/session.events")) != 0 {
		t.Error("a no-op update must not send a PUT")
	}
}

func TestTermResource_Delete(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		t.Run(fmt.Sprintf("status=%d", status), func(t *testing.T) {
			rec := &termRecorder{}
			r := newTermResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
				if status == http.StatusNotFound {
					w.WriteHeader(http.StatusNotFound)
					io.WriteString(w, `{"code":1003,"type":"NoSuchTermException","message":"gone"}`)
					return
				}
				io.WriteString(w, `{"code":0,"dropped":true}`)
			})

			ctx := context.Background()
			s := termSchema(t)
			state := baseTermModel(t)
			resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
			r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: termValue(t, s, state)}}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func TestTermResource_ImportState_DottedName(t *testing.T) {
	r := res.New().(resource.ResourceWithImportState)
	ctx := context.Background()
	s := termSchema(t)

	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: termValue(t, s, createTermModel(t))}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "ml.session.events"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import diagnostics: %v", resp.Diagnostics)
	}

	var got res.TermResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Metalake.ValueString() != "ml" {
		t.Errorf("metalake = %q, want ml", got.Metalake.ValueString())
	}
	if got.Name.ValueString() != "session.events" {
		t.Errorf("name = %q, want session.events (dots are part of the term name)", got.Name.ValueString())
	}
	if got.ID.ValueString() != "ml.session.events" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
}

func TestTermResource_ImportState_Invalid(t *testing.T) {
	for _, id := range []string{"", "no_dot_here", ".session.events", "ml."} {
		t.Run(id, func(t *testing.T) {
			r := res.New().(resource.ResourceWithImportState)
			ctx := context.Background()
			s := termSchema(t)

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: termValue(t, s, createTermModel(t))}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for invalid import ID %q", id)
			}
		})
	}
}

func assertJSONEqual(t *testing.T, want string, got []byte) {
	t.Helper()
	var wantVal, gotVal interface{}
	if err := json.Unmarshal([]byte(want), &wantVal); err != nil {
		t.Fatalf("invalid expected JSON: %v", err)
	}
	if err := json.Unmarshal(got, &gotVal); err != nil {
		t.Fatalf("request body is not JSON: %q (%v)", got, err)
	}
	if marshal(wantVal) != marshal(gotVal) {
		t.Errorf("unexpected payload:\n got %s\nwant %s", marshal(gotVal), marshal(wantVal))
	}
}

func marshal(value interface{}) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func assertDiagnostic(t *testing.T, diags diag.Diagnostics, substring string) {
	t.Helper()
	for _, entry := range diags.Errors() {
		if strings.Contains(entry.Summary(), substring) || strings.Contains(entry.Detail(), substring) {
			return
		}
	}
	t.Errorf("no diagnostic contains %q: %v", substring, diags)
}

func sameUpdates(got, want []map[string]interface{}) bool {
	if len(got) != len(want) {
		return false
	}
	normalizedWant := make([]string, 0, len(want))
	for _, update := range want {
		normalizedWant = append(normalizedWant, marshal(update))
	}
	normalizedGot := make([]string, 0, len(got))
	for _, update := range got {
		normalizedGot = append(normalizedGot, marshal(update))
	}
	sort.Strings(normalizedWant)
	sort.Strings(normalizedGot)
	return strings.Join(normalizedGot, "\n") == strings.Join(normalizedWant, "\n")
}
