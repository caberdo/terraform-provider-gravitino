package tag_test

import (
	"context"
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
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/tag"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The Gravitino 2.0.0 spec defines no `examples:` entry for the tag-policy
// endpoints, so the payloads below are built literally from the response
// schemas: PolicyTagAssociationResponse (tags.yaml) and
// PolicyForTagAssociationListResponse (tags.yaml), whose policy is the
// PolicyListResponse example of policies.yaml.
const (
	tagPolicyBasePath = "/api/metalakes/test_metalake/tags/PII/policies"

	// PolicyTagAssociationResponse, ALL_VALUES.
	specPolicyTagAllValues = `{
  "code": 0,
  "policy": "masking",
  "tag": "PII",
  "selector": {"type": "ALL_VALUES"}
}`

	// PolicyTagAssociationResponse, TAG_VALUE.
	specPolicyTagTagValue = `{
  "code": 0,
  "policy": "masking",
  "tag": "PII",
  "selector": {"type": "TAG_VALUE", "value": "finance"}
}`

	// PolicyForTagAssociationListResponse, with the policy object of
	// policies.yaml#/components/examples/PolicyListResponse.
	specPolicyForTagList = `{
  "code": 0,
  "associations": [
    {
      "policy": {
        "name": "masking",
        "comment": "This is a test policy",
        "policyType": "custom",
        "enabled": false,
        "content": {
          "customRules": {"rule1": 123},
          "supportedObjectTypes": ["CATALOG", "TABLE"],
          "properties": {"key1": "value1"}
        },
        "audit": {"creator": "anonymous", "createTime": "2025-08-04T10:29:23.463Z"}
      },
      "selector": {"type": "TAG_VALUE", "value": "finance"}
    }
  ]
}`
)

// newTagPolicyAssociationAtVersion builds the resource against a mock whose
// client already detected version, the way provider.Configure leaves it. An
// empty version means "no version endpoint": the client then reports an unknown
// version, which every permissive gate treats as current.
func newTagPolicyAssociationAtVersion(t *testing.T, version string, handler http.HandlerFunc) (*res.TagPolicyAssociationResource, *associationRecorder) {
	t.Helper()
	rec := &associationRecorder{}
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
	r := res.NewPolicyAssociation()
	r.(*res.TagPolicyAssociationResource).SetClient(c)
	return r.(*res.TagPolicyAssociationResource), rec
}

func tagPolicySchema(t *testing.T) schema.Schema {
	t.Helper()
	r := res.NewPolicyAssociation()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func tagPolicyModel(selectorType, value string) res.TagPolicyAssociationResourceModel {
	model := res.TagPolicyAssociationResourceModel{
		ID:            types.StringUnknown(),
		Metalake:      types.StringValue("test_metalake"),
		Tag:           types.StringValue("PII"),
		Policy:        types.StringValue("masking"),
		SelectorType:  types.StringValue(selectorType),
		SelectorValue: types.StringNull(),
	}
	if value != "" {
		model.SelectorValue = types.StringValue(value)
	}
	return model
}

func tagPolicyValue(t *testing.T, s schema.Schema, model res.TagPolicyAssociationResourceModel) tftypes.Value {
	t.Helper()
	return resourcetest.TFValue(t, context.Background(), s, model)
}

// byPath returns the single recorded request with the given method and path,
// ignoring the version probe the client sends when it detects the version.
func (rec *associationRecorder) byPath(t *testing.T, method, path string) associationRequest {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var found []associationRequest
	for _, request := range rec.requests {
		if request.Method == method && request.Path == path {
			found = append(found, request)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected exactly one %s %s request, got %d (%v)", method, path, len(found), rec.requests)
	}
	return found[0]
}

func TestTagPolicyAssociationResource_Metadata(t *testing.T) {
	r := res.NewPolicyAssociation()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_tag_policy_association" {
		t.Fatalf("type name = %q, want gravitino_tag_policy_association", resp.TypeName)
	}
}

func TestTagPolicyAssociationResource_Schema(t *testing.T) {
	s := tagPolicySchema(t)
	for _, name := range []string{"id", "metalake", "tag", "policy", "selector_type", "selector_value"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}

	for _, name := range []string{"metalake", "tag", "policy", "selector_type"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s must be a string attribute", name)
		}
		if !attr.Required {
			t.Errorf("%s must be required", name)
		}
		if len(attr.PlanModifiers) == 0 {
			t.Errorf("%s must carry RequiresReplace", name)
		}
		if !strings.Contains(attr.Description, "Requires Gravitino >= 2.0.0") {
			t.Errorf("%s description must carry the version restriction", name)
		}
	}

	selectorType := s.Attributes["selector_type"].(schema.StringAttribute)
	if len(selectorType.Validators) != 1 {
		t.Errorf("selector_type must carry the OneOf validator, got %d validators", len(selectorType.Validators))
	}

	selectorValue, ok := s.Attributes["selector_value"].(schema.StringAttribute)
	if !ok {
		t.Fatal("selector_value must be a string attribute")
	}
	if !selectorValue.Optional {
		t.Error("selector_value must be optional")
	}
	if len(selectorValue.Validators) != 2 {
		t.Errorf("selector_value must carry the length validators, got %d", len(selectorValue.Validators))
	}
	if len(selectorValue.PlanModifiers) != 1 {
		t.Errorf("selector_value must carry RequiresReplace, got %d plan modifiers", len(selectorValue.PlanModifiers))
	}

	id, ok := s.Attributes["id"].(schema.StringAttribute)
	if !ok || len(id.PlanModifiers) != 1 {
		t.Fatalf("id must carry exactly one plan modifier, got %#v", s.Attributes["id"])
	}
	modifier, ok := id.PlanModifiers[0].(models.CompoundIDPlanModifier)
	if !ok {
		t.Fatalf("id plan modifier = %T, want models.CompoundIDPlanModifier", id.PlanModifiers[0])
	}
	want := []string{"metalake", "tag", "policy", "selector_type", "selector_value"}
	if strings.Join(modifier.Components, ",") != strings.Join(want, ",") {
		t.Errorf("id components = %v, want %v", modifier.Components, want)
	}

	modeltest.AssertSchemaMatches(t, res.TagPolicyAssociationResourceModel{}, s.Attributes, s.Blocks)
}

func TestTagPolicyAssociationResource_Create_AllValues(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.URL.Path == tagPolicyBasePath+"/masking" {
			io.WriteString(w, specPolicyTagAllValues)
			return
		}
		http.NotFound(w, req)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	plan := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	resourcetest.AssertJSONEqualUnordered(t, `{"selector":{"type":"ALL_VALUES"}}`, mustJSON(t, sent.Body))

	var got res.TagPolicyAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "test_metalake.PII.masking.ALL_VALUES" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
	if !got.SelectorValue.IsNull() {
		t.Errorf("selector_value = %v, want null for ALL_VALUES", got.SelectorValue)
	}
}

func TestTagPolicyAssociationResource_Create_TagValue(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			io.WriteString(w, specPolicyTagTagValue)
			return
		}
		http.NotFound(w, req)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	plan := tagPolicyModel(models.SelectorTypeTagValue, "finance")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	sent := rec.only(t, http.MethodPost)
	resourcetest.AssertJSONEqualUnordered(t, `{"selector":{"type":"TAG_VALUE","value":"finance"}}`, mustJSON(t, sent.Body))

	var got res.TagPolicyAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "test_metalake.PII.masking.TAG_VALUE.finance" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
	if got.SelectorValue.ValueString() != "finance" {
		t.Errorf("selector_value = %q, want finance", got.SelectorValue.ValueString())
	}
}

