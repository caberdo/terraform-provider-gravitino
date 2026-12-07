package tag_test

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
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/tag"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Payloads below are copied literally from the Gravitino v1.3.1 OpenAPI spec
// (docs/open-api/tags.yaml).
const (
	tagAssociationBasePath = "/api/metalakes/test_metalake/objects/TABLE/sales.orders/tags"

	// components/examples/TagAssociate
	specTagAssociate = `{
  "tagsToAdd": ["my_tag1", "my_tag2"],
  "tagsToRemove": ["my_tag3"]
}`

	// components/examples/NameListResponse
	specTagAssociationNames = `{
  "code": 0,
  "names": ["my_tag1", "my_tag2"]
}`

	// components/examples/TagListResponse, with `inherited` set so the Read
	// filter can be exercised. The 1.3.1 spec explicitly documents the field and
	// shows it as null on a direct association.
	specTagAssociationList = `{
  "code": 0,
  "tags": [
    {
      "name": "my_tag1",
      "comment": "This is my tag1",
      "properties": {"key1": "value1", "key2": "value2"},
      "audit": {"creator": "gravitino", "createTime": "2023-12-08T03:41:25.595Z"},
      "inherited": false
    },
    {
      "name": "my_tag2",
      "comment": "This is my tag2",
      "properties": {"key2": "value2"},
      "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z"},
      "inherited": true
    }
  ]
}`
)

type associationRecorder struct {
	mu       sync.Mutex
	requests []associationRequest
}

type associationRequest struct {
	Method      string
	Path        string
	RawQuery    string
	ContentType string
	Body        map[string]interface{}
}

func (rec *associationRecorder) record(r *http.Request) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var body map[string]interface{}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	rec.requests = append(rec.requests, associationRequest{
		Method:      r.Method,
		Path:        r.URL.Path,
		RawQuery:    r.URL.RawQuery,
		ContentType: r.Header.Get("Content-Type"),
		Body:        body,
	})
}

func (rec *associationRecorder) count(method string) int {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	n := 0
	for _, req := range rec.requests {
		if req.Method == method {
			n++
		}
	}
	return n
}

