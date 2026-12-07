package role_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/role"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRolesDataSource_Schema(t *testing.T) {
	d := ds.New()
	resp := &datasource.MetadataResponse{}
	d.Metadata(context.TODO(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_roles" {
		t.Fatalf("expected gravitino_roles, got %s", resp.TypeName)
	}
}

// TestRolesDataSource_Read proves the data source decodes the NameListResponse that
// GET /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/roles
// actually returns (roles.yaml), instead of the role objects of a non-existing
// `roles` list.
func TestRolesDataSource_Read(t *testing.T) {
	var method, requestPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		requestPath = r.URL.Path

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		// NameListResponse example of roles.yaml.
		_, _ = w.Write([]byte(`{"code": 0, "names": [ "user1", "user2" ]}`))
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}

	d := ds.New()
	d.(*ds.RolesDataSource).SetClient(c)

	ctx := context.Background()
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	schemaObj := schemaResp.Schema

	attrTypes := map[string]attr.Type{
		"metalake":      types.StringType,
		"resource_type": types.StringType,
		"resource":      types.StringType,
		"names":         types.ListType{ElemType: types.StringType},
	}

	configModel := ds.RolesDataSourceModel{
		Metalake: types.StringValue("probe_ml"),
		// The `metadataObjectType` path parameter is the MetadataObject.Type enum:
		// upper-case singular (openapi.yaml), e.g. CATALOG, SCHEMA, TABLE.
		ResourceType: types.StringValue("CATALOG"),
		Resource:     types.StringValue("probe_cat"),
		Names:        types.ListNull(types.StringType),
	}

	configObj, diags := types.ObjectValueFrom(ctx, attrTypes, configModel)
	if diags.HasError() {
		t.Fatalf("failed to create config object: %v", diags)
	}
	raw, err := configObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert to terraform value: %v", err)
	}

	req := datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaObj, Raw: raw}}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaObj}}

	d.Read(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		for _, diag := range resp.Diagnostics.Errors() {
			t.Logf("diag error: %s: %s", diag.Summary(), diag.Detail())
		}
		t.Fatal("unexpected diagnostics errors")
	}

	if method != http.MethodGet || requestPath != "/api/metalakes/probe_ml/objects/CATALOG/probe_cat/roles" {
		t.Fatalf("expected GET /api/metalakes/probe_ml/objects/CATALOG/probe_cat/roles, got %s %s", method, requestPath)
	}

	var state ds.RolesDataSourceModel
	if d := resp.State.Get(ctx, &state); d.HasError() {
		t.Fatalf("failed to read state: %v", d)
	}

	if len(state.Names.Elements()) != 2 {
		t.Fatalf("expected 2 role names, got %d", len(state.Names.Elements()))
	}
	if state.Names.Elements()[0].(types.String).ValueString() != "user1" ||
		state.Names.Elements()[1].(types.String).ValueString() != "user2" {
		t.Fatalf("unexpected role names: %v", state.Names.Elements())
	}
}

func TestRolesDataSource_Configure(t *testing.T) {
	d := ds.New()
	configured := d.(datasource.DataSourceWithConfigure)

	resp := &datasource.ConfigureResponse{}
	configured.Configure(context.Background(), datasource.ConfigureRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("nil provider data must configure without diagnostics: %v", resp.Diagnostics)
	}

	resp = &datasource.ConfigureResponse{}
	configured.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: 42}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for unexpected provider data")
	}
}

func TestRolesDataSource_ReadError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":1100,"type":"InternalServerError","message":"boom","stack":["..."]}`))
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	d := ds.New()
	d.(*ds.RolesDataSource).SetClient(c)

	ctx := context.Background()
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	configObj, diags := types.ObjectValueFrom(ctx, schemaResp.Schema.Type().(types.ObjectType).AttributeTypes(), ds.RolesDataSourceModel{
		Metalake:     types.StringValue("probe_ml"),
		ResourceType: types.StringValue("CATALOG"),
		Resource:     types.StringValue("probe_cat"),
		Names:        types.ListNull(types.StringType),
	})
	if diags.HasError() {
		t.Fatalf("failed to create config object: %v", diags)
	}
	raw, err := configObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert config: %v", err)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a 500 response")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), `Failed listing roles for "probe_cat"`) {
		t.Fatalf("unexpected summary: %s", resp.Diagnostics.Errors()[0].Summary())
	}
}

// TestRolesDataSource_Read_RejectsGravitino200ResourceTypeBefore200 asserts the
// 2.0.0 metadata object types are refused with a version diagnostic on a 1.3.1
// server, before the list request that the API would answer with an opaque 400.
func TestRolesDataSource_Read_RejectsGravitino200ResourceTypeBefore200(t *testing.T) {
	listCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1"}}`))
			return
		}
		listCalls++
		http.NotFound(w, r)
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	d := ds.New()
	d.(*ds.RolesDataSource).SetClient(c)

	ctx := context.Background()
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	configObj, diags := types.ObjectValueFrom(ctx, schemaResp.Schema.Type().(types.ObjectType).AttributeTypes(), ds.RolesDataSourceModel{
		Metalake:     types.StringValue("probe_ml"),
		ResourceType: types.StringValue("DOMAIN"),
		Resource:     types.StringValue("domain1"),
		Names:        types.ListNull(types.StringType),
	})
	if diags.HasError() {
		t.Fatalf("failed to create config object: %v", diags)
	}
	raw, err := configObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert config: %v", err)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	first := resp.Diagnostics.Errors()[0]
	for _, want := range []string{"DOMAIN", "2.0.0", "1.3.1"} {
		if !strings.Contains(first.Detail(), want) {
			t.Errorf("detail = %q, want %q", first.Detail(), want)
		}
	}
	if listCalls != 0 {
		t.Errorf("the roles must not be listed, got %d requests", listCalls)
	}
}

// TestRolesDataSource_Read_AcceptsGravitino200ResourceType asserts a 2.0.0
// server serves the roles of a DOMAIN.
func TestRolesDataSource_Read_AcceptsGravitino200ResourceType(t *testing.T) {
	var requestPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"2.0.0"}}`))
			return
		}
		requestPath = r.URL.Path
		_, _ = w.Write([]byte(`{"code": 0, "names": [ "role1" ]}`))
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	d := ds.New()
	d.(*ds.RolesDataSource).SetClient(c)

	ctx := context.Background()
	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	configObj, diags := types.ObjectValueFrom(ctx, schemaResp.Schema.Type().(types.ObjectType).AttributeTypes(), ds.RolesDataSourceModel{
		Metalake:     types.StringValue("probe_ml"),
		ResourceType: types.StringValue("DOMAIN"),
		Resource:     types.StringValue("domain1"),
		Names:        types.ListNull(types.StringType),
	})
	if diags.HasError() {
		t.Fatalf("failed to create config object: %v", diags)
	}
	raw, err := configObj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert config: %v", err)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}}, resp)

	if resp.Diagnostics.HasError() {
		for _, diag := range resp.Diagnostics.Errors() {
			t.Logf("diag error: %s: %s", diag.Summary(), diag.Detail())
		}
		t.Fatal("unexpected diagnostics errors")
	}
	if requestPath != "/api/metalakes/probe_ml/objects/DOMAIN/domain1/roles" {
		t.Fatalf("unexpected request path %q", requestPath)
	}
}
