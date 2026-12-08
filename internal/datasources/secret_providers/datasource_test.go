package secret_providers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/secret_providers"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// specSecretProviderListBody is the verbatim
// components/examples/SecretProviderListResponse of the Gravitino v2.0.0
// secrets.yaml.
const specSecretProviderListBody = `{
	"code": 0,
	"providers": [
		{
			"name": "memory",
			"type": "memory"
		}
	]
}`

func newDataSource(t *testing.T, serverURL string) *ds.SecretProvidersDataSource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	d := ds.New().(*ds.SecretProvidersDataSource)
	d.SetClient(c)
	return d
}

func readProviders(t *testing.T, d datasource.DataSource, metalake string) *datasource.ReadResponse {
	t.Helper()
	ctx := context.Background()

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	s := schemaResp.Schema

	model := ds.SecretProvidersDataSourceModel{
		Metalake:  types.StringValue(metalake),
		Providers: types.ListNull(types.ObjectType{AttrTypes: ds.SecretProviderAttrTypes}),
	}
	object, diags := types.ObjectValueFrom(ctx, s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("model: %v", diags)
	}
	raw, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("terraform value: %v", err)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: raw}}, resp)
	return resp
}

func TestSecretProvidersDataSourceModelMatchesSchema(t *testing.T) {
	resp := &datasource.SchemaResponse{}
	ds.New().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	modeltest.AssertSchemaMatches(t, ds.SecretProvidersDataSourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	providers, ok := resp.Schema.Attributes["providers"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("providers attribute = %T, want schema.ListNestedAttribute", resp.Schema.Attributes["providers"])
	}
	modeltest.AssertAttributesMatch(t, ds.SecretProviderTFSDK{}, modeltest.Keys(providers.NestedObject.Attributes))
}

func TestSecretProvidersDataSourceMetadata(t *testing.T) {
	resp := &datasource.MetadataResponse{}
	ds.New().Metadata(context.Background(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_secret_providers" {
		t.Fatalf("expected gravitino_secret_providers, got %s", resp.TypeName)
	}
}

func TestSecretProvidersDataSourceRead(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, specSecretProviderListBody)
	}))
	defer server.Close()

	resp := readProviders(t, newDataSource(t, server.URL), "my metalake")
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if want := "/api/metalakes/my metalake/secrets/providers"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}

	var state ds.SecretProvidersDataSourceModel
	if diags := resp.State.Get(context.Background(), &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Providers.IsNull() || state.Providers.IsUnknown() {
		t.Fatalf("providers must be a known list, got %v", state.Providers)
	}
	if len(state.Providers.Elements()) != 1 {
		t.Fatalf("providers = %v, want exactly one entry", state.Providers)
	}
	entry, ok := state.Providers.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("entry = %T, want types.Object", state.Providers.Elements()[0])
	}
	attrs := entry.Attributes()
	if got := attrs["name"].(types.String).ValueString(); got != "memory" {
		t.Errorf("name = %q, want memory", got)
	}
	if got := attrs["type"].(types.String).ValueString(); got != "memory" {
		t.Errorf("type = %q, want memory", got)
	}
}

func TestSecretProvidersDataSourceVersionGate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	d := newDataSource(t, server.URL)
	if err := d.Client.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("detect version: %v", err)
	}

	resp := readProviders(t, d, "ml")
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

func TestSecretProvidersDataSourceNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":1003,"type":"NoSuchMetalakeException","message":"missing"}`)
	}))
	defer server.Close()

	resp := readProviders(t, newDataSource(t, server.URL), "ml")
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 404 must be reported as an error diagnostic")
	}
	var text strings.Builder
	for _, entry := range resp.Diagnostics.Errors() {
		text.WriteString(entry.Summary())
		text.WriteString(" ")
		text.WriteString(entry.Detail())
	}
	if !strings.Contains(text.String(), "metalake") {
		t.Errorf("diagnostic must name the metalake, got %s", text.String())
	}
}