// A repeated apply hits Gravitino's 409. When the server reports the same
// selector, the association is already in the desired state and create succeeds.
func TestTagPolicyAssociationResource_Create_ConflictWithSameSelectorIsIdempotent(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost:
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"code":1011,"type":"PolicyAlreadyAssociatedException","message":"Policy masking is already associated with tag PII","stack":["..."]}`)
		case req.Method == http.MethodGet && req.URL.Path == tagPolicyBasePath:
			io.WriteString(w, specPolicyForTagList)
		default:
			http.NotFound(w, req)
		}
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	plan := tagPolicyModel(models.SelectorTypeTagValue, "finance")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a 409 for the same selector must be treated as success: %v", resp.Diagnostics)
	}

	var got res.TagPolicyAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ID.ValueString() != "test_metalake.PII.masking.TAG_VALUE.finance" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
	if got.SelectorValue.ValueString() != "finance" {
		t.Errorf("selector_value = %q, want finance", got.SelectorValue.ValueString())
	}
	// The conflict resolution must not repeat the POST.
	if n := rec.count(http.MethodPost); n != 1 {
		t.Errorf("expected exactly one POST, got %d", n)
	}
}

// A 409 whose existing selector differs from the configuration is a real
// conflict: accepting it would leave state claiming a selector the server does
// not apply.
func TestTagPolicyAssociationResource_Create_ConflictWithOtherSelectorFails(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost:
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"code":1011,"type":"PolicyAlreadyAssociatedException","message":"already associated","stack":["..."]}`)
		case req.Method == http.MethodGet && req.URL.Path == tagPolicyBasePath:
			io.WriteString(w, specPolicyForTagList)
		default:
			http.NotFound(w, req)
		}
	})

	s := tagPolicySchema(t)
	plan := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(context.Background(), resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when the existing selector differs")
	}
	if !diagnosticContains(resp.Diagnostics, "TAG_VALUE") {
		t.Errorf("diagnostics = %v, want the existing selector named", resp.Diagnostics)
	}
}

