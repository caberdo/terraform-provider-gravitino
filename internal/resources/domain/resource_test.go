package domain_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/domain"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// domainResponse is the verbatim `DomainResponse` example of domains.yaml.
const domainResponse = `{
  "code": 0,
  "domain": {
    "name": "Finance",
    "properties": {},
    "status": "draft",
    "audit": {
      "creator": "user",
      "createTime": "2026-10-01T00:00:00Z"
    }
  }
}`

// richDomainResponse echoes the attributes baseModel configures, so a test can
// assert that the server value is what reaches state.
const richDomainResponse = `{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "audit": {
      "creator": "user",
      "createTime": "2026-10-01T00:00:00Z"
    }
  }
}`

// noSuchDomainError is the shape of a NoSuchDomainException response, returned
// by the Gravitino server with HTTP status 404.
const noSuchDomainError = `{
  "code": 1003,
  "type": "NoSuchDomainException",
  "message": "Failed to operate domain(s) [Finance] operation [LOAD] under metalake [my_test_metalake]",
  "stack": ["org.apache.gravitino.exceptions.NoSuchDomainException: Domain Finance does not exist"]
}`

func domainSchema(t *testing.T) schema.Schema {
	t.Helper()
	r := res.New()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func tfValue(t *testing.T, ctx context.Context, s schema.Schema, model res.DomainResourceModel) tftypes.Value {
	return resourcetest.TFValue(t, ctx, s, model)
}

func backingTag(name string, create bool) types.Object {
	return types.ObjectValueMust(res.BackingTagAttrTypes, map[string]attr.Value{
		"name":   types.StringValue(name),
		"create": types.BoolValue(create),
	})
}

func baseModel() res.DomainResourceModel {
	return res.DomainResourceModel{
		Metalake: types.StringValue("my_test_metalake"),
		Name:     types.StringValue("Finance"),
		Comment:  types.StringValue("Finance domain"),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{
			"owner": types.StringValue("finance-team"),
		}),
		Status:     types.StringValue("draft"),
		Parent:     types.StringNull(),
		BackingTag: backingTag("finance", false),
		Audit:      types.ObjectNull(res.AuditAttrTypes),
	}
}

// TestDomainResourceModelsMatchSchema keeps both Terraform models and the nested
// backing_tag and audit objects in lockstep with their schemas.
func TestDomainResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	res.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, res.DomainResourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	backingTagAttr, ok := resp.Schema.Attributes["backing_tag"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("backing_tag attribute = %T, want schema.SingleNestedAttribute", resp.Schema.Attributes["backing_tag"])
	}
	modeltest.AssertAttributesMatch(t, res.DomainBackingTagModel{}, modeltest.Keys(backingTagAttr.Attributes))

	audit, ok := resp.Schema.Attributes["audit"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("audit attribute = %T, want schema.ObjectAttribute", resp.Schema.Attributes["audit"])
	}
	modeltest.AssertAttributesMatch(t, models.AuditTFSDK{}, modeltest.Keys(audit.AttributeTypes))
}

func TestDomainResource_Metadata(t *testing.T) {
	r := res.New()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_domain" {
		t.Fatalf("expected gravitino_domain, got %s", resp.TypeName)
	}
}