func (rec *associationRecorder) only(t *testing.T, method string) associationRequest {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var found []associationRequest
	for _, req := range rec.requests {
		if req.Method == method {
			found = append(found, req)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected exactly one %s request, got %d (%v)", method, len(found), rec.requests)
	}
	return found[0]
}

func newTagAssociation(t *testing.T, rec *associationRecorder, handler func(w http.ResponseWriter, r *http.Request)) *res.TagAssociationResource {
	t.Helper()
	return newTagAssociationAtVersion(t, rec, "", handler)
}

// newTagAssociationAtVersion builds an association whose client already
// detected the server version, the way provider.Configure leaves it.
func newTagAssociationAtVersion(t *testing.T, rec *associationRecorder, version string, handler func(w http.ResponseWriter, r *http.Request)) *res.TagAssociationResource {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", tagJSONMedia)
		if version != "" && r.URL.Path == "/api/version" {
			fmt.Fprintf(w, `{"code":0,"version":{"version":%q}}`, version)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	if version != "" {
		if err := c.DetectServerVersion(context.Background()); err != nil {
			t.Fatalf("detect server version: %v", err)
		}
	}
	r := res.NewAssociation()
	r.(*res.TagAssociationResource).SetClient(c)
	return r.(*res.TagAssociationResource)
}

func tagAssociationSchema(t *testing.T) schema.Schema {
	t.Helper()
	r := res.NewAssociation()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func tagAssociationModel(t *testing.T, objectType, objectFullName string, tags ...string) res.TagAssociationResourceModel {
	t.Helper()
	set, diags := tfutil.StringsToSet(tags)
	if diags.HasError() {
		t.Fatalf("tags set: %v", diags)
	}
	return res.TagAssociationResourceModel{
		ID:             types.StringUnknown(),
		Metalake:       types.StringValue("test_metalake"),
		ObjectType:     types.StringValue(objectType),
		ObjectFullName: types.StringValue(objectFullName),
		Tags:           set,
		Assignments:    types.SetNull(types.ObjectType{AttrTypes: res.TagAssignmentAttrTypes}),
	}
}

func tagAssociationValue(t *testing.T, s schema.Schema, model res.TagAssociationResourceModel) tftypes.Value {
	t.Helper()
	return resourcetest.TFValue(t, context.Background(), s, model)
}

func TestTagAssociationResource_Metadata(t *testing.T) {
	r := res.NewAssociation()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_tag_association" {
		t.Fatalf("type name = %q, want gravitino_tag_association", resp.TypeName)
	}
}

func TestTagAssociationResource_Schema(t *testing.T) {
	s := tagAssociationSchema(t)
	for _, name := range []string{"id", "metalake", "object_type", "object_full_name", "tags", "assignments"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}

	tags, ok := s.Attributes["tags"].(schema.SetAttribute)
	if !ok {
		t.Fatal("tags must be a set attribute")
	}
	if !tags.Required {
		t.Error("tags must be required")
	}

	assignments, ok := s.Attributes["assignments"].(schema.SetNestedAttribute)
	if !ok {
		t.Fatal("assignments must be a set nested attribute")
	}
	if !assignments.Optional {
		t.Error("assignments must be optional")
	}
	for _, name := range []string{"name", "value"} {
		attr, ok := assignments.NestedObject.Attributes[name].(schema.StringAttribute)
		if !ok || !attr.Required {
			t.Errorf("assignments.%s must be a required string attribute", name)
		}
	}

	for _, name := range []string{"metalake", "object_type", "object_full_name"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s must be a string attribute", name)
		}
		if len(attr.PlanModifiers) == 0 {
			t.Errorf("%s must carry RequiresReplace", name)
		}
	}

	id, ok := s.Attributes["id"].(schema.StringAttribute)
	if !ok || len(id.PlanModifiers) != 1 {
		t.Fatalf("id must carry exactly one plan modifier, got %#v", s.Attributes["id"])
	}
	modifier, ok := id.PlanModifiers[0].(models.CompoundIDPlanModifier)
	if !ok {
		t.Fatalf("id plan modifier = %T, want models.CompoundIDPlanModifier", id.PlanModifiers[0])
	}
	if got := modifier.Components; len(got) != 3 || got[0] != "metalake" || got[1] != "object_type" || got[2] != "object_full_name" {
		t.Errorf("id components = %v", got)
	}
}

func TestTagAssociationResource_Create_SendsTagsToAdd(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagAssociationBasePath {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	plan := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1", "my_tag2")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	if sent.ContentType != "application/json" {
		t.Errorf("Content-Type = %q, want the v1 application/json so a name-only association keeps its 1.x request", sent.ContentType)
	}
	want := map[string]interface{}{"tagsToAdd": []interface{}{"my_tag1", "my_tag2"}}
	resourcetest.AssertJSONEqualUnordered(t, string(mustJSON(t, want)), mustJSON(t, sent.Body))

	var got res.TagAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "test_metalake.TABLE.sales.orders" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
	if names := tfutil.SetToStrings(got.Tags); !sameSet(names, []string{"my_tag1", "my_tag2"}) {
		t.Errorf("tags = %v", names)
	}
}

func TestTagAssociationResource_Create_EmptyTagsSendsNothing(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	plan := tagAssociationModel(t, "TABLE", "sales.orders")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("an empty tag set must not send a request, got %d POSTs", n)
	}
}

func TestTagAssociationResource_Update_SendsDiff(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagAssociationBasePath {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag3")
	plan := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1", "my_tag2")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	// The state/plan diff is exactly the spec's TagAssociate example.
	resourcetest.AssertJSONEqualUnordered(t, specTagAssociate, mustJSON(t, sent.Body))
	if sent.ContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json for a name-only diff", sent.ContentType)
	}
}

func TestTagAssociationResource_Update_NoDiffSendsNothing(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1")
	plan := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("an unchanged tag set must not send a request, got %d POSTs", n)
	}
}

func TestTagAssociationResource_Read_IgnoresInheritedTags(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && req.URL.Path == tagAssociationBasePath {
			io.WriteString(w, specTagAssociationList)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1", "my_tag2")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	get := rec.only(t, http.MethodGet)
	if get.RawQuery != "details=true" {
		t.Errorf("query = %q, want details=true so inherited can be told apart", get.RawQuery)
	}

	var got res.TagAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if names := tfutil.SetToStrings(got.Tags); !sameSet(names, []string{"my_tag1"}) {
		t.Errorf("tags = %v, want only the direct tag my_tag1", names)
	}
}

func TestTagAssociationResource_Read_NotFoundRemovesState(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, specNoSuchTagException)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1")
	raw := tagAssociationValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 read must not error: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("404 read must remove the resource from state")
	}
}

func TestTagAssociationResource_Delete_RemovesEveryTagInState(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			io.WriteString(w, `{"code":0,"names":[]}`)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1", "my_tag2")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	want := map[string]interface{}{"tagsToRemove": []interface{}{"my_tag1", "my_tag2"}}
	resourcetest.AssertJSONEqualUnordered(t, string(mustJSON(t, want)), mustJSON(t, sent.Body))
	if sent.ContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json for a name-only remove", sent.ContentType)
	}
}

