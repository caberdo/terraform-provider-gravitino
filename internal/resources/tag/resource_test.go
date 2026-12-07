package tag_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/tag"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Payloads below are copied literally from the Gravitino v1.3.0 OpenAPI spec
// (docs/open-api/tags.yaml).

const (
	tagBasePath    = "/api/metalakes/test_metalake/tags"
	tagItemPath    = tagBasePath + "/my_tag1"
	tagJSONMedia   = "application/vnd.gravitino.v1+json"
	specTagCreate  = `{"name":"my_tag1","comment":"This is my tag1","properties":{"key1":"value1","key2":"value2"}}`
	specTagDropped = `{"code": 0, "dropped": true}`

	// components/examples/TagResponse
	specTagResponse = `{
  "code": 0,
  "tag": {
    "name": "my_tag1",
    "comment": "This is my tag1",
    "properties": {
      "key1": "value1",
      "key2": "value2"
    },
    "audit": {
      "creator": "gravitino",
      "createTime": "2023-12-08T03:41:25.595Z"
    },
    "inherited": false
  }
}`

	// components/examples/NoSuchTagException
	specNoSuchTagException = `{
  "code": 1003,
  "type": "NoSuchTagException",
  "message": "Failed to operate tag(s) [my_tag] operation [LOAD] under metalake [my_test_metalake], reason [NoSuchTagException]",
  "stack": [
    "org.apache.gravitino.exceptions.NoSuchTagException: Tag my_tag does not exist",
    "..."
  ]
}`
)

type tagRecorder struct {
	mu       sync.Mutex
	requests []tagRequest
}

type tagRequest struct {
	Method string
	Path   string
	Body   map[string]interface{}
}

func (rec *tagRecorder) record(r *http.Request) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var body map[string]interface{}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	rec.requests = append(rec.requests, tagRequest{Method: r.Method, Path: r.URL.Path, Body: body})
}

