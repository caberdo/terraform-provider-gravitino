package domain_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/domain"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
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

// domainListResponse is the verbatim `DomainListResponse` example of domains.yaml.
const domainListResponse = `{
  "code": 0,
  "domains": [
    {
      "name": "Finance",
      "properties": {},
      "status": "published",
      "audit": {
        "creator": "user",
        "createTime": "2026-10-01T00:00:00Z"
      },
      "relations": [
        {"relation": "direct"}
      ]
    }
  ]
}`

// domainMemberListResponse is the verbatim `DomainMemberListResponse` example of
// domains.yaml.
const domainMemberListResponse = `{
  "code": 0,
  "members": [
    {
      "object": {"fullName": "cat.schema", "type": "schema"},
      "relations": [{"relation": "direct"}]
    },
    {
      "object": {"fullName": "cat.schema.table", "type": "table"},
      "relations": [
        {
          "relation": "via_subdomain",
          "source": {"fullName": "Finance_US", "type": "domain"}
        }
      ]
    }
  ]
}`

// objectDomainListResponse is the detailed domain list the object-to-domain
// lookup returns, with relations on every domain.
const objectDomainListResponse = `{
  "code": 0,
  "domains": [
    {
      "name": "Finance",
      "comment": "Finance domain",
      "properties": {"owner": "finance-team"},
      "status": "published",
      "backingTag": {"name": "finance"},
      "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"},
      "relations": [{"relation": "direct"}]
    },
    {
      "name": "Finance_EU",
      "properties": {},
      "status": "published",
      "parent": "Finance",
      "audit": {"creator": "user", "createTime": "2026-10-01T00:00:00Z"},
      "relations": [
        {"relation": "via_subdomain", "source": {"fullName": "Finance_EU", "type": "domain"}}
      ]
    }
  ]
}`