func TestTagAssociationResource_Delete_NotFoundIsSuccess(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, specNoSuchTagException)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 delete must be treated as success: %v", resp.Diagnostics)
	}
}

func TestTagAssociationResource_ImportState(t *testing.T) {
	r := res.NewAssociation().(resource.ResourceWithImportState)
	ctx := context.Background()
	s := tagAssociationSchema(t)
	nullModel := tagAssociationModel(t, "", "")
	nullModel.ID = types.StringNull()

	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, nullModel)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "my_metalake.TABLE.sales.orders"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Metalake.ValueString() != "my_metalake" {
		t.Errorf("metalake = %q", got.Metalake.ValueString())
	}
	if got.ObjectType.ValueString() != "TABLE" {
		t.Errorf("object_type = %q", got.ObjectType.ValueString())
	}
	if got.ObjectFullName.ValueString() != "sales.orders" {
		t.Errorf("object_full_name = %q", got.ObjectFullName.ValueString())
	}
	if got.ID.ValueString() != "my_metalake.TABLE.sales.orders" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
}

func TestTagAssociationResource_ImportState_Invalid(t *testing.T) {
	for _, id := range []string{"no_dots", "my_metalake.TABLE", "my_metalake.METALAKE.a", "my_metalake.ROLE.a", "my_metalake.TABLE."} {
		t.Run(id, func(t *testing.T) {
			r := res.NewAssociation().(resource.ResourceWithImportState)
			ctx := context.Background()
			s := tagAssociationSchema(t)
			nullModel := tagAssociationModel(t, "", "")
			nullModel.ID = types.StringNull()

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, nullModel)}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for invalid import ID %q", id)
			}
		})
	}
}

// VIEW only exists in the metadataObjectType enum from Gravitino 1.3.1 on. The
// resource must reject it before calling the association endpoint, naming the
// required version.
func TestTagAssociationResource_Create_RejectsViewOn130Server(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/version" {
			io.WriteString(w, `{"code":0,"version":{"version":"1.3.0"}}`)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	plan := tagAssociationModel(t, "VIEW", "sales.orders_view", "my_tag1")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for VIEW on a 1.3.0 server")
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("the association endpoint must not be called, got %d POSTs", n)
	}
	if !diagnosticContains(resp.Diagnostics, "requires Gravitino 1.3.1") {
		t.Errorf("diagnostics = %v, want the required version named", resp.Diagnostics)
	}
}

// A value-bearing association must switch to the v2 media type and the TagValue
// payload; the name-only entries travel in the same request without a value.
func TestTagAssociationResource_Create_WithValuesSendsV2Payload(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociationAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagAssociationBasePath {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	plan := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag2")
	plan.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	if sent.ContentType != "application/vnd.gravitino.v2+json" {
		t.Errorf("Content-Type = %q, want application/vnd.gravitino.v2+json", sent.ContentType)
	}
	added := sent.Body["tagsToAdd"]
	assertTagValueList(t, added, []map[string]interface{}{
		{"name": "my_tag1", "value": "finance"},
		{"name": "my_tag2"},
	})

	var got res.TagAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if values := tfutil.SetToStrings(got.Tags); !sameSet(values, []string{"my_tag2"}) {
		t.Errorf("tags = %v", values)
	}
	if entries := tagAssignmentEntries(t, got.Assignments); len(entries) != 1 || entries[0]["name"] != "my_tag1" || entries[0]["value"] != "finance" {
		t.Errorf("assignments = %v", entries)
	}
}

// The v2 media type only exists from 2.0.0: a value-bearing association on an
// older server must fail with the provider's version diagnostic.
func TestTagAssociationResource_Create_RejectsValuesBefore2000(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociationAtVersion(t, rec, "1.3.1", func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	plan := tagAssociationModel(t, "TABLE", "sales.orders")
	plan.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for assignments on a 1.3.1 server")
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("the association endpoint must not be called, got %d POSTs", n)
	}
	if !diagnosticContains(resp.Diagnostics, "requires Gravitino >= 2.0.0") {
		t.Errorf("diagnostics = %v, want the required version named", resp.Diagnostics)
	}
}

// A direct assignment is reported by Read together with its value; an inherited
// association is never part of this resource's state, whatever value it carries.
func TestTagAssociationResource_Read_ReportsAssignmentValues(t *testing.T) {
	const response = `{
  "code": 0,
  "tags": [
    {"name": "my_tag1", "assignmentValues": ["finance"], "inherited": false},
    {"name": "my_tag2", "assignmentValues": [], "inherited": false},
    {"name": "my_tag3", "assignmentValues": ["prod"], "inherited": true}
  ]
}`

	rec := &associationRecorder{}
	r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, response)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if values := tfutil.SetToStrings(got.Tags); !sameSet(values, []string{"my_tag2"}) {
		t.Errorf("tags = %v, want only the direct tag without a value", values)
	}
	entries := tagAssignmentEntries(t, got.Assignments)
	if len(entries) != 1 || entries[0]["name"] != "my_tag1" || entries[0]["value"] != "finance" {
		t.Errorf("assignments = %v, want my_tag1=finance only", entries)
	}
}