func (rec *tagRecorder) only(t *testing.T, method string) tagRequest {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var found []tagRequest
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

func (rec *tagRecorder) count(method string) int {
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

func newTagResource(t *testing.T, rec *tagRecorder, handler func(w http.ResponseWriter, r *http.Request)) *res.TagResource {
	t.Helper()
	return newTagResourceAtVersion(t, rec, "", handler)
}

// newTagResourceAtVersion builds a resource whose client already detected the
// server version, the way provider.Configure leaves it. An empty version skips
// the probe and leaves the version unknown, which the permissive gates treat as
// current.
func newTagResourceAtVersion(t *testing.T, rec *tagRecorder, version string, handler func(w http.ResponseWriter, r *http.Request)) *res.TagResource {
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
	r := res.New()
	r.(*res.TagResource).SetClient(c)
	return r.(*res.TagResource)
}

func tagSchema(t *testing.T) schema.Schema {
	t.Helper()
	r := res.New()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func tagModel(t *testing.T, name, comment types.String, properties types.Map, audit types.Object, inherited types.Bool) res.TagResourceModel {
	t.Helper()
	return res.TagResourceModel{
		ID:               types.StringValue("test_metalake." + name.ValueString()),
		Metalake:         types.StringValue("test_metalake"),
		Name:             name,
		Comment:          comment,
		Properties:       properties,
		Audit:            audit,
		Inherited:        inherited,
		AllowedValues:    types.SetNull(types.StringType),
		AssignmentValues: types.SetNull(types.StringType),
	}
}

func tagValue(t *testing.T, s schema.Schema, model res.TagResourceModel) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	obj, diags := types.ObjectValueFrom(ctx, s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build object: %v", diags)
	}
	v, err := obj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert to terraform value: %v", err)
	}
	return v
}

// TestTagResourceModelsMatchSchema keeps both Terraform models and the nested
// audit object in lockstep with their schemas.
func TestTagResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	res.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, res.TagResourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	audit, ok := resp.Schema.Attributes["audit"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("audit attribute = %T, want schema.ObjectAttribute", resp.Schema.Attributes["audit"])
	}
	modeltest.AssertAttributesMatch(t, models.AuditTFSDK{}, modeltest.Keys(audit.AttributeTypes))

	association := &resource.SchemaResponse{}
	res.NewAssociation().Schema(context.Background(), resource.SchemaRequest{}, association)
	if association.Diagnostics.HasError() {
		t.Fatalf("unexpected association schema diagnostics: %v", association.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, res.TagAssociationResourceModel{}, association.Schema.Attributes, association.Schema.Blocks)

	assignments, ok := association.Schema.Attributes["assignments"].(schema.SetNestedAttribute)
	if !ok {
		t.Fatalf("assignments attribute = %T, want schema.SetNestedAttribute", association.Schema.Attributes["assignments"])
	}
	modeltest.AssertAttributesMatch(t, res.TagAssignmentModel{}, modeltest.Keys(assignments.NestedObject.Attributes))
	if got, want := modeltest.Keys(assignments.NestedObject.Attributes), modeltest.Keys(res.TagAssignmentAttrTypes); !slices.Equal(got, want) {
		t.Errorf("assignments attributes = %v, TagAssignmentAttrTypes = %v", got, want)
	}
}

func TestTagResource_Schema(t *testing.T) {
	r := res.New()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.TODO(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_tag" {
		t.Fatalf("expected gravitino_tag, got %s", resp.TypeName)
	}

	s := tagSchema(t)
	for _, name := range []string{"id", "metalake", "name", "comment", "properties", "audit", "inherited"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}
	inherited, ok := s.Attributes["inherited"].(schema.BoolAttribute)
	if !ok {
		t.Fatal("inherited must be a bool attribute")
	}
	if !inherited.Computed {
		t.Error("inherited must be computed")
	}
	if len(inherited.PlanModifiers) == 0 {
		t.Error("inherited must carry UseStateForUnknown so it is never unknown in state")
	}
	audit, ok := s.Attributes["audit"].(schema.ObjectAttribute)
	if !ok {
		t.Fatal("audit must be an object attribute")
	}
	if len(audit.PlanModifiers) != 0 {
		t.Error("audit must not use UseStateForUnknown: Gravitino rewrites lastModifier/lastModifiedTime on every update, so the plan value must stay unknown")
	}
}

// The create request must be exactly the spec's TagCreate example: the real 1.3.0
// server rejects unknown fields (UnrecognizedPropertyException).
func TestTagResource_Create_SendsSpecPayload(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagBasePath {
			io.WriteString(w, specTagResponse)
			return
		}
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1", "key2": "value2"}),
		types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	var expected map[string]interface{}
	if err := json.Unmarshal([]byte(specTagCreate), &expected); err != nil {
		t.Fatalf("spec example: %v", err)
	}
	if !reflect.DeepEqual(sent.Body, expected) {
		t.Errorf("create body = %#v, want the spec's TagCreate example %#v", sent.Body, expected)
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "test_metalake.my_tag1" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
	if got.Comment.ValueString() != "This is my tag1" {
		t.Errorf("comment = %q", got.Comment.ValueString())
	}
	if got.Inherited.IsNull() || got.Inherited.IsUnknown() || got.Inherited.ValueBool() {
		t.Errorf("inherited = %v, want false from the spec response", got.Inherited)
	}
	if got.Audit.IsNull() || got.Audit.IsUnknown() {
		t.Fatalf("audit = %v, want the server value", got.Audit)
	}
	if creator, ok := got.Audit.Attributes()["creator"].(types.String); !ok || creator.ValueString() != "gravitino" {
		t.Errorf("audit.creator = %v, want gravitino", got.Audit.Attributes()["creator"])
	}
}

// inherited is nullable in the spec: a response without it must yield a known null.
func TestTagResource_Read_InheritedNullWhenServerOmitsIt(t *testing.T) {
	const responseWithoutInherited = `{"code":0,"tag":{"name":"my_tag1","comment":"This is my tag1","properties":{"key1":"value1"}}}`

	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, responseWithoutInherited)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolValue(false))

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if !got.Inherited.IsNull() || got.Inherited.IsUnknown() {
		t.Errorf("inherited = %v, want a known null", got.Inherited)
	}
	if !got.Audit.IsNull() || got.Audit.IsUnknown() {
		t.Errorf("audit = %v, want a known null when the server reports none", got.Audit)
	}
	// The imported state has no properties: Read must reconstruct them from the
	// server instead of leaving them null.
	if got.Properties.IsNull() || len(got.Properties.Elements()) != 1 {
		t.Errorf("properties = %v, want the server property after import", got.Properties)
	}
}