func dataSourceSchema(t *testing.T, d datasource.DataSource) schema.Schema {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func TestDomainDataSourcesModelsMatchSchema(t *testing.T) {
	// gravitino_domain
	getSchema := dataSourceSchema(t, ds.NewDataSource())
	modeltest.AssertSchemaMatches(t, ds.DomainDataSourceModel{}, getSchema.Attributes, getSchema.Blocks)
	audit, ok := getSchema.Attributes["audit"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("audit attribute = %T, want schema.ObjectAttribute", getSchema.Attributes["audit"])
	}
	modeltest.AssertAttributesMatch(t, models.AuditTFSDK{}, modeltest.Keys(audit.AttributeTypes))

	// gravitino_domains
	listSchema := dataSourceSchema(t, ds.NewListDataSource())
	modeltest.AssertSchemaMatches(t, ds.DomainsDataSourceModel{}, listSchema.Attributes, listSchema.Blocks)
	domains, ok := listSchema.Attributes["domains"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("domains attribute = %T, want schema.ListNestedAttribute", listSchema.Attributes["domains"])
	}
	modeltest.AssertAttributesMatch(t, ds.DomainItemModel{}, modeltest.Keys(domains.NestedObject.Attributes))

	// gravitino_domain_objects
	objectsSchema := dataSourceSchema(t, ds.NewDomainObjectsDataSource())
	modeltest.AssertSchemaMatches(t, ds.DomainObjectsDataSourceModel{}, objectsSchema.Attributes, objectsSchema.Blocks)
	objects, ok := objectsSchema.Attributes["objects"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("objects attribute = %T, want schema.ListNestedAttribute", objectsSchema.Attributes["objects"])
	}
	modeltest.AssertAttributesMatch(t, ds.DomainObjectItemModel{}, modeltest.Keys(objects.NestedObject.Attributes))

	// gravitino_object_domains
	objectDomainsSchema := dataSourceSchema(t, ds.NewObjectDomainsDataSource())
	modeltest.AssertSchemaMatches(t, ds.ObjectDomainsDataSourceModel{}, objectDomainsSchema.Attributes, objectDomainsSchema.Blocks)
	objectDomains, ok := objectDomainsSchema.Attributes["domains"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("domains attribute = %T, want schema.ListNestedAttribute", objectDomainsSchema.Attributes["domains"])
	}
	modeltest.AssertAttributesMatch(t, ds.ObjectDomainItemModel{}, modeltest.Keys(objectDomains.NestedObject.Attributes))
}

func TestDomainDataSourcesMetadata(t *testing.T) {
	cases := map[string]datasource.DataSource{
		"gravitino_domain":         ds.NewDataSource(),
		"gravitino_domains":        ds.NewListDataSource(),
		"gravitino_domain_objects": ds.NewDomainObjectsDataSource(),
		"gravitino_object_domains": ds.NewObjectDomainsDataSource(),
	}
	for want, d := range cases {
		resp := &datasource.MetadataResponse{}
		d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
		if resp.TypeName != want {
			t.Fatalf("expected %s, got %s", want, resp.TypeName)
		}
	}
}

// newServer starts an httptest server and wires the data source to it, returning
// the recorded calls and the client so a test can detect the server version the
// way provider.Configure does.
func newServer(t *testing.T, d datasource.DataSource, respond func(*http.Request) (int, string)) (*[]string, *client.Client) {
	t.Helper()

	calls := make([]string, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls = append(calls, req.Method+" "+req.URL.RequestURI())
		status, body := respond(req)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	d.(interface{ SetClient(*client.Client) }).SetClient(c)
	return &calls, c
}

// The zero value of a Terraform collection carries no element type, which
// resourcetest.TFValue rejects; these constructors give every computed value a
// typed null.

func getConfig(metalake, name string) ds.DomainDataSourceModel {
	return ds.DomainDataSourceModel{
		Metalake:   types.StringValue(metalake),
		Name:       types.StringValue(name),
		Comment:    types.StringNull(),
		Properties: types.MapNull(types.StringType),
		Status:     types.StringNull(),
		Parent:     types.StringNull(),
		BackingTag: types.ObjectNull(ds.BackingTagAttrTypes),
		Audit:      types.ObjectNull(ds.AuditAttrTypes),
	}
}

func listConfig(metalake string) ds.DomainsDataSourceModel {
	return ds.DomainsDataSourceModel{
		Metalake: types.StringValue(metalake),
		Domains:  types.ListNull(types.ObjectType{AttrTypes: ds.DomainItemAttrTypes}),
	}
}

func objectsConfig(metalake, domain string) ds.DomainObjectsDataSourceModel {
	return ds.DomainObjectsDataSourceModel{
		Metalake: types.StringValue(metalake),
		Domain:   types.StringValue(domain),
		Objects:  types.ListNull(types.ObjectType{AttrTypes: ds.DomainObjectItemAttrTypes}),
	}
}

func objectDomainsConfig(metalake, objectType, objectFullName string) ds.ObjectDomainsDataSourceModel {
	return ds.ObjectDomainsDataSourceModel{
		Metalake:       types.StringValue(metalake),
		ObjectType:     types.StringValue(objectType),
		ObjectFullName: types.StringValue(objectFullName),
		Domains:        types.ListNull(types.ObjectType{AttrTypes: ds.ObjectDomainItemAttrTypes}),
	}
}

func ok(body string) func(*http.Request) (int, string) {
	return func(*http.Request) (int, string) { return http.StatusOK, body }
}

func TestDomainDataSource_Read(t *testing.T) {
	ctx := context.Background()
	d := ds.NewDataSource()
	calls, _ := newServer(t, d, ok(domainResponse))

	config := getConfig("my_test_metalake", "Finance")
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: dataSourceSchema(t, d)}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: resp.State.Schema, Raw: resourcetest.TFValue(t, ctx, resp.State.Schema, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if want := "GET /api/metalakes/my_test_metalake/domains/Finance"; (*calls)[0] != want {
		t.Fatalf("unexpected call %s, want %s", (*calls)[0], want)
	}

	var state ds.DomainDataSourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Name.ValueString() != "Finance" || state.Status.ValueString() != "draft" {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.Status.IsUnknown() || state.Properties.IsUnknown() || state.Audit.IsNull() {
		t.Fatalf("computed attributes must be known: %v", state)
	}
	if !state.Parent.IsNull() || !state.BackingTag.IsNull() {
		t.Fatalf("an omitted parent and backingTag must be null, got %v / %v", state.Parent, state.BackingTag)
	}
}

func TestDomainDataSource_ReadNotFound(t *testing.T) {
	ctx := context.Background()
	d := ds.NewDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchDomainException", "message": "no such domain"}`
	})

	config := getConfig("my_test_metalake", "Finance")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "Domain not found") {
		t.Fatalf("unexpected diagnostic summary: %q", got)
	}
}

func TestDomainsDataSource_Read(t *testing.T) {
	ctx := context.Background()
	d := ds.NewListDataSource()
	calls, _ := newServer(t, d, ok(domainListResponse))

	config := listConfig("my_test_metalake")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if want := "GET /api/metalakes/my_test_metalake/domains?details=true"; (*calls)[0] != want {
		t.Fatalf("unexpected call %s, want %s", (*calls)[0], want)
	}

	var state ds.DomainsDataSourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Domains.Elements()) != 1 {
		t.Fatalf("expected one domain, got %v", state.Domains)
	}
	item, ok := state.Domains.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("unexpected list element %T", state.Domains.Elements()[0])
	}
	if got := item.Attributes()["status"]; !got.Equal(types.StringValue("published")) {
		t.Fatalf("unexpected status %v", got)
	}
}