// TestDomainResource_SchemaUpdatePolicy locks in which attributes may be changed
// in place (per domains.yaml) and which ones force a replacement.
func TestDomainResource_SchemaUpdatePolicy(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	// metalake is the parent identifier; domains.yaml has no request to move a
	// domain between metalakes.
	metalakeAttr := s.Attributes["metalake"].(schema.StringAttribute)
	if _, requiresReplace := stringPlan(ctx, metalakeAttr, types.StringValue("old"), types.StringValue("new")); !requiresReplace {
		t.Fatal("metalake: changing this value must force a replacement")
	}

	// name, comment, status and parent all have an in-place update, so none of
	// them may force a replacement.
	for _, name := range []string{"name", "comment", "status", "parent"} {
		attr := s.Attributes[name].(schema.StringAttribute)
		if _, requiresReplace := stringPlan(ctx, attr, types.StringValue("old"), types.StringValue("new")); requiresReplace {
			t.Fatalf("%s: must be updateable in place, but RequiresReplace is set", name)
		}
	}

	// The UUID carrying attributes must keep their prior value on an
	// unknown plan, or an update that changes something else produces an
	// inconsistent result.
	for _, name := range []string{"comment", "status", "parent"} {
		attr := s.Attributes[name].(schema.StringAttribute)
		planned, _ := stringPlan(ctx, attr, types.StringValue("prior"), types.StringUnknown())
		if planned.IsUnknown() || planned.IsNull() || planned.ValueString() != "prior" {
			t.Fatalf("%s: expected UseStateForUnknown to keep the prior state value, got %v", name, planned)
		}
	}

	priorProps := types.MapValueMust(types.StringType, map[string]attr.Value{"key1": types.StringValue("value1")})
	propAttr := s.Attributes["properties"].(schema.MapAttribute)
	plannedProps, _ := mapPlan(ctx, propAttr, priorProps, types.MapUnknown(types.StringType))
	if plannedProps.IsUnknown() || !plannedProps.Equal(priorProps) {
		t.Fatalf("properties: expected UseStateForUnknown to keep the prior state value, got %v", plannedProps)
	}

	// audit carries no UseStateForUnknown: the server rewrites it on every
	// modify, so the plan must leave it "known after apply".
	auditAttr := s.Attributes["audit"].(schema.ObjectAttribute)
	priorAudit := types.ObjectValueMust(res.AuditAttrTypes, map[string]attr.Value{
		"creator":            types.StringValue("gravitino"),
		"create_time":        types.StringValue("2023-12-08T06:41:25Z"),
		"last_modifier":      types.StringNull(),
		"last_modified_time": types.StringNull(),
	})
	plannedAudit, _ := objectPlan(ctx, auditAttr, priorAudit, types.ObjectUnknown(res.AuditAttrTypes), types.ObjectNull(res.AuditAttrTypes))
	if !plannedAudit.IsUnknown() {
		t.Fatalf("audit must stay unknown in the plan, got %v", plannedAudit)
	}

	// status is an enum of domains.yaml.
	statusAttr := s.Attributes["status"].(schema.StringAttribute)
	vResp := &validator.StringResponse{}
	for _, val := range statusAttr.Validators {
		val.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("archived"), Path: path.Root("status")}, vResp)
	}
	if !vResp.Diagnostics.HasError() {
		t.Fatal("status: expected an enum validator rejecting an unknown status")
	}

	// backing_tag is required by DomainCreateRequest, and its name as well.
	backingTagAttr := s.Attributes["backing_tag"].(schema.SingleNestedAttribute)
	if !backingTagAttr.Required {
		t.Fatal("backing_tag: DomainCreateRequest requires it, so it must be Required")
	}
	nameAttr := backingTagAttr.Attributes["name"].(schema.StringAttribute)
	if !nameAttr.Required {
		t.Fatal("backing_tag.name: must be Required")
	}
	createAttr := backingTagAttr.Attributes["create"].(schema.BoolAttribute)
	if createAttr.Default == nil {
		t.Fatal("backing_tag.create: expected a default of false")
	}
	plannedCreate, _ := boolPlan(ctx, createAttr, types.BoolValue(false), types.BoolUnknown())
	if plannedCreate.IsUnknown() || plannedCreate.ValueBool() {
		t.Fatalf("backing_tag.create: expected UseStateForUnknown to keep the prior false, got %v", plannedCreate)
	}
}

// nonNullRaw stands in for the raw state/plan/config values that the framework
// passes to plan modifiers; the modifiers only inspect IsNull() on them.
var nonNullRaw = tftypes.NewValue(tftypes.String, "state")

func stringPlan(ctx context.Context, attr schema.StringAttribute, state, plan types.String) (types.String, bool) {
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

func mapPlan(ctx context.Context, attr schema.MapAttribute, state, plan types.Map) (types.Map, bool) {
	req := planmodifier.MapRequest{
		State:       tfsdk.State{Raw: nonNullRaw},
		Plan:        tfsdk.Plan{Raw: nonNullRaw},
		Config:      tfsdk.Config{Raw: nonNullRaw},
		StateValue:  state,
		PlanValue:   plan,
		ConfigValue: types.MapNull(types.StringType),
	}
	resp := &planmodifier.MapResponse{PlanValue: plan}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyMap(ctx, req, resp)
	}
	return resp.PlanValue, resp.RequiresReplace
}