func TestTagResource_Read_NotFoundRemovesState(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, specNoSuchTagException)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringNull(), types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	raw := tagValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 read must not error: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("404 read must remove the resource from state")
	}
}

// All four spec update types must be sent, and a rename must target the old name.
func TestTagResource_Update_SendsSpecPayload(t *testing.T) {
	const responseAfterUpdate = `{
  "code": 0,
  "tag": {
    "name": "my_tag_new",
    "comment": "This is my new tag comment",
    "properties": {
      "key1": "value1"
    },
    "audit": {
      "creator": "gravitino",
      "createTime": "2023-12-08T03:41:25.595Z"
    },
    "inherited": false
  }
}`

	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut && req.URL.Path == tagItemPath {
			io.WriteString(w, responseAfterUpdate)
			return
		}
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1", "key2": "value2"}),
		types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	plan := tagModel(t, types.StringValue("my_tag_new"), types.StringValue("This is my new tag comment"),
		stringMap(t, map[string]string{"key1": "value1"}),
		types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPut)
	if sent.Path != tagItemPath {
		t.Errorf("rename must be sent to the old tag name %q, got %q", tagItemPath, sent.Path)
	}
	assertTagUpdates(t, sent.Body, []map[string]interface{}{
		{"@type": "rename", "newName": "my_tag_new"},
		{"@type": "updateComment", "newComment": "This is my new tag comment"},
		{"@type": "removeProperty", "property": "key2"},
	})

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Name.ValueString() != "my_tag_new" {
		t.Errorf("name = %q, want the renamed tag", got.Name.ValueString())
	}
	if got.ID.ValueString() != "test_metalake.my_tag_new" {
		t.Errorf("id = %q, want the id to follow the rename", got.ID.ValueString())
	}
	if got.Comment.ValueString() != "This is my new tag comment" {
		t.Errorf("comment = %q", got.Comment.ValueString())
	}
	// The plan's audit is unknown (no UseStateForUnknown): Update must write the
	// server value because Gravitino rewrites lastModifier on every update.
	if got.Audit.IsNull() || got.Audit.IsUnknown() {
		t.Errorf("audit = %v, want the server value after the update", got.Audit)
	}
	if got.Inherited.IsUnknown() {
		t.Error("inherited must never be unknown in state after an update")
	}
}

func TestTagResource_Update_SetPropertyPayload(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, specTagResponse)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{}), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1"}),
		types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	assertTagUpdates(t, rec.only(t, http.MethodPut).Body, []map[string]interface{}{
		{"@type": "setProperty", "property": "key1", "value": "value1"},
	})
}

// Clearing a tag comment uses updateComment with an empty newComment (the spec
// has no removeComment).
func TestTagResource_Update_ClearsCommentWithEmptyNewComment(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, `{"code":0,"tag":{"name":"my_tag1","comment":"","inherited":null}}`)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue(""),
		types.MapNull(types.StringType), types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	assertTagUpdates(t, rec.only(t, http.MethodPut).Body, []map[string]interface{}{
		{"@type": "updateComment", "newComment": ""},
	})
}

// With nothing to change the resource must not send an update request, and every
// computed attribute must still be written from a real server read.
func TestTagResource_Update_NoChangesRefreshesState(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, specTagResponse)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1", "key2": "value2"}),
		types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1", "key2": "value2"}),
		types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	if rec.count(http.MethodPut) != 0 {
		t.Error("no update request must be sent when nothing changed")
	}
	if rec.count(http.MethodGet) != 1 {
		t.Error("the resource must refresh from the server when nothing changed")
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Inherited.IsNull() || got.Inherited.IsUnknown() {
		t.Errorf("inherited = %v, want the server value", got.Inherited)
	}
	if got.Audit.IsNull() || got.Audit.IsUnknown() {
		t.Errorf("audit = %v, want the server value", got.Audit)
	}
	if got.Properties.IsNull() || len(got.Properties.Elements()) != 2 {
		t.Errorf("properties = %v, want the two server properties", got.Properties)
	}
}

func TestTagResource_Delete(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, specTagDropped)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"), types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
	}
	if rec.count(http.MethodDelete) != 1 {
		t.Fatal("delete was not called")
	}
}