func TestTagPolicyAssociationResource_Create_Rejects131Server(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "1.3.1", func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	})

	s := tagPolicySchema(t)
	plan := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(context.Background(), resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic on a 1.3.1 server")
	}
	if n := rec.count(http.MethodPost); n != 0 {
		t.Errorf("the association endpoint must not be called, got %d POSTs", n)
	}
	if !diagnosticContains(resp.Diagnostics, "requires Gravitino >= 2.0.0") {
		t.Errorf("diagnostics = %v, want the required version named", resp.Diagnostics)
	}
}

func TestTagPolicyAssociationResource_Create_ServerError(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"code":1100,"type":"InternalServerError","message":"boom","stack":["..."]}`)
	})

	s := tagPolicySchema(t)
	plan := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(context.Background(), resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a server-error diagnostic")
	}
	if !diagnosticContains(resp.Diagnostics, "Failed associating policy with tag") {
		t.Errorf("diagnostics = %v, want the operation named", resp.Diagnostics)
	}
}

func TestTagPolicyAssociationResource_Read_ReportsSelector(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && req.URL.Path == tagPolicyBasePath {
			io.WriteString(w, specPolicyForTagList)
			return
		}
		http.NotFound(w, req)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	state := tagPolicyModel(models.SelectorTypeAllValues, "")
	raw := tagPolicyValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	get := rec.byPath(t, http.MethodGet, tagPolicyBasePath)
	if get.RawQuery != "details=true" {
		t.Errorf("query = %q, want details=true so the selector is reported", get.RawQuery)
	}

	var got res.TagPolicyAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.SelectorType.ValueString() != "TAG_VALUE" {
		t.Errorf("selector_type = %q, want the server's TAG_VALUE", got.SelectorType.ValueString())
	}
	if got.SelectorValue.ValueString() != "finance" {
		t.Errorf("selector_value = %q, want finance", got.SelectorValue.ValueString())
	}
	if got.ID.ValueString() != "test_metalake.PII.masking.TAG_VALUE.finance" {
		t.Errorf("id = %q", got.ID.ValueString())
	}
}

// A server that ignores details=true answers with names only. The selector is
// then unknown, so Read keeps the one recorded in state instead of clearing it.
func TestTagPolicyAssociationResource_Read_KeepsSelectorOnNameList(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, `{"code":0,"names":["masking"]}`)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	state := tagPolicyModel(models.SelectorTypeTagValue, "finance")
	raw := tagPolicyValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got res.TagPolicyAssociationResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.SelectorType.ValueString() != "TAG_VALUE" || got.SelectorValue.ValueString() != "finance" {
		t.Errorf("selector = %s/%s, want the state TAG_VALUE/finance", got.SelectorType.ValueString(), got.SelectorValue.ValueString())
	}
}

func TestTagPolicyAssociationResource_Read_MissingAssociationRemovesState(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		io.WriteString(w, `{"code":0,"associations":[]}`)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	state := tagPolicyModel(models.SelectorTypeAllValues, "")
	raw := tagPolicyValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a missing association must not error: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("a missing association must remove the resource from state")
	}
}

func TestTagPolicyAssociationResource_Read_NotFoundRemovesState(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"code":1003,"type":"NoSuchTagException","message":"Tag PII does not exist","stack":["..."]}`)
	})

	s := tagPolicySchema(t)
	ctx := context.Background()
	state := tagPolicyModel(models.SelectorTypeAllValues, "")
	raw := tagPolicyValue(t, s, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 read must not error: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("404 read must remove the resource from state")
	}
}