// Changing the value of an already associated tag removes the old assignment
// first and adds the new one, both through the v2 media type.
func TestTagAssociationResource_Update_ValueChangeRemovesThenAdds(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociationAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders")
	state.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})
	plan := tagAssociationModel(t, "TABLE", "sales.orders")
	plan.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "engineering"})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	posts := rec.onlyMethod(t, http.MethodPost, 2)
	assertTagValueList(t, posts[0].Body["tagsToRemove"], []map[string]interface{}{
		{"name": "my_tag1", "value": "finance"},
	})
	assertTagValueList(t, posts[1].Body["tagsToAdd"], []map[string]interface{}{
		{"name": "my_tag1", "value": "engineering"},
	})
	for i, post := range posts {
		if post.ContentType != "application/vnd.gravitino.v2+json" {
			t.Errorf("request %d: Content-Type = %q, want the v2 media type", i, post.ContentType)
		}
	}
}

// SEMANTIC_MODEL and ONTOLOGY join the shared metadataObjectType enum in
// Gravitino 2.0.0. The association resource must reject them before calling the
// endpoint on an older server and accept them on 2.0.0.
func TestTagAssociationResource_Create_GatesGravitino200ObjectTypes(t *testing.T) {
	for _, tc := range []struct {
		version   string
		wantError bool
	}{
		{"1.3.1", true},
		{"2.0.0", false},
	} {
		for _, objectType := range []string{"SEMANTIC_MODEL", "ONTOLOGY"} {
			t.Run(tc.version+"/"+objectType, func(t *testing.T) {
				rec := &associationRecorder{}
				r := newTagAssociation(t, rec, func(w http.ResponseWriter, req *http.Request) {
					if req.URL.Path == "/api/version" {
						fmt.Fprintf(w, `{"code":0,"version":{"version":%q}}`, tc.version)
						return
					}
					fmt.Fprint(w, specTagAssociationNames)
				})

				s := tagAssociationSchema(t)
				plan := tagAssociationModel(t, objectType, "sales.semantic_model", "my_tag1")

				resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
				r.Create(context.Background(), resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)}}, resp)

				if tc.wantError {
					if !resp.Diagnostics.HasError() {
						t.Fatal("expected a version diagnostic")
					}
					if n := rec.count(http.MethodPost); n != 0 {
						t.Errorf("the association endpoint must not be called, got %d POSTs", n)
					}
					if !diagnosticContains(resp.Diagnostics, "requires Gravitino 2.0.0") {
						t.Errorf("diagnostics = %v, want the required version named", resp.Diagnostics)
					}
					return
				}

				if resp.Diagnostics.HasError() {
					t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
				}
				if n := rec.count(http.MethodPost); n != 1 {
					t.Errorf("expected one association POST on 2.0.0, got %d", n)
				}
			})
		}
	}
}

// Adding one value-bearing entry next to untouched name-only tags travels in one
// v2 request.
func TestTagAssociationResource_Update_AddsValueBearingTag(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociationAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag2")
	plan := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag2")
	plan.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagAssociationValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	assertTagValueList(t, sent.Body["tagsToAdd"], []map[string]interface{}{
		{"name": "my_tag1", "value": "finance"},
	})
	if _, ok := sent.Body["tagsToRemove"]; ok {
		t.Errorf("body = %v, want no removals", sent.Body)
	}
}

// Destroy removes the exact name/value pairs, so a value-bearing assignment is
// detached rather than left behind.
func TestTagAssociationResource_Delete_RemovesValuesWithV2(t *testing.T) {
	rec := &associationRecorder{}
	r := newTagAssociationAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			io.WriteString(w, specTagAssociationNames)
			return
		}
		http.NotFound(w, req)
	})

	s := tagAssociationSchema(t)
	ctx := context.Background()
	state := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag2")
	state.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagAssociationValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	if sent.ContentType != "application/vnd.gravitino.v2+json" {
		t.Errorf("Content-Type = %q, want the v2 media type", sent.ContentType)
	}
	assertTagValueList(t, sent.Body["tagsToRemove"], []map[string]interface{}{
		{"name": "my_tag2"},
		{"name": "my_tag1", "value": "finance"},
	})
}