func TestTagResource_Delete_NotFoundIsSuccess(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, specNoSuchTagException)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringNull(), types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 delete must be treated as success: %v", resp.Diagnostics)
	}
}

func TestTagResource_ImportState(t *testing.T) {
	r := res.New().(resource.ResourceWithImportState)
	ctx := context.Background()
	s := tagSchema(t)

	nullModel := res.TagResourceModel{
		ID:               types.StringNull(),
		Metalake:         types.StringNull(),
		Name:             types.StringNull(),
		Comment:          types.StringNull(),
		Properties:       types.MapNull(types.StringType),
		Audit:            types.ObjectNull(res.AuditAttrTypes),
		Inherited:        types.BoolNull(),
		AllowedValues:    types.SetNull(types.StringType),
		AssignmentValues: types.SetNull(types.StringType),
	}

	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, nullModel)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "my_metalake.my_tag"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Metalake.ValueString() != "my_metalake" || got.Name.ValueString() != "my_tag" {
		t.Errorf("imported state = %#v", got)
	}
	if got.ID.ValueString() != "my_metalake.my_tag" {
		t.Errorf("imported id = %q", got.ID.ValueString())
	}
}

func TestTagResource_ImportState_Invalid(t *testing.T) {
	for _, id := range []string{"no_dot_here", ".my_tag", "my_metalake.", ""} {
		t.Run(id, func(t *testing.T) {
			r := res.New().(resource.ResourceWithImportState)
			ctx := context.Background()
			s := tagSchema(t)

			nullModel := res.TagResourceModel{
				ID:               types.StringNull(),
				Metalake:         types.StringNull(),
				Name:             types.StringNull(),
				Comment:          types.StringNull(),
				Properties:       types.MapNull(types.StringType),
				Audit:            types.ObjectNull(res.AuditAttrTypes),
				Inherited:        types.BoolNull(),
				AllowedValues:    types.SetNull(types.StringType),
				AssignmentValues: types.SetNull(types.StringType),
			}

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, nullModel)}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for invalid import ID %q", id)
			}
		})
	}
}

// A rename changes the id (metalake.name). The id attribute uses
// UseStateForUnknown, so ModifyPlan must mark it unknown as soon as the name
// changes; otherwise Terraform rejects the applied rename with "provider
// produced inconsistent result after apply".
// TestTagResource_IdPlanModifier asserts the id is guarded by
// models.CompoundID("metalake", "name"), which marks it unknown on a rename and
// keeps it otherwise.
func TestTagResource_IdPlanModifier(t *testing.T) {
	s := tagSchema(t)

	idAttr, ok := s.Attributes["id"].(schema.StringAttribute)
	if !ok || len(idAttr.PlanModifiers) != 1 {
		t.Fatalf("id must carry exactly one plan modifier, got %#v", s.Attributes["id"])
	}
	modifier, ok := idAttr.PlanModifiers[0].(models.CompoundIDPlanModifier)
	if !ok {
		t.Fatalf("id plan modifier = %T, want models.CompoundIDPlanModifier", idAttr.PlanModifiers[0])
	}
	if got := modifier.Components; len(got) != 2 || got[0] != "metalake" || got[1] != "name" {
		t.Errorf("id components = %v, want [metalake name]", got)
	}
}

// Tags cannot be moved between metalakes, but they can be renamed in place.
func TestTagResource_PlanModifiers(t *testing.T) {
	s := tagSchema(t)

	metalake, ok := s.Attributes["metalake"].(schema.StringAttribute)
	if !ok {
		t.Fatal("metalake must be a string attribute")
	}
	if !tagStringRequiresReplace(t, metalake, "old", "new") {
		t.Error("metalake: changing the value must require replacement")
	}

	name, ok := s.Attributes["name"].(schema.StringAttribute)
	if !ok {
		t.Fatal("name must be a string attribute")
	}
	if tagStringRequiresReplace(t, name, "my_tag1", "my_tag_new") {
		t.Error("name: a rename must be applied in place, not by replacing the tag")
	}
}