func TestDomainsDataSource_ReadMetalakeNotFound(t *testing.T) {
	ctx := context.Background()
	d := ds.NewListDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchMetalakeException", "message": "no such metalake"}`
	})

	config := listConfig("missing")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "Metalake not found") {
		t.Fatalf("unexpected diagnostic summary: %q", got)
	}
}

func TestDomainObjectsDataSource_Read(t *testing.T) {
	ctx := context.Background()
	d := ds.NewDomainObjectsDataSource()
	calls, _ := newServer(t, d, ok(domainMemberListResponse))

	config := objectsConfig("my_test_metalake", "Finance")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if want := "GET /api/metalakes/my_test_metalake/domains/Finance/objects"; (*calls)[0] != want {
		t.Fatalf("unexpected call %s, want %s", (*calls)[0], want)
	}

	var state ds.DomainObjectsDataSourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Objects.Elements()) != 2 {
		t.Fatalf("expected two members, got %v", state.Objects)
	}

	first, ok := state.Objects.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("unexpected list element %T", state.Objects.Elements()[0])
	}
	if got := first.Attributes()["full_name"]; !got.Equal(types.StringValue("cat.schema")) {
		t.Fatalf("unexpected full name %v", got)
	}
	firstRelations, ok := first.Attributes()["relations"].(types.List)
	if !ok || len(firstRelations.Elements()) != 1 {
		t.Fatalf("unexpected relations %v", first.Attributes()["relations"])
	}
	firstRelation, ok := firstRelations.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("unexpected relation %T", firstRelations.Elements()[0])
	}
	if got := firstRelation.Attributes()["relation"]; !got.Equal(types.StringValue("direct")) {
		t.Fatalf("unexpected relation %v", got)
	}
	if source := firstRelation.Attributes()["source"]; !source.IsNull() {
		t.Fatalf("a direct relation has no source, got %v", source)
	}

	second, ok := state.Objects.Elements()[1].(types.Object)
	if !ok {
		t.Fatalf("unexpected list element %T", state.Objects.Elements()[1])
	}
	secondRelations := second.Attributes()["relations"].(types.List)
	secondRelation := secondRelations.Elements()[0].(types.Object)
	source, ok := secondRelation.Attributes()["source"].(types.Object)
	if !ok {
		t.Fatalf("unexpected source %T", secondRelation.Attributes()["source"])
	}
	if got := source.Attributes()["full_name"]; !got.Equal(types.StringValue("Finance_US")) {
		t.Fatalf("unexpected source full name %v", got)
	}
	if got := source.Attributes()["type"]; !got.Equal(types.StringValue("domain")) {
		t.Fatalf("unexpected source type %v", got)
	}
}

func TestDomainObjectsDataSource_ReadNotFound(t *testing.T) {
	ctx := context.Background()
	d := ds.NewDomainObjectsDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchDomainException", "message": "no such domain"}`
	})

	config := objectsConfig("my_test_metalake", "Finance")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
}

func TestObjectDomainsDataSource_Read(t *testing.T) {
	ctx := context.Background()
	d := ds.NewObjectDomainsDataSource()
	calls, _ := newServer(t, d, ok(objectDomainListResponse))

	config := objectDomainsConfig("my_test_metalake", "TABLE", "cat.schema.table")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if want := "GET /api/metalakes/my_test_metalake/objects/TABLE/cat.schema.table/domains?details=true"; (*calls)[0] != want {
		t.Fatalf("unexpected call %s, want %s", (*calls)[0], want)
	}

	var state ds.ObjectDomainsDataSourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if len(state.Domains.Elements()) != 2 {
		t.Fatalf("expected two domains, got %v", state.Domains)
	}

	second, ok := state.Domains.Elements()[1].(types.Object)
	if !ok {
		t.Fatalf("unexpected list element %T", state.Domains.Elements()[1])
	}
	if got := second.Attributes()["parent"]; !got.Equal(types.StringValue("Finance")) {
		t.Fatalf("unexpected parent %v", got)
	}
	if got := second.Attributes()["backing_tag"]; !got.IsNull() {
		t.Fatalf("an omitted backing tag must be null, got %v", got)
	}

	first := state.Domains.Elements()[0].(types.Object)
	backingTag, ok := first.Attributes()["backing_tag"].(types.Object)
	if !ok {
		t.Fatalf("unexpected backing tag %T", first.Attributes()["backing_tag"])
	}
	if got := backingTag.Attributes()["name"]; !got.Equal(types.StringValue("finance")) {
		t.Fatalf("unexpected backing tag name %v", got)
	}
}