func TestTagPolicyAssociationResource_Delete(t *testing.T) {
	r, rec := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodDelete && req.URL.Path == tagPolicyBasePath+"/masking" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, req)
	})

	s := tagPolicySchema(t)
	state := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(context.Background(), resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagPolicyValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
	}
	rec.only(t, http.MethodDelete)
}

func TestTagPolicyAssociationResource_Delete_NotFoundIsSuccess(t *testing.T) {
	r, _ := newTagPolicyAssociationAtVersion(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"code":1003,"type":"NoSuchTagException","message":"gone","stack":["..."]}`)
	})

	s := tagPolicySchema(t)
	state := tagPolicyModel(models.SelectorTypeAllValues, "")

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(context.Background(), resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tagPolicyValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("404 delete must be treated as success: %v", resp.Diagnostics)
	}
}

// Update is unreachable because every attribute forces a replacement; if it is
// ever reached it must fail loudly instead of silently dropping the edit.
func TestTagPolicyAssociationResource_UpdateReportsNotSupported(t *testing.T) {
	r := res.NewPolicyAssociation()
	s := tagPolicySchema(t)
	state := tagPolicyModel(models.SelectorTypeAllValues, "")
	plan := tagPolicyModel(models.SelectorTypeTagValue, "finance")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tagPolicyValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tagPolicyValue(t, s, state)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an explicit diagnostic for an in-place update")
	}
	if !diagnosticContains(resp.Diagnostics, "cannot be updated in place") {
		t.Errorf("diagnostics = %v, want the no-update contract named", resp.Diagnostics)
	}
}

func TestTagPolicyAssociationResource_ValidateConfig(t *testing.T) {
	tests := []struct {
		name         string
		selectorType string
		value        string
		wantError    bool
		wantDetail   string
	}{
		{name: "ALL_VALUES without value", selectorType: models.SelectorTypeAllValues, value: ""},
		{name: "TAG_VALUE with value", selectorType: models.SelectorTypeTagValue, value: "finance"},
		{
			name:         "TAG_VALUE without value",
			selectorType: models.SelectorTypeTagValue, value: "",
			wantError: true, wantDetail: "selector_value is required",
		},
		{
			name:         "ALL_VALUES with value",
			selectorType: models.SelectorTypeAllValues, value: "finance",
			wantError: true, wantDetail: "must be omitted",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := res.NewPolicyAssociation().(resource.ResourceWithValidateConfig)
			s := tagPolicySchema(t)
			config := tagPolicyModel(tt.selectorType, tt.value)

			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: s, Raw: tagPolicyValue(t, s, config)},
			}, resp)

			if resp.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("diagnostics = %v, want error %t", resp.Diagnostics, tt.wantError)
			}
			if tt.wantError && !diagnosticContains(resp.Diagnostics, tt.wantDetail) {
				t.Errorf("diagnostics = %v, want %q", resp.Diagnostics, tt.wantDetail)
			}
		})
	}
}

func TestTagPolicyAssociationResource_ImportState(t *testing.T) {
	for _, tc := range []struct {
		id            string
		selectorType  string
		selectorValue string
	}{
		{id: "my_metalake.PII.masking.ALL_VALUES", selectorType: "ALL_VALUES"},
		{id: "my_metalake.PII.masking.TAG_VALUE.finance", selectorType: "TAG_VALUE", selectorValue: "finance"},
		{id: "my_metalake.PII.masking.TAG_VALUE.eu.finance", selectorType: "TAG_VALUE", selectorValue: "eu.finance"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			r := res.NewPolicyAssociation().(resource.ResourceWithImportState)
			s := tagPolicySchema(t)
			nullModel := res.TagPolicyAssociationResourceModel{
				ID:            types.StringNull(),
				Metalake:      types.StringNull(),
				Tag:           types.StringNull(),
				Policy:        types.StringNull(),
				SelectorType:  types.StringNull(),
				SelectorValue: types.StringNull(),
			}

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagPolicyValue(t, s, nullModel)}}
			r.ImportState(context.Background(), resource.ImportStateRequest{ID: tc.id}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("import diagnostics: %v", resp.Diagnostics)
			}

			var got res.TagPolicyAssociationResourceModel
			if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
				t.Fatalf("read state: %v", diags)
			}
			if got.Metalake.ValueString() != "my_metalake" || got.Tag.ValueString() != "PII" || got.Policy.ValueString() != "masking" {
				t.Errorf("metalake/tag/policy = %q/%q/%q", got.Metalake.ValueString(), got.Tag.ValueString(), got.Policy.ValueString())
			}
			if got.SelectorType.ValueString() != tc.selectorType {
				t.Errorf("selector_type = %q, want %q", got.SelectorType.ValueString(), tc.selectorType)
			}
			if tc.selectorValue == "" {
				if !got.SelectorValue.IsNull() {
					t.Errorf("selector_value = %v, want null", got.SelectorValue)
				}
			} else if got.SelectorValue.ValueString() != tc.selectorValue {
				t.Errorf("selector_value = %q, want %q", got.SelectorValue.ValueString(), tc.selectorValue)
			}
			if got.ID.ValueString() != tc.id {
				t.Errorf("id = %q, want %q", got.ID.ValueString(), tc.id)
			}
		})
	}
}

func TestTagPolicyAssociationResource_ImportState_Invalid(t *testing.T) {
	for _, id := range []string{
		"no_dots",
		"my_metalake.PII.masking",
		"my_metalake.PII.masking.TAG_VALUE",
		"my_metalake.PII.masking.ALL_VALUES.finance",
		"my_metalake..masking.ALL_VALUES",
		"my_metalake.PII.masking.tag_value.finance",
	} {
		t.Run(id, func(t *testing.T) {
			r := res.NewPolicyAssociation().(resource.ResourceWithImportState)
			s := tagPolicySchema(t)
			nullModel := res.TagPolicyAssociationResourceModel{
				ID:            types.StringNull(),
				Metalake:      types.StringNull(),
				Tag:           types.StringNull(),
				Policy:        types.StringNull(),
				SelectorType:  types.StringNull(),
				SelectorValue: types.StringNull(),
			}

			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tagPolicyValue(t, s, nullModel)}}
			r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for invalid import ID %q", id)
			}
		})
	}
}