// specTagResponseWithValues combines the spec's TagResponse example with the
// allowedValues of its TagCreate example; tags.yaml has no example that carries
// the two 2.0.0 arrays, but both field names and their null/array semantics come
// from the Tag schema.
const specTagResponseWithValues = `{
  "code": 0,
  "tag": {
    "name": "my_tag1",
    "comment": "This is my tag1",
    "properties": {"key1": "value1", "key2": "value2"},
    "audit": {"creator": "gravitino", "createTime": "2023-12-08T03:41:25.595Z"},
    "inherited": false,
    "allowedValues": ["finance", "engineering"],
    "assignmentValues": ["finance"]
  }
}`

// Gravitino 2.0.0 accepts allowedValues on create and reports it on read; the
// resource must round-trip it.
func TestTagResource_Create_AllowedValuesRoundTrip(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResourceAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagBasePath {
			io.WriteString(w, specTagResponseWithValues)
			return
		}
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		stringMap(t, map[string]string{"key1": "value1", "key2": "value2"}),
		types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())
	plan.AllowedValues = tagStringSet(t, "finance", "engineering")
	plan.AssignmentValues = types.SetUnknown(types.StringType)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	want := map[string]interface{}{
		"name":          "my_tag1",
		"comment":       "This is my tag1",
		"properties":    map[string]interface{}{"key1": "value1", "key2": "value2"},
		"allowedValues": []interface{}{"finance", "engineering"},
	}
	resourcetest.AssertJSONEqualUnordered(t, string(mustJSON(t, want)), mustJSON(t, sent.Body))

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if values := tfutil.SetToStrings(got.AllowedValues); !sameSet(values, []string{"finance", "engineering"}) {
		t.Errorf("allowed_values = %v, want the server's two values", values)
	}
	if values := tfutil.SetToStrings(got.AssignmentValues); !sameSet(values, []string{"finance"}) {
		t.Errorf("assignment_values = %v, want the server's value", values)
	}
}

// An empty allowed_values set means "the tag can only be assigned without a
// value", which the API spells as an empty array, not as an omitted field.
func TestTagResource_Create_EmptyAllowedValuesSendsEmptyArray(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResourceAtVersion(t, rec, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagBasePath {
			io.WriteString(w, `{"code":0,"tag":{"name":"my_tag1","allowedValues":[]}}`)
			return
		}
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringNull(),
		types.MapNull(types.StringType), types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())
	plan.AllowedValues = tagStringSet(t)
	plan.AssignmentValues = types.SetUnknown(types.StringType)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	values, ok := sent.Body["allowedValues"].([]interface{})
	if !ok || len(values) != 0 {
		t.Errorf("allowedValues = %#v, want an empty array", sent.Body["allowedValues"])
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.AllowedValues.IsNull() || len(got.AllowedValues.Elements()) != 0 {
		t.Errorf("allowed_values = %v, want a known empty set", got.AllowedValues)
	}
}

// allowed_values is a 2.0.0 API addition: an older server must answer with the
// provider's version diagnostic, not with an opaque 400.
func TestTagResource_Create_RejectsAllowedValuesBefore2000(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResourceAtVersion(t, rec, "1.3.1", func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringNull(),
		types.MapNull(types.StringType), types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())
	plan.AllowedValues = tagStringSet(t, "finance")
	plan.AssignmentValues = types.SetUnknown(types.StringType)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for allowed_values on a 1.3.1 server")
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("the create endpoint must not be called, got %d POSTs", n)
	}
	if !diagnosticContains(resp.Diagnostics, "requires Gravitino >= 2.0.0") {
		t.Errorf("diagnostics = %v, want the required version named", resp.Diagnostics)
	}
}

func TestTagResource_Read_ReportsTagValues(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, specTagResponseWithValues)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if values := tfutil.SetToStrings(got.AllowedValues); !sameSet(values, []string{"finance", "engineering"}) {
		t.Errorf("allowed_values = %v", values)
	}
	if values := tfutil.SetToStrings(got.AssignmentValues); !sameSet(values, []string{"finance"}) {
		t.Errorf("assignment_values = %v", values)
	}
}

