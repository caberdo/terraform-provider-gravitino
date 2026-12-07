package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	rsmetalake "github.com/gravitino/terraform-provider-gravitino/internal/resources/metalake"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// activeRolesServer serves GET /api/version plus a metalake endpoint that
// records the active-roles header of every request.
func activeRolesServer(t *testing.T, version string) (*httptest.Server, func() []string) {
	t.Helper()

	var headers []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = append(headers, r.Header.Get(client.ActiveRolesHeader))
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.URL.Path == "/api/version":
			fmt.Fprintf(w, `{"code":0,"version":{"version":%q,"compileDate":"","gitCommit":""}}`, version)
		case r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodGet:
			fmt.Fprint(w, `{"code":0,"metalake":{"name":"my_metalake","comment":"This is my metalake","properties":{},"audit":{"creator":"gravitino","createTime":"2023-12-06T14:21:24.982Z"}}}`)
		case r.Method == http.MethodDelete:
			fmt.Fprint(w, `{"code":0,"dropped":true}`)
		default:
			fmt.Fprint(w, `{"code":0}`)
		}
	}))
	t.Cleanup(server.Close)

	return server, func() []string {
		return headers
	}
}

func activeRolesSet(t *testing.T, roles ...string) types.Set {
	t.Helper()
	values := make([]attr.Value, 0, len(roles))
	for _, role := range roles {
		values = append(values, types.StringValue(role))
	}
	return types.SetValueMust(types.StringType, values)
}

func configureWithActiveRoles(t *testing.T, uri string, roles types.Set) *provider.ConfigureResponse {
	t.Helper()
	p := New("test")()
	model := emptyProviderModel()
	model.URI = types.StringValue(uri)
	model.ActiveRoles = roles

	resp := &provider.ConfigureResponse{}
	p.Configure(context.Background(), provider.ConfigureRequest{Config: providerConfig(t, p, model)}, resp)
	return resp
}

func TestProvider_ActiveRolesSchema(t *testing.T) {
	attr, ok := providerSchema(t, New("test")()).Attributes["active_roles"]
	if !ok {
		t.Fatal("the provider schema has no active_roles attribute")
	}
	if !attr.IsOptional() || attr.IsRequired() {
		t.Fatalf("active_roles must be optional, got optional=%t required=%t", attr.IsOptional(), attr.IsRequired())
	}
	description := attr.GetDescription()
	for _, want := range []string{"X-Gravitino-Active-Roles", "Requires Gravitino >= 2.0.0", "alias"} {
		if !strings.Contains(description, want) {
			t.Errorf("active_roles description does not mention %q: %s", want, description)
		}
	}
}