func boolPlan(ctx context.Context, attr schema.BoolAttribute, state, plan types.Bool) (types.Bool, bool) {
	req := planmodifier.BoolRequest{
		State:       tfsdk.State{Raw: nonNullRaw},
		Plan:        tfsdk.Plan{Raw: nonNullRaw},
		Config:      tfsdk.Config{Raw: nonNullRaw},
		StateValue:  state,
		PlanValue:   plan,
		ConfigValue: types.BoolNull(),
	}
	resp := &planmodifier.BoolResponse{PlanValue: plan}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyBool(ctx, req, resp)
	}
	return resp.PlanValue, resp.RequiresReplace
}

func objectPlan(ctx context.Context, attr schema.ObjectAttribute, state, plan, config types.Object) (types.Object, bool) {
	req := planmodifier.ObjectRequest{
		State:       tfsdk.State{Raw: nonNullRaw},
		Plan:        tfsdk.Plan{Raw: nonNullRaw},
		Config:      tfsdk.Config{Raw: nonNullRaw},
		StateValue:  state,
		PlanValue:   plan,
		ConfigValue: config,
	}
	resp := &planmodifier.ObjectResponse{PlanValue: plan}
	for _, m := range attr.PlanModifiers {
		m.PlanModifyObject(ctx, req, resp)
	}
	return resp.PlanValue, resp.RequiresReplace
}

// recordedRequest captures one request the resource sent.
type recordedRequest struct {
	Method string
	Path   string
	Body   map[string]any
}

// newServer starts an httptest server and returns the resource wired to it plus
// the requests it received. respond returns the HTTP status and body.
func newServer(t *testing.T, respond func(*http.Request) (int, string)) (*res.DomainResource, *[]recordedRequest) {
	t.Helper()

	recorded := make([]recordedRequest, 0, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		recorded = append(recorded, recordedRequest{Method: req.Method, Path: req.URL.Path, Body: body})

		status, response := respond(req)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(status)
		fmt.Fprint(w, response)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	r := res.New().(*res.DomainResource)
	r.SetClient(c)
	return r, &recorded
}

// ok answers every request with the given body and HTTP 200.
func ok(body string) func(*http.Request) (int, string) {
	return func(*http.Request) (int, string) { return http.StatusOK, body }
}

func assertRequests(t *testing.T, got []recordedRequest, method, requestPath string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("expected exactly one request, got %+v", got)
	}
	if got[0].Method != method || got[0].Path != requestPath {
		t.Fatalf("unexpected request %s %s, want %s %s", got[0].Method, got[0].Path, method, requestPath)
	}
}

// TestDomainResource_Create asserts the create body equals the `DomainCreateRequest`
// example of domains.yaml verbatim.
func TestDomainResource_Create(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(domainResponse))

	plan := res.DomainResourceModel{
		Metalake:   types.StringValue("my_test_metalake"),
		Name:       types.StringValue("Finance"),
		Comment:    types.StringNull(),
		Properties: types.MapNull(types.StringType),
		Status:     types.StringUnknown(),
		Parent:     types.StringNull(),
		BackingTag: backingTag("finance", false),
		Audit:      types.ObjectUnknown(res.AuditAttrTypes),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertRequests(t, *requests, http.MethodPost, "/api/metalakes/my_test_metalake/domains")
	assertJSONEqual(t, map[string]any{
		"name": "Finance",
		"backingTag": map[string]any{
			"name":   "finance",
			"create": false,
		},
	}, (*requests)[0].Body)

	var state res.DomainResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.ID.ValueString() != "my_test_metalake.Finance" {
		t.Fatalf("unexpected id: %s", state.ID.ValueString())
	}
	if state.Status.ValueString() != "draft" {
		t.Fatalf("unexpected status: %s", state.Status.ValueString())
	}
	if state.Status.IsUnknown() || state.Properties.IsUnknown() || state.Audit.IsNull() {
		t.Fatalf("computed attributes must be known after create: %v", state)
	}
	if state.Comment.IsUnknown() || !state.Comment.IsNull() {
		t.Fatalf("an omitted server comment must reach state as null, got %v", state.Comment)
	}
}