// allowed_values is create-only: the 2.0.0 tag update API has no such change, so
// a modification must fail with an explicit diagnostic instead of being dropped.
func TestTagResource_Update_RejectsAllowedValuesChange(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringNull(),
		types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	state.AllowedValues = tagStringSet(t, "finance")
	state.AssignmentValues = types.SetNull(types.StringType)
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringNull(),
		types.MapNull(types.StringType), types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())
	plan.AllowedValues = tagStringSet(t, "engineering")
	plan.AssignmentValues = types.SetUnknown(types.StringType)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected allowed_values to be rejected on update")
	}
	if !diagnosticContains(resp.Diagnostics, "create-only") {
		t.Errorf("diagnostics = %v, want the create-only explanation", resp.Diagnostics)
	}
	if n := rec.count(http.MethodPut); n != 0 {
		t.Errorf("no update may be sent, got %d PUTs", n)
	}
}

// An unchanged allowed_values set must not block an unrelated update.
func TestTagResource_Update_UnchangedAllowedValuesIsAccepted(t *testing.T) {
	rec := &tagRecorder{}
	r := newTagResource(t, rec, func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, specTagResponseWithValues)
	})

	s := tagSchema(t)
	ctx := context.Background()
	state := tagModel(t, types.StringValue("my_tag1"), types.StringValue("This is my tag1"),
		types.MapNull(types.StringType), types.ObjectNull(res.AuditAttrTypes), types.BoolNull())
	state.AllowedValues = tagStringSet(t, "finance", "engineering")
	state.AssignmentValues = types.SetNull(types.StringType)
	plan := tagModel(t, types.StringValue("my_tag1"), types.StringValue("new comment"),
		types.MapNull(types.StringType), types.ObjectUnknown(res.AuditAttrTypes), types.BoolUnknown())
	plan.AllowedValues = tagStringSet(t, "finance", "engineering")
	plan.AssignmentValues = types.SetUnknown(types.StringType)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}
	if n := rec.count(http.MethodPut); n != 1 {
		t.Errorf("expected one comment update, got %d PUTs", n)
	}
	assertTagUpdates(t, rec.only(t, http.MethodPut).Body, []map[string]interface{}{
		{"@type": "updateComment", "newComment": "new comment"},
	})
}

func tagStringSet(t *testing.T, values ...string) types.Set {
	t.Helper()
	set, diags := tfutil.StringsToSet(values)
	if diags.HasError() {
		t.Fatalf("set: %v", diags)
	}
	return set
}

func tagStringRequiresReplace(t *testing.T, attr schema.StringAttribute, state, plan string) bool {
	t.Helper()
	req := planmodifier.StringRequest{
		State:       tfsdk.State{Raw: tftypes.NewValue(tftypes.String, state)},
		StateValue:  types.StringValue(state),
		Plan:        tfsdk.Plan{Raw: tftypes.NewValue(tftypes.String, plan)},
		PlanValue:   types.StringValue(plan),
		ConfigValue: types.StringValue(plan),
	}
	resp := &planmodifier.StringResponse{}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyString(context.Background(), req, resp)
	}
	return resp.RequiresReplace
}

func assertTagUpdates(t *testing.T, body map[string]interface{}, want []map[string]interface{}) {
	t.Helper()
	raw, ok := body["updates"]
	if !ok {
		t.Fatalf("update body has no %q field: %#v", "updates", body)
	}
	gotList, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("updates is not a list: %#v", raw)
	}
	var got []map[string]interface{}
	for _, item := range gotList {
		m, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("update item is not an object: %#v", item)
		}
		got = append(got, m)
	}
	if canonicalTagUpdates(t, got) != canonicalTagUpdates(t, want) {
		t.Errorf("updates = %s, want %s", canonicalTagUpdates(t, got), canonicalTagUpdates(t, want))
	}
}

func canonicalTagUpdates(t *testing.T, updates []map[string]interface{}) string {
	t.Helper()
	encoded := make([]string, 0, len(updates))
	for _, u := range updates {
		b, err := json.Marshal(u)
		if err != nil {
			t.Fatalf("marshal update: %v", err)
		}
		encoded = append(encoded, string(b))
	}
	sort.Strings(encoded)
	return strings.Join(encoded, ",")
}

// stringMap builds a known map value for the test models.
func stringMap(t *testing.T, values map[string]string) types.Map {
	t.Helper()
	elements := make(map[string]attr.Value, len(values))
	for k, v := range values {
		elements[k] = types.StringValue(v)
	}
	return types.MapValueMust(types.StringType, elements)
}
