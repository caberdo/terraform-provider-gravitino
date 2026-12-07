package tag_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/tag"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The 2.0.0 spec has no `examples:` entry for this endpoint, so the payload is
// built from tags.yaml#/components/responses/PolicyForTagAssociationListResponse
// with the policy object of policies.yaml#/components/examples/PolicyListResponse.
const specTagPoliciesList = `{
  "code": 0,
  "associations": [
    {
      "policy": {
        "name": "masking",
        "comment": "This is a test policy",
        "policyType": "custom",
        "enabled": false,
        "content": {"customRules": {"rule1": 123}, "supportedObjectTypes": ["TABLE"]},
        "audit": {"creator": "anonymous", "createTime": "2025-08-04T10:29:23.463Z"}
      },
      "selector": {"type": "TAG_VALUE", "value": "finance"}
    },
    {
      "policy": {"name": "retention", "policyType": "custom", "enabled": true},
      "selector": {"type": "ALL_VALUES"}
    }
  ]
}`

func newTagPoliciesDataSource(t *testing.T, version string, handler http.HandlerFunc) datasource.DataSource {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" && version != "" {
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

	d := ds.NewTagPoliciesDataSource()
	configureTagDataSource(t, d, c)
	return d
}

func tagPoliciesConfig(t *testing.T, s schema.Schema) ds.TagPoliciesDataSourceModel {
	t.Helper()
	policies, ok := s.Attributes["policies"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("policies is %T, want a ListNestedAttribute", s.Attributes["policies"])
	}
	itemType, ok := policies.NestedObject.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("policy items are %T, want an ObjectType", policies.NestedObject.Type())
	}
	return ds.TagPoliciesDataSourceModel{
		Metalake: types.StringValue("test_metalake"),
		Tag:      types.StringValue("PII"),
		Policies: types.ListNull(itemType),
	}
}

func TestTagPoliciesDataSource_Metadata(t *testing.T) {
	d := ds.NewTagPoliciesDataSource()
	resp := &datasource.MetadataResponse{}
	d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_tag_policies" {
		t.Fatalf("type name = %q, want gravitino_tag_policies", resp.TypeName)
	}
}

func TestTagPoliciesDataSource_Schema(t *testing.T) {
	s := tagDataSourceSchema(t, ds.NewTagPoliciesDataSource())
	for _, name := range []string{"metalake", "tag", "policies"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}
	if !strings.Contains(s.Description, "Requires Gravitino >= 2.0.0") {
		t.Error("the data source description must carry the version restriction")
	}

	policies, ok := s.Attributes["policies"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("policies is %T, want a ListNestedAttribute", s.Attributes["policies"])
	}
	for _, name := range []string{"policy", "selector_type", "selector_value"} {
		if _, ok := policies.NestedObject.Attributes[name]; !ok {
			t.Errorf("missing policies entry attribute %q", name)
		}
	}
}

func TestTagPoliciesDataSource_Read(t *testing.T) {
	var gotQuery string
	d := newTagPoliciesDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/metalakes/test_metalake/tags/PII/policies" {
			http.NotFound(w, req)
			return
		}
		gotQuery = req.URL.RawQuery
		fmt.Fprint(w, specTagPoliciesList)
	})

	s := tagDataSourceSchema(t, d)
	ctx := context.Background()
	config := tagPoliciesConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if gotQuery != "details=true" {
		t.Errorf("query = %q, want details=true so the selectors are reported", gotQuery)
	}

	var got ds.TagPoliciesDataSourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	elements := got.Policies.Elements()
	if len(elements) != 2 {
		t.Fatalf("policies = %v, want two associations", got.Policies)
	}

	first := elements[0].(types.Object).Attributes()
	if name := first["policy"].(types.String).ValueString(); name != "masking" {
		t.Errorf("policy = %q, want masking", name)
	}
	if selectorType := first["selector_type"].(types.String).ValueString(); selectorType != "TAG_VALUE" {
		t.Errorf("selector_type = %q, want TAG_VALUE", selectorType)
	}
	if value := first["selector_value"].(types.String).ValueString(); value != "finance" {
		t.Errorf("selector_value = %q, want finance", value)
	}

	second := elements[1].(types.Object).Attributes()
	if selectorType := second["selector_type"].(types.String).ValueString(); selectorType != "ALL_VALUES" {
		t.Errorf("second selector_type = %q, want ALL_VALUES", selectorType)
	}
	if value := second["selector_value"].(types.String); !value.IsNull() {
		t.Errorf("second selector_value = %v, want null", value)
	}
}

// A server that ignores details=true reports names only; the data source still
// lists them and leaves the unknown selector null.
func TestTagPoliciesDataSource_Read_NameList(t *testing.T) {
	d := newTagPoliciesDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, `{"code":0,"names":["masking"]}`)
	})

	s := tagDataSourceSchema(t, d)
	ctx := context.Background()
	config := tagPoliciesConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}

	var got ds.TagPoliciesDataSourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	elements := got.Policies.Elements()
	if len(elements) != 1 {
		t.Fatalf("policies = %v, want one entry", got.Policies)
	}
	attrs := elements[0].(types.Object).Attributes()
	if name := attrs["policy"].(types.String).ValueString(); name != "masking" {
		t.Errorf("policy = %q", name)
	}
	if selector := attrs["selector_type"].(types.String); !selector.IsNull() {
		t.Errorf("selector_type = %v, want null when the server reports no selector", selector)
	}
}

func TestTagPoliciesDataSource_Read_NotFound(t *testing.T) {
	d := newTagPoliciesDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, dsSpecNoSuchTagException)
	})

	s := tagDataSourceSchema(t, d)
	ctx := context.Background()
	config := tagPoliciesConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Tag not found") {
		t.Errorf("summary = %q, want the tag named", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestTagPoliciesDataSource_Read_Rejects131Server(t *testing.T) {
	listCalls := 0
	d := newTagPoliciesDataSource(t, "1.3.1", func(w http.ResponseWriter, req *http.Request) {
		listCalls++
		http.NotFound(w, req)
	})

	s := tagDataSourceSchema(t, d)
	ctx := context.Background()
	config := tagPoliciesConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic on a 1.3.1 server")
	}
	if listCalls != 0 {
		t.Errorf("the 2.0.0-only endpoint must not be called, got %d requests", listCalls)
	}
	if detail := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, "requires Gravitino >= 2.0.0") {
		t.Errorf("detail = %q, want the required version named", detail)
	}
}

func TestTagPoliciesDataSource_Read_ServerError(t *testing.T) {
	d := newTagPoliciesDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"code":1100,"type":"InternalServerError","message":"boom","stack":["..."]}`)
	})

	s := tagDataSourceSchema(t, d)
	ctx := context.Background()
	config := tagPoliciesConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a server-error diagnostic")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Failed listing policies of") {
		t.Errorf("summary = %q", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestTagPoliciesDataSource_ModelsMatchSchema(t *testing.T) {
	resp := &datasource.SchemaResponse{}
	ds.NewTagPoliciesDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	modeltest.AssertSchemaMatches(t, ds.TagPoliciesDataSourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	policies, ok := resp.Schema.Attributes["policies"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("policies is %T, want a ListNestedAttribute", resp.Schema.Attributes["policies"])
	}
	if got, want := modeltest.Keys(policies.NestedObject.Attributes), modeltest.Keys(ds.TagPolicyItemAttrTypes); !slices.Equal(got, want) {
		t.Errorf("policies entry attributes = %v, TagPolicyItemAttrTypes = %v", got, want)
	}
}