// TestDomainResource_CreateWithParentPropertiesAndNewTag covers the create-time
// fields that the minimal spec example omits.
func TestDomainResource_CreateWithParentPropertiesAndNewTag(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance_EU",
    "comment": "European finance",
    "properties": {"owner": "finance-team", "region": "eu"},
    "status": "draft",
    "parent": "Finance",
    "backingTag": {"name": "finance_eu"},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	plan := res.DomainResourceModel{
		Metalake: types.StringValue("my_test_metalake"),
		Name:     types.StringValue("Finance_EU"),
		Comment:  types.StringValue("European finance"),
		Properties: types.MapValueMust(types.StringType, map[string]attr.Value{
			"owner":  types.StringValue("finance-team"),
			"region": types.StringValue("eu"),
		}),
		Status:     types.StringValue("draft"),
		Parent:     types.StringValue("Finance"),
		BackingTag: backingTag("finance_eu", true),
		Audit:      types.ObjectUnknown(res.AuditAttrTypes),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertJSONEqual(t, map[string]any{
		"name":       "Finance_EU",
		"comment":    "European finance",
		"parent":     "Finance",
		"properties": map[string]any{"owner": "finance-team", "region": "eu"},
		"backingTag": map[string]any{"name": "finance_eu", "create": true},
	}, (*requests)[0].Body)

	var state res.DomainResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Parent.ValueString() != "Finance" {
		t.Fatalf("unexpected parent: %v", state.Parent)
	}
	if !state.BackingTag.Equal(backingTag("finance_eu", true)) {
		t.Fatalf("the planned backing tag must be kept when the response omits it, got %v", state.BackingTag)
	}
}

// TestDomainResource_CreatePublished covers status = "published" at create time:
// the domain is always created as a draft, so a PATCH publishes it afterwards.
func TestDomainResource_CreatePublished(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	published := `{
  "code": 0,
  "domain": {
    "name": "Finance",
    "properties": {},
    "status": "published",
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`
	r, requests := newServer(t, func(req *http.Request) (int, string) {
		if req.Method == http.MethodPatch {
			return http.StatusOK, published
		}
		return http.StatusOK, domainResponse
	})

	plan := baseModel()
	plan.Comment = types.StringNull()
	plan.Properties = types.MapNull(types.StringType)
	plan.Status = types.StringValue("published")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 2 {
		t.Fatalf("expected a create and a publish request, got %+v", *requests)
	}
	if (*requests)[0].Method != http.MethodPost {
		t.Fatalf("expected POST first, got %s", (*requests)[0].Method)
	}
	if (*requests)[1].Method != http.MethodPatch || (*requests)[1].Path != "/api/metalakes/my_test_metalake/domains/Finance" {
		t.Fatalf("unexpected publish request: %s %s", (*requests)[1].Method, (*requests)[1].Path)
	}
	assertJSONEqual(t, map[string]any{"status": "published"}, (*requests)[1].Body)

	var state res.DomainResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Status.ValueString() != "published" {
		t.Fatalf("expected the published status in state, got %v", state.Status)
	}
}

// TestDomainResource_RejectsOlderServer covers a 1.3.1 server: the version gate
// rejects the resource before any domain endpoint is called.
func TestDomainResource_RejectsOlderServer(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	domainCalls := 0
	r, _ := newServer(t, func(req *http.Request) (int, string) {
		if req.URL.Path == "/api/version" {
			return http.StatusOK, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`
		}
		domainCalls++
		return http.StatusOK, domainResponse
	})

	// provider.Configure detects the version once; the test replicates that.
	if err := r.Client.DetectServerVersion(ctx); err != nil {
		t.Fatalf("failed to detect the server version: %v", err)
	}

	plan := baseModel()
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version-gate diagnostic on a 1.3.1 server")
	}
	if domainCalls != 0 {
		t.Fatalf("expected no domain API call when the version gate rejects the plan, got %d", domainCalls)
	}
	if got := resp.Diagnostics[0].Detail(); !strings.Contains(got, "requires Gravitino >= 2.0.0") {
		t.Fatalf("unexpected diagnostic detail: %q", got)
	}
}

func TestDomainResource_ReadNotFoundRemovesState(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, func(*http.Request) (int, string) {
		return http.StatusNotFound, noSuchDomainError
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 must not produce an error, got: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected the resource to be removed from state on 404")
	}
}

// TestDomainResource_ReadRecordsDeletedBackingTag proves a read trusts the
// server: when the response carries no backingTag (the tag was deleted), state
// records an unbound domain instead of restoring the configured binding.
func TestDomainResource_ReadRecordsDeletedBackingTag(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !newState.BackingTag.IsNull() {
		t.Fatalf("a deleted backing tag must be recorded as null, got %v", newState.BackingTag)
	}
}

// TestDomainResource_UpdateComment asserts the updateComment payload defined by
// domains.yaml.
func TestDomainResource_UpdateComment(t *testing.T) {
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Updated comment",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.Comment = types.StringValue("Updated comment")

	update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPut, "/api/metalakes/my_test_metalake/domains/Finance")
	assertUpdatesEqual(t, []map[string]any{
		{"@type": "updateComment", "newComment": "Updated comment"},
	}, updatesOf(t, (*requests)[0].Body))
}

// TestDomainResource_UpdateProperties asserts setProperty/removeProperty updates.
func TestDomainResource_UpdateProperties(t *testing.T) {
	s := domainSchema(t)

	r, requests := newServer(t, ok(richDomainResponse))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")
	state.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"owner":  types.StringValue("finance-team"),
		"region": types.StringValue("eu"),
	})

	plan := baseModel()
	plan.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"owner": types.StringValue("finance-team"),
		"stage": types.StringValue("beta"),
	})

	update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPut, "/api/metalakes/my_test_metalake/domains/Finance")
	assertUpdatesEqual(t, []map[string]any{
		{"@type": "setProperty", "property": "stage", "value": "beta"},
		{"@type": "removeProperty", "property": "region"},
	}, updatesOf(t, (*requests)[0].Body))
}

// TestDomainResource_UpdateRename proves the rename targets the current name and
// that the resource ID follows the new one.
func TestDomainResource_UpdateRename(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance_2026",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "backingTag": {"name": "finance"},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.Name = types.StringValue("Finance_2026")

	resp := update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPut, "/api/metalakes/my_test_metalake/domains/Finance")
	assertUpdatesEqual(t, []map[string]any{
		{"@type": "rename", "newName": "Finance_2026"},
	}, updatesOf(t, (*requests)[0].Body))

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if newState.Name.ValueString() != "Finance_2026" {
		t.Fatalf("unexpected name after rename: %s", newState.Name.ValueString())
	}
	if newState.ID.ValueString() != "my_test_metalake.Finance_2026" {
		t.Fatalf("unexpected id after rename: %s", newState.ID.ValueString())
	}
}

// TestDomainResource_UpdateStatus asserts the PATCH body of setDomainStatus.
func TestDomainResource_UpdateStatus(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "published",
    "backingTag": {"name": "finance"},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.Status = types.StringValue("published")

	resp := update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPatch, "/api/metalakes/my_test_metalake/domains/Finance")
	assertJSONEqual(t, map[string]any{"status": "published"}, (*requests)[0].Body)

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if newState.Status.ValueString() != "published" {
		t.Fatalf("unexpected status: %v", newState.Status)
	}
}

// TestDomainResource_UpdateParentAttach asserts PUT .../parent.
func TestDomainResource_UpdateParentAttach(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "parent": "Business",
    "backingTag": {"name": "finance"},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.Parent = types.StringValue("Business")

	resp := update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPut, "/api/metalakes/my_test_metalake/domains/Finance/parent")
	assertJSONEqual(t, map[string]any{"parent": "Business"}, (*requests)[0].Body)

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if newState.Parent.ValueString() != "Business" {
		t.Fatalf("unexpected parent: %v", newState.Parent)
	}
}

// TestDomainResource_UpdateParentDetach asserts DELETE .../parent.
func TestDomainResource_UpdateParentDetach(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(richDomainResponse))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")
	state.Parent = types.StringValue("Business")

	plan := baseModel()
	plan.Parent = types.StringNull()

	resp := update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodDelete, "/api/metalakes/my_test_metalake/domains/Finance/parent")

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !newState.Parent.IsNull() {
		t.Fatalf("expected a detached domain, got parent %v", newState.Parent)
	}
}

// TestDomainResource_UpdateBackingTag asserts PUT .../backingTag.
func TestDomainResource_UpdateBackingTag(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "comment": "Finance domain",
    "properties": {"owner": "finance-team"},
    "status": "draft",
    "backingTag": {"name": "finance_v2"},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.BackingTag = backingTag("finance_v2", false)

	resp := update(t, s, r, plan, state)

	assertRequests(t, *requests, http.MethodPut, "/api/metalakes/my_test_metalake/domains/Finance/backingTag")
	assertJSONEqual(t, map[string]any{"backingTag": map[string]any{"name": "finance_v2"}}, (*requests)[0].Body)

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !newState.BackingTag.Equal(backingTag("finance_v2", false)) {
		t.Fatalf("unexpected backing tag: %v", newState.BackingTag)
	}
}

// TestDomainResource_UpdateRenameThenEverything proves the order of the requests:
// the rename targets the old name and every later request the new one.
func TestDomainResource_UpdateRenameThenEverything(t *testing.T) {
	s := domainSchema(t)

	r, requests := newServer(t, func(req *http.Request) (int, string) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/parent"):
			return http.StatusOK, richDomainResponse
		case strings.HasSuffix(req.URL.Path, "/backingTag"):
			return http.StatusOK, richDomainResponse
		default:
			return http.StatusOK, strings.Replace(richDomainResponse, `"name": "Finance"`, `"name": "Finance_2026"`, 1)
		}
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	plan := baseModel()
	plan.Name = types.StringValue("Finance_2026")
	plan.Status = types.StringValue("published")
	plan.Parent = types.StringValue("Business")
	plan.BackingTag = backingTag("finance_v2", false)

	update(t, s, r, plan, state)

	want := []recordedRequest{
		{Method: http.MethodPut, Path: "/api/metalakes/my_test_metalake/domains/Finance"},
		{Method: http.MethodPut, Path: "/api/metalakes/my_test_metalake/domains/Finance_2026/parent"},
		{Method: http.MethodPatch, Path: "/api/metalakes/my_test_metalake/domains/Finance_2026"},
		{Method: http.MethodPut, Path: "/api/metalakes/my_test_metalake/domains/Finance_2026/backingTag"},
	}
	if len(*requests) != len(want) {
		t.Fatalf("expected %d requests, got %+v", len(want), *requests)
	}
	for i := range want {
		if (*requests)[i].Method != want[i].Method || (*requests)[i].Path != want[i].Path {
			t.Fatalf("request %d = %s %s, want %s %s", i, (*requests)[i].Method, (*requests)[i].Path, want[i].Method, want[i].Path)
		}
	}
}

// TestDomainResource_UpdateNothingChangedIdempotent covers the "nothing changed"
// branch: no request is sent and no computed value stays unknown.
func TestDomainResource_UpdateNothingChangedIdempotent(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(richDomainResponse))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")
	state.Audit = types.ObjectValueMust(res.AuditAttrTypes, map[string]attr.Value{
		"creator":            types.StringValue("user"),
		"create_time":        types.StringValue("2026-10-01T00:00:00Z"),
		"last_modifier":      types.StringNull(),
		"last_modified_time": types.StringNull(),
	})

	plan := baseModel()
	plan.Comment = types.StringUnknown()
	plan.Properties = types.MapUnknown(types.StringType)
	plan.Status = types.StringUnknown()
	plan.Parent = types.StringUnknown()
	plan.Audit = types.ObjectUnknown(res.AuditAttrTypes)

	resp := update(t, s, r, plan, state)

	if len(*requests) != 0 {
		t.Fatalf("no request may be sent when nothing changed, got %+v", *requests)
	}

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	for name, value := range map[string]attr.Value{
		"comment":    newState.Comment,
		"properties": newState.Properties,
		"status":     newState.Status,
		"parent":     newState.Parent,
		"audit":      newState.Audit,
	} {
		if value.IsUnknown() {
			t.Fatalf("%s must be known after an update that sent nothing", name)
		}
	}
	if newState.Comment.ValueString() != "Finance domain" {
		t.Fatalf("expected the state comment to be kept, got %v", newState.Comment)
	}
	if newState.ID.ValueString() != "my_test_metalake.Finance" {
		t.Fatalf("unexpected id: %s", newState.ID.ValueString())
	}
}

func TestDomainResource_Delete(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, ok(`{"code": 0, "dropped": true}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertRequests(t, *requests, http.MethodDelete, "/api/metalakes/my_test_metalake/domains/Finance")
}

// TestDomainResource_DeletePublishedUnpublishes proves a published domain is
// unpublished before it is deleted, because the API deletes drafts only.
func TestDomainResource_DeletePublishedUnpublishes(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, func(req *http.Request) (int, string) {
		if req.Method == http.MethodPatch {
			return http.StatusOK, domainResponse
		}
		return http.StatusOK, `{"code": 0, "dropped": true}`
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")
	state.Status = types.StringValue("published")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(*requests) != 2 {
		t.Fatalf("expected an unpublish and a delete request, got %+v", *requests)
	}
	if (*requests)[0].Method != http.MethodPatch {
		t.Fatalf("expected PATCH first, got %s", (*requests)[0].Method)
	}
	assertJSONEqual(t, map[string]any{"status": "draft"}, (*requests)[0].Body)
	if (*requests)[1].Method != http.MethodDelete {
		t.Fatalf("expected DELETE second, got %s", (*requests)[1].Method)
	}
}

func TestDomainResource_DeleteNotFoundIsSuccess(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, func(*http.Request) (int, string) {
		return http.StatusNotFound, noSuchDomainError
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("deleting an already deleted domain must succeed, got: %v", resp.Diagnostics)
	}
}

// TestDomainResource_DeleteAlreadyAbsent covers dropped=false, which the API
// returns for a domain that is already gone or hidden from the caller.
func TestDomainResource_DeleteAlreadyAbsent(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, ok(`{"code": 0, "dropped": false}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("dropped=false must not be an error, got: %v", resp.Diagnostics)
	}
}

func TestDomainResource_ImportState(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)
	r := res.New().(resource.ResourceWithImportState)

	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseModel())}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "my_metalake.my_domain"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state res.DomainResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Metalake.ValueString() != "my_metalake" || state.Name.ValueString() != "my_domain" {
		t.Fatalf("unexpected import result: metalake=%s name=%s", state.Metalake.ValueString(), state.Name.ValueString())
	}
	if state.ID.ValueString() != "my_metalake.my_domain" {
		t.Fatalf("unexpected id: %s", state.ID.ValueString())
	}
}

func TestDomainResource_ImportState_Invalid(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)
	r := res.New().(resource.ResourceWithImportState)

	for _, id := range []string{"no_dot_here", "trailing.", ".leading", ""} {
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, baseModel())}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("expected an error for invalid import ID %q", id)
		}
	}
}

// TestDomainResource_IdPlanModifier asserts the id is guarded by
// models.CompoundID("metalake", "name"), which marks it unknown on a rename.
func TestDomainResource_IdPlanModifier(t *testing.T) {
	s := domainSchema(t)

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

// update runs the resource's Update with the given plan and state and fails on
// diagnostics.
func update(t *testing.T, s schema.Schema, r *res.DomainResource, plan, state res.DomainResourceModel) *resource.UpdateResponse {
	t.Helper()

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, context.Background(), s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, context.Background(), s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	return resp
}

// updatesOf extracts the `updates` array of a DomainUpdatesRequest.
func updatesOf(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw, ok := body["updates"].([]any)
	if !ok {
		t.Fatalf("expected an updates array, got %v", body)
	}
	updates := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		update, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("unexpected update entry %v", item)
		}
		updates = append(updates, update)
	}
	return updates
}

func assertJSONEqual(t *testing.T, want, got map[string]any) {
	resourcetest.AssertJSONEqual(t, want, got)
}

func assertUpdatesEqual(t *testing.T, want, got []map[string]any) {
	t.Helper()
	canon := func(updates []map[string]any) map[string]bool {
		out := make(map[string]bool, len(updates))
		for _, u := range updates {
			b, _ := json.Marshal(u)
			out[string(b)] = true
		}
		return out
	}
	wantCanon, gotCanon := canon(want), canon(got)
	if len(wantCanon) != len(gotCanon) {
		t.Fatalf("unexpected update payload:\n want %v\n  got %v", want, got)
	}
	for payload := range wantCanon {
		if !gotCanon[payload] {
			t.Fatalf("missing update %s in %v", payload, got)
		}
	}
}

// TestDomainResource_Accepts200Server proves the gate accepts a server that
// reports 2.0.0, the release that introduced domains.
func TestDomainResource_Accepts200Server(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	domainCalls := 0
	r, _ := newServer(t, func(req *http.Request) (int, string) {
		if req.URL.Path == "/api/version" {
			return http.StatusOK, `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`
		}
		domainCalls++
		return http.StatusOK, richDomainResponse
	})

	if err := r.Client.DetectServerVersion(ctx); err != nil {
		t.Fatalf("failed to detect the server version: %v", err)
	}

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	readResp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", readResp.Diagnostics)
	}
	if domainCalls != 1 {
		t.Fatalf("expected one domain read on a 2.0.0 server, got %d", domainCalls)
	}
}

// TestDomainResource_CreateError covers an API failure on create: the server's
// message must reach the diagnostic through client.NewResourceError.
func TestDomainResource_CreateError(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, func(*http.Request) (int, string) {
		return http.StatusConflict, `{"code": 1005, "type": "DomainAlreadyExistsException", "message": "domain already exists"}`
	})

	plan := baseModel()
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a failing create")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "creating domain") {
		t.Fatalf("unexpected diagnostic summary: %q", got)
	}
}

// TestDomainResource_CreatePublishError covers a failing publish after a
// successful create.
func TestDomainResource_CreatePublishError(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, func(req *http.Request) (int, string) {
		if req.Method == http.MethodPatch {
			return http.StatusBadRequest, `{"code": 1001, "type": "IllegalArgumentException", "message": "parent is not published"}`
		}
		return http.StatusOK, domainResponse
	})

	plan := baseModel()
	plan.Status = types.StringValue("published")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a failing publish")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "publishing domain") {
		t.Fatalf("unexpected diagnostic summary: %q", got)
	}
}

// TestDomainResource_ReadError covers a non-404 read failure: the resource must
// stay in state and report the server error.
func TestDomainResource_ReadError(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, func(*http.Request) (int, string) {
		return http.StatusForbidden, `{"code": 1002, "type": "ForbiddenException", "message": "missing MANAGE_DOMAIN"}`
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a forbidden read")
	}
	if resp.State.Raw.IsNull() {
		t.Fatal("a forbidden read must not remove the resource from state")
	}
}

// TestDomainResource_DeleteUnpublishError covers a failing unpublish: the delete
// must not proceed and must report why.
func TestDomainResource_DeleteUnpublishError(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, requests := newServer(t, func(*http.Request) (int, string) {
		return http.StatusBadRequest, `{"code": 1001, "type": "IllegalArgumentException", "message": "published subdomains exist"}`
	})

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")
	state.Status = types.StringValue("published")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a failing unpublish")
	}
	if len(*requests) != 1 {
		t.Fatalf("the delete must not run after a failed unpublish, got %+v", *requests)
	}
}

// TestDomainResource_ReadWithoutStatus proves a response that omits the status
// never leaves the computed value unknown.
func TestDomainResource_ReadWithoutStatus(t *testing.T) {
	ctx := context.Background()
	s := domainSchema(t)

	r, _ := newServer(t, ok(`{
  "code": 0,
  "domain": {
    "name": "Finance",
    "properties": {},
    "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"}
  }
}`))

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.Finance")

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var newState res.DomainResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if newState.Status.IsUnknown() {
		t.Fatal("status must be known even when the response omits it")
	}
	if newState.Status.ValueString() != "draft" {
		t.Fatalf("expected the prior status to be kept, got %v", newState.Status)
	}
}