// A tag name may not appear in both tags and assignments: the payload would be
// ambiguous.
func TestTagAssociationResource_ValidateConfig_RejectsNameInBoth(t *testing.T) {
	r := res.NewAssociation().(resource.ResourceWithValidateConfig)
	s := tagAssociationSchema(t)
	ctx := context.Background()
	config := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag1")
	config.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.ValidateConfigResponse{}
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{
		Config: tfsdk.Config{Schema: s, Raw: tagAssociationValue(t, s, config)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a name in both tags and assignments")
	}
	if !diagnosticContains(resp.Diagnostics, "appears in both tags and assignments") {
		t.Errorf("diagnostics = %v, want the overlapping name named", resp.Diagnostics)
	}
}

func TestTagAssociationResource_ValidateConfig_AcceptsDisjointSets(t *testing.T) {
	r := res.NewAssociation().(resource.ResourceWithValidateConfig)
	s := tagAssociationSchema(t)
	ctx := context.Background()
	config := tagAssociationModel(t, "TABLE", "sales.orders", "my_tag2")
	config.Assignments = tagAssignmentSet(t, [2]string{"my_tag1", "finance"})

	resp := &resource.ValidateConfigResponse{}
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{
		Config: tfsdk.Config{Schema: s, Raw: tagAssociationValue(t, s, config)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("expected a valid config, got %v", resp.Diagnostics)
	}
}

func tagAssignmentSet(t *testing.T, entries ...[2]string) types.Set {
	t.Helper()
	items := make([]attr.Value, 0, len(entries))
	for _, entry := range entries {
		object, diags := types.ObjectValue(res.TagAssignmentAttrTypes, map[string]attr.Value{
			"name":  types.StringValue(entry[0]),
			"value": types.StringValue(entry[1]),
		})
		if diags.HasError() {
			t.Fatalf("assignment object: %v", diags)
		}
		items = append(items, object)
	}
	return types.SetValueMust(types.ObjectType{AttrTypes: res.TagAssignmentAttrTypes}, items)
}

// tagAssignmentEntries renders the assignments set as name/value maps, so a test
// can assert it regardless of the set's iteration order.
func tagAssignmentEntries(t *testing.T, set types.Set) []map[string]string {
	t.Helper()
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	entries := make([]map[string]string, 0, len(set.Elements()))
	for _, element := range set.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			t.Fatalf("assignment = %T, want types.Object", element)
		}
		name, _ := object.Attributes()["name"].(types.String)
		value, _ := object.Attributes()["value"].(types.String)
		entries = append(entries, map[string]string{"name": name.ValueString(), "value": value.ValueString()})
	}
	return entries
}

// assertTagValueList compares a tagsToAdd/tagsToRemove array as a set of
// objects: the API gives the entries no meaningful order.
func assertTagValueList(t *testing.T, got interface{}, want []map[string]interface{}) {
	t.Helper()
	raw, ok := got.([]interface{})
	if !ok {
		t.Fatalf("value = %#v, want an array", got)
	}
	canonical := func(values []interface{}) []string {
		encoded := make([]string, 0, len(values))
		for _, value := range values {
			b, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			encoded = append(encoded, string(b))
		}
		sort.Strings(encoded)
		return encoded
	}

	wantValues := make([]interface{}, 0, len(want))
	for _, entry := range want {
		wantValues = append(wantValues, entry)
	}

	gotEncoded := canonical(raw)
	wantEncoded := canonical(wantValues)
	if strings.Join(gotEncoded, ",") != strings.Join(wantEncoded, ",") {
		t.Errorf("entries = %v, want %v", gotEncoded, wantEncoded)
	}
}

func (rec *associationRecorder) onlyMethod(t *testing.T, method string, count int) []associationRequest {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var found []associationRequest
	for _, req := range rec.requests {
		if req.Method == method {
			found = append(found, req)
		}
	}
	if len(found) != count {
		t.Fatalf("expected exactly %d %s requests, got %d (%v)", count, method, len(found), rec.requests)
	}
	return found
}

func mustJSON(t *testing.T, value interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	g := append([]string(nil), got...)
	w := append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	return strings.Join(g, "\x00") == strings.Join(w, "\x00")
}

func diagnosticContains(diags diag.Diagnostics, substr string) bool {
	for _, d := range diags {
		if strings.Contains(d.Summary(), substr) || strings.Contains(d.Detail(), substr) {
			return true
		}
	}
	return false
}
