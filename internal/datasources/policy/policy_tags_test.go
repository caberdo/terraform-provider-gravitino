package policy_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/policy"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The 2.0.0 spec has no `examples:` entry for this endpoint, so the payload is
// built from policies.yaml#/components/schemas/TagForPolicyAssociationListResponse
// with the tag object of tags.yaml#/components/examples/TagListResponse.
const specPolicyTagsList = `{
  "code": 0,
  "associations": [
    {
      "tag": {
        "name": "PII",
        "comment": "This is my tag1",
        "properties": {"key1": "value1"},
        "audit": {"creator": "gravitino", "createTime": "2023-12-08T03:41:25.595Z"}
      },
      "selector": {"type": "TAG_VALUE", "value": "finance"}
    },
    {
      "tag": {"name": "GOVERNANCE"},
      "selector": {"type": "ALL_VALUES"}
    }
  ]
}`

func newPolicyTagsDataSource(t *testing.T, version string, handler http.HandlerFunc) datasource.DataSource {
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

	d := ds.NewPolicyTagsDataSource()
	configured := d.(datasource.DataSourceWithConfigure)
	resp := &datasource.ConfigureResponse{}
	configured.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: c}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("configure diagnostics: %v", resp.Diagnostics)
	}
	return d
}

func policyTagsConfig(t *testing.T, s schema.Schema) ds.PolicyTagsDataSourceModel {
	t.Helper()
	tags, ok := s.Attributes["tags"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("tags is %T, want a ListNestedAttribute", s.Attributes["tags"])
	}
	itemType, ok := tags.NestedObject.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("tag items are %T, want an ObjectType", tags.NestedObject.Type())
	}
	return ds.PolicyTagsDataSourceModel{
		Metalake: types.StringValue("test_metalake"),
		Policy:   types.StringValue("masking"),
		Tags:     types.ListNull(itemType),
	}
}

func TestPolicyTagsDataSource_Metadata(t *testing.T) {
	d := ds.NewPolicyTagsDataSource()
	resp := &datasource.MetadataResponse{}
	d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_policy_tags" {
		t.Fatalf("type name = %q, want gravitino_policy_tags", resp.TypeName)
	}
}

func TestPolicyTagsDataSource_Schema(t *testing.T) {
	s := policyDataSourceSchema(t, ds.NewPolicyTagsDataSource())
	for _, name := range []string{"metalake", "policy", "tags"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}
	if !strings.Contains(s.Description, "Requires Gravitino >= 2.0.0") {
		t.Error("the data source description must carry the version restriction")
	}

	tags, ok := s.Attributes["tags"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("tags is %T, want a ListNestedAttribute", s.Attributes["tags"])
	}
	for _, name := range []string{"tag", "selector_type", "selector_value"} {
		if _, ok := tags.NestedObject.Attributes[name]; !ok {
			t.Errorf("missing tags entry attribute %q", name)
		}
	}
}

func TestPolicyTagsDataSource_Read(t *testing.T) {
	var gotQuery string
	d := newPolicyTagsDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/metalakes/test_metalake/policies/masking/tags" {
			http.NotFound(w, req)
			return
		}
		gotQuery = req.URL.RawQuery
		fmt.Fprint(w, specPolicyTagsList)
	})

	s := policyDataSourceSchema(t, d)
	ctx := context.Background()
	config := policyTagsConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if gotQuery != "details=true" {
		t.Errorf("query = %q, want details=true so the selectors are reported", gotQuery)
	}

	var got ds.PolicyTagsDataSourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	elements := got.Tags.Elements()
	if len(elements) != 2 {
		t.Fatalf("tags = %v, want two associations", got.Tags)
	}

	first := elements[0].(types.Object).Attributes()
	if name := first["tag"].(types.String).ValueString(); name != "PII" {
		t.Errorf("tag = %q, want PII", name)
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

func TestPolicyTagsDataSource_Read_NotFound(t *testing.T) {
	d := newPolicyTagsDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, specNoSuchPolicyExceptionDS)
	})

	s := policyDataSourceSchema(t, d)
	ctx := context.Background()
	config := policyTagsConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Policy not found") {
		t.Errorf("summary = %q, want the policy named", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestPolicyTagsDataSource_Read_Rejects131Server(t *testing.T) {
	listCalls := 0
	d := newPolicyTagsDataSource(t, "1.3.1", func(w http.ResponseWriter, req *http.Request) {
		listCalls++
		http.NotFound(w, req)
	})

	s := policyDataSourceSchema(t, d)
	ctx := context.Background()
	config := policyTagsConfig(t, s)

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

func TestPolicyTagsDataSource_Read_ServerError(t *testing.T) {
	d := newPolicyTagsDataSource(t, "2.0.0", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"code":1100,"type":"InternalServerError","message":"boom","stack":["..."]}`)
	})

	s := policyDataSourceSchema(t, d)
	ctx := context.Background()
	config := policyTagsConfig(t, s)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a server-error diagnostic")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Failed listing tags of") {
		t.Errorf("summary = %q", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestPolicyTagsDataSource_ModelsMatchSchema(t *testing.T) {
	resp := &datasource.SchemaResponse{}
	ds.NewPolicyTagsDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	modeltest.AssertSchemaMatches(t, ds.PolicyTagsDataSourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	tags, ok := resp.Schema.Attributes["tags"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("tags is %T, want a ListNestedAttribute", resp.Schema.Attributes["tags"])
	}
	if got, want := modeltest.Keys(tags.NestedObject.Attributes), modeltest.Keys(ds.PolicyTagItemAttrTypes); !slices.Equal(got, want) {
		t.Errorf("tags entry attributes = %v, PolicyTagItemAttrTypes = %v", got, want)
	}
}