func TestObjectDomainsDataSource_RejectsUnknownObjectType(t *testing.T) {
	s := dataSourceSchema(t, ds.NewObjectDomainsDataSource())
	attr, ok := s.Attributes["object_type"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("object_type attribute = %T, want schema.StringAttribute", s.Attributes["object_type"])
	}
	if len(attr.Validators) == 0 {
		t.Fatal("object_type: expected an enum validator")
	}

	for _, value := range []string{"CATALOG", "SCHEMA", "ONTOLOGY"} {
		resp := &validator.StringResponse{}
		for _, v := range attr.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{
				ConfigValue: types.StringValue(value),
				Path:        path.Root("object_type"),
			}, resp)
		}
		if !resp.Diagnostics.HasError() {
			t.Fatalf("object_type: %s must be rejected (MemberType lists leaf types only)", value)
		}
	}

	resp := &validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{
			ConfigValue: types.StringValue("SEMANTIC_MODEL"),
			Path:        path.Root("object_type"),
		}, resp)
	}
	if resp.Diagnostics.HasError() {
		t.Fatalf("object_type: SEMANTIC_MODEL must be accepted, got %v", resp.Diagnostics)
	}
}

// TestDomainDataSourcesRejectOlderServer proves every data source fails with the
// version diagnostic on a 1.3.1 server, before any domain endpoint is called.
func TestDomainDataSourcesRejectOlderServer(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name   string
		d      datasource.DataSource
		config any
	}{
		{"gravitino_domain", ds.NewDataSource(), getConfig("ml", "Finance")},
		{"gravitino_domains", ds.NewListDataSource(), listConfig("ml")},
		{"gravitino_domain_objects", ds.NewDomainObjectsDataSource(), objectsConfig("ml", "Finance")},
		{"gravitino_object_domains", ds.NewObjectDomainsDataSource(), objectDomainsConfig("ml", "TABLE", "cat.sch.tbl")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			domainCalls := 0
			_, c := newServer(t, tc.d, func(req *http.Request) (int, string) {
				if req.URL.Path == "/api/version" {
					return http.StatusOK, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`
				}
				domainCalls++
				return http.StatusOK, domainResponse
			})
			if err := c.DetectServerVersion(ctx); err != nil {
				t.Fatalf("failed to detect the server version: %v", err)
			}

			s := dataSourceSchema(t, tc.d)
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
			tc.d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, tc.config)}}, resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a version-gate diagnostic")
			}
			if got := resp.Diagnostics[0].Detail(); !strings.Contains(got, "requires Gravitino >= 2.0.0") {
				t.Fatalf("unexpected diagnostic detail: %q", got)
			}
			if domainCalls != 0 {
				t.Fatalf("expected no domain API call, got %d", domainCalls)
			}
		})
	}
}

func TestObjectDomainsDataSource_ReadObjectNotFound(t *testing.T) {
	ctx := context.Background()
	d := ds.NewObjectDomainsDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusNotFound, `{"code": 1003, "type": "NoSuchTableException", "message": "no such table"}`
	})

	config := objectDomainsConfig("my_test_metalake", "TABLE", "cat.schema.table")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a not-found diagnostic")
	}
	if got := resp.Diagnostics[0].Summary(); !strings.Contains(got, "Metadata object not found") {
		t.Fatalf("unexpected diagnostic summary: %q", got)
	}
}

func TestObjectDomainsDataSource_ReadError(t *testing.T) {
	ctx := context.Background()
	d := ds.NewObjectDomainsDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusForbidden, `{"code": 1002, "type": "ForbiddenException", "message": "inaccessible leaf"}`
	})

	config := objectDomainsConfig("my_test_metalake", "TABLE", "cat.schema.table")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a forbidden lookup")
	}
}

func TestDomainsDataSource_ReadError(t *testing.T) {
	ctx := context.Background()
	d := ds.NewListDataSource()
	newServer(t, d, func(*http.Request) (int, string) {
		return http.StatusBadRequest, `{"code": 1001, "type": "IllegalArgumentException", "message": "metalake not in use"}`
	})

	config := listConfig("my_test_metalake")
	s := dataSourceSchema(t, d)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a failing list")
	}
}