// TestProvider_ConfigureSendsActiveRoles proves the provider builds the header
// once and that the configured client sends it, sorted, on a real request.
func TestProvider_ConfigureSendsActiveRoles(t *testing.T) {
	unsetProviderEnv(t)
	server, headers := activeRolesServer(t, "2.0.0")

	resp := configureWithActiveRoles(t, server.URL, activeRolesSet(t, "reader", "vrf_角色"))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	c := resp.DataSourceData.(*client.Client)
	var result map[string]interface{}
	if err := c.Get(context.Background(), "/metalakes", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	seen := headers()
	if len(seen) != 2 {
		t.Fatalf("server saw %d requests, want the version probe and the read: %v", len(seen), seen)
	}
	want := "reader,vrf_%E8%A7%92%E8%89%B2"
	for i, got := range seen {
		if got != want {
			t.Errorf("request %d: %s = %q, want %q", i, client.ActiveRolesHeader, got, want)
		}
	}
}

func TestProvider_ConfigureActiveRolesFromEnvironment(t *testing.T) {
	unsetProviderEnv(t)
	server, headers := activeRolesServer(t, "2.0.0")
	t.Setenv("GRAVITINO_ACTIVE_ROLES", "reader, analyst")

	resp := configureWithActiveRoles(t, server.URL, types.SetNull(types.StringType))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	c := resp.DataSourceData.(*client.Client)
	var result map[string]interface{}
	if err := c.Get(context.Background(), "/metalakes", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	for i, got := range headers() {
		if got != "analyst,reader" {
			t.Errorf("request %d: %s = %q, want the sorted environment roles", i, client.ActiveRolesHeader, got)
		}
	}
}

func TestProvider_ConfigureWithoutActiveRolesSendsNoHeader(t *testing.T) {
	unsetProviderEnv(t)
	server, headers := activeRolesServer(t, "2.0.0")

	resp := configureWithActiveRoles(t, server.URL, types.SetNull(types.StringType))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	c := resp.DataSourceData.(*client.Client)
	var result map[string]interface{}
	if err := c.Get(context.Background(), "/metalakes", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	for i, got := range headers() {
		if got != "" {
			t.Errorf("request %d: %s = %q, want no header", i, client.ActiveRolesHeader, got)
		}
	}
}

// TestProvider_ConfigureRejectsActiveRolesOnOldServer: sending the header to a
// server that predates 2.0.0 would narrow nothing, so Configure refuses it with
// a diagnostic naming the required version instead of silently dropping it.
func TestProvider_ConfigureRejectsActiveRolesOnOldServer(t *testing.T) {
	unsetProviderEnv(t)
	server, _ := activeRolesServer(t, "1.3.1")
	resp := configureWithActiveRoles(t, server.URL, activeRolesSet(t, "analyst"))
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for active_roles on Gravitino 1.3.1")
	}

	diag := resp.Diagnostics.Errors()[0]
	if !strings.Contains(diag.Summary(), "Requires Gravitino >= 2.0.0") {
		t.Errorf("unexpected summary: %s", diag.Summary())
	}
	detail := diag.Detail()
	for _, want := range []string{"active_roles", client.ActiveRolesHeader, "1.3.1"} {
		if !strings.Contains(detail, want) {
			t.Errorf("diagnostic detail does not mention %q: %s", want, detail)
		}
	}
	if resp.DataSourceData != nil || resp.ResourceData != nil {
		t.Error("a rejected configuration must not hand a client to resources")
	}
}

// TestProvider_ConfigureRejectsActiveRolesOnUnknownVersion fails closed: a
// server whose version cannot be read must not be assumed to honour a
// narrowing the operator asked for.
func TestProvider_ConfigureRejectsActiveRolesOnUnknownVersion(t *testing.T) {
	unsetProviderEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 400 is not retryable, so the test does not wait out the backoff.
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	resp := configureWithActiveRoles(t, server.URL, activeRolesSet(t, "analyst"))
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic when the server version cannot be resolved")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Requires Gravitino >= 2.0.0") {
		t.Fatalf("unexpected summary: %s", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestResolveActiveRoles(t *testing.T) {
	ctx := context.Background()

	got, err := resolveActiveRoles(ctx, activeRolesSet(t, "analyst", "reader"))
	if err != nil {
		t.Fatalf("resolveActiveRoles() error = %v", err)
	}
	slices.Sort(got)
	if strings.Join(got, ",") != "analyst,reader" {
		t.Fatalf("resolveActiveRoles() = %v, want analyst,reader", got)
	}

	t.Setenv("GRAVITINO_ACTIVE_ROLES", " reader , analyst ,, ")
	got, err = resolveActiveRoles(ctx, types.SetNull(types.StringType))
	if err != nil {
		t.Fatalf("resolveActiveRoles() error = %v", err)
	}
	if strings.Join(got, ",") != "reader,analyst" {
		t.Fatalf("resolveActiveRoles() = %v, want reader,analyst", got)
	}

	t.Setenv("GRAVITINO_ACTIVE_ROLES", "")
	if got, err = resolveActiveRoles(ctx, types.SetNull(types.StringType)); err != nil || len(got) != 0 {
		t.Fatalf("resolveActiveRoles() = %v, %v, want no roles", got, err)
	}

	// A set of the wrong element type cannot be converted to names; the
	// diagnostic must surface instead of silently sending no header.
	bad := types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(1)})
	if _, err := resolveActiveRoles(ctx, bad); err == nil {
		t.Fatal("resolveActiveRoles() must reject a set of non-string values")
	}
}

// TestNewClientFromEnvSendsActiveRoles covers the live acceptance pre-check
// path, which builds its client from the GRAVITINO_* environment alone.
func TestNewClientFromEnvSendsActiveRoles(t *testing.T) {
	unsetProviderEnv(t)
	server, headers := activeRolesServer(t, "2.0.0")
	t.Setenv("GRAVITINO_ACTIVE_ROLES", "reader, analyst")

	c, err := NewClientFromEnv(server.URL)
	if err != nil {
		t.Fatalf("NewClientFromEnv() error = %v", err)
	}
	var result map[string]interface{}
	if err := c.Get(context.Background(), "/metalakes", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	seen := headers()
	if len(seen) != 1 || seen[0] != "analyst,reader" {
		t.Fatalf("%s = %v, want analyst,reader", client.ActiveRolesHeader, seen)
	}
}

// TestProvider_ActiveRolesReachEveryMetalakeRequest drives a resource through
// its create, read, update and delete paths with the client provider.Configure
// built, so the header is proven on all four CRUD calls and not only on the
// client's own verbs.
func TestProvider_ActiveRolesReachEveryMetalakeRequest(t *testing.T) {
	unsetProviderEnv(t)
	server, headers := activeRolesServer(t, "2.0.0")

	resp := configureWithActiveRoles(t, server.URL, activeRolesSet(t, "analyst"))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	c := resp.ResourceData.(*client.Client)

	ctx := context.Background()
	r := rsmetalake.NewMetalakeResource()
	r.(*rsmetalake.MetalakeResource).SetClient(c)

	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}
	s := schemaResp.Schema

	plan := rsmetalake.MetalakeResourceModel{
		ID:           types.StringNull(),
		Name:         types.StringValue("my_metalake"),
		Comment:      types.StringValue("This is my metalake"),
		Properties:   types.MapNull(types.StringType),
		InUse:        types.BoolValue(true),
		ForceDestroy: types.BoolValue(true),
		Audit:        types.ObjectNull(models.AuditAttrTypes),
	}

	createResp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, plan)},
	}, createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create() diagnostics: %v", createResp.Diagnostics)
	}

	state := plan
	state.ID = types.StringValue("my_metalake")
	readResp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{
		State: tfsdk.State{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, state)},
	}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read() diagnostics: %v", readResp.Diagnostics)
	}

	updated := state
	updated.Comment = types.StringValue("updated comment")
	updateResp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, updated)},
		State: tfsdk.State{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, state)},
	}, updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update() diagnostics: %v", updateResp.Diagnostics)
	}

	deleteResp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{
		State: tfsdk.State{Schema: s, Raw: resourcetest.TFValue(t, ctx, s, state)},
	}, deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("Delete() diagnostics: %v", deleteResp.Diagnostics)
	}

	seen := headers()
	// The first request is provider.Configure's GET /api/version, followed by the
	// four CRUD calls.
	if len(seen) != 5 {
		t.Fatalf("server saw %d requests, want the version probe plus CRUD: %v", len(seen), seen)
	}
	crud := []string{"create", "read", "update", "delete"}
	for i, got := range seen[1:] {
		if got != "analyst" {
			t.Errorf("%s: %s = %q, want %q", crud[i], client.ActiveRolesHeader, got, "analyst")
		}
	}
}
