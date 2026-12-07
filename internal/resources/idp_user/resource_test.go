package idp_user

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The JSON literals below are copied verbatim from the `components/examples`
// section of the Gravitino IDP specs: the v1.3.0 document for the endpoints
// that existed there, and v2.0.0 for the split password endpoint, the enabled
// flag and the changed field names.
const (
	idpAddUserRequestExample        = `{"user": "alice", "password": "Passw0rd-1234"}`
	idpAddUserResponseExample       = `{"code": 0, "user": {"name": "alice", "groups": []}}`
	idpUserGetResponseExample       = `{"code": 0, "user": {"name": "alice", "groups": ["engineers"]}}`
	idpChangePasswordRequestExample = `{"password": "Passw0rd-5678"}`
	idpUserUpdateResponseExample    = `{"code": 0, "user": {"name": "alice", "groups": ["engineers"]}}`

	// Gravitino 2.0.0 examples.
	idpAddUserV2RequestExample             = `{"user": "alice", "password": "Passw0rd-1234"}`
	idpAddDisabledUserV2RequestExample     = `{"user": "alice", "password": "Passw0rd-1234", "enabled": false}`
	idpAddUserResponseV2Example            = `{"code": 0, "user": {"name": "alice", "enabled": true, "groups": [], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z"}}}`
	idpDisabledUserAddResponseV2Example    = `{"code": 0, "user": {"name": "alice", "enabled": false, "groups": [], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z"}}}`
	idpUserGetResponseV2Example            = `{"code": 0, "user": {"name": "alice", "enabled": true, "groups": ["engineers"], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z"}}}`
	idpDisabledUserGetResponseV2Example    = `{"code": 0, "user": {"name": "alice", "enabled": false, "groups": ["engineers"], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z"}}}`
	idpUserUpdateResponseV2Example         = `{"code": 0, "user": {"name": "alice", "enabled": true, "groups": ["engineers"], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z", "lastModifier": "gravitino", "lastModifiedTime": "2023-12-08T07:10:11.123Z"}}}`
	idpDisabledUserUpdateResponseV2Example = `{"code": 0, "user": {"name": "alice", "enabled": false, "groups": ["engineers"], "audit": {"creator": "gravitino", "createTime": "2023-12-08T06:41:25.595Z", "lastModifier": "gravitino", "lastModifiedTime": "2023-12-08T07:10:11.123Z"}}}`
	idpChangeUserPasswordV2RequestExample  = `{"newPassword": "Passw0rd-5678"}`
	idpChangeOwnPasswordV2RequestExample   = `{"newPassword": "Passw0rd-5678", "oldPassword": "Passw0rd-1234"}`
	idpUpdateUserEnabledRequestExample     = `{"enabled": false}`

	// IdpNotFoundException, operation GET.
	idpUserNotFoundExample = `{"code": 1003, "type": "NotFoundException", "message": "Failed to operate built-in IdP user [missing-user] operation [GET], reason [IdP user not found: missing-user]"}`
	// The RemoveResponse payload of the DELETE endpoints.
	idpRemoveResponseExample = `{"code": 0, "removed": true}`
)

func idpUserSchema(t *testing.T, r resource.Resource) schema.Schema {
	t.Helper()

	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// newIdpUserResourceWithVersion wires a resource to a client that has already
// detected the given Gravitino version, and delegates every non-version request
// to handler.
func newIdpUserResourceWithVersion(t *testing.T, version string, handler http.HandlerFunc) resource.Resource {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/version" {
			w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
			_, _ = fmt.Fprintf(w, `{"code":0,"version":{"version":%q}}`, version)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	r := New()
	r.(*IdpUserResource).SetClient(c)
	return r
}

// newIdpUserResourceWithServer is newIdpUserResourceWithVersion for Gravitino
// 1.3.0, whose password endpoint and body the pre-2.0.0 tests exercise.
func newIdpUserResourceWithServer(t *testing.T, handler http.HandlerFunc) resource.Resource {
	t.Helper()
	return newIdpUserResourceWithVersion(t, "1.3.0", handler)
}

func idpUserRaw(t *testing.T, s schema.Schema, model IdpUserResourceModel) tftypes.Value {
	t.Helper()

	ctx := context.Background()
	obj, diags := types.ObjectValueFrom(ctx, s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build object: %v", diags)
	}
	raw, err := obj.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert object: %v", err)
	}
	return raw
}

func idpUserState(t *testing.T, state tfsdk.State) IdpUserResourceModel {
	t.Helper()

	var model IdpUserResourceModel
	if diags := state.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	return model
}

// idpUserModel returns a model with every attribute set to a known value, so a
// plan/state comparison only observes the field a test changes.
func idpUserModel(name, password string, enabled bool) IdpUserResourceModel {
	return IdpUserResourceModel{
		ID:          types.StringValue(name),
		Name:        types.StringValue(name),
		Password:    types.StringValue(password),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolValue(enabled),
		Groups:      types.SetNull(types.StringType),
	}
}

// assertJSONEquals compares two JSON documents structurally, so it also fails
// when a request carries fields the spec does not define (e.g. `enabled` on
// Gravitino 1.3.x).
func assertJSONEquals(t *testing.T, got, want string) {
	t.Helper()

	var gotVal, wantVal interface{}
	if err := json.Unmarshal([]byte(got), &gotVal); err != nil {
		t.Fatalf("invalid JSON %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantVal); err != nil {
		t.Fatalf("invalid JSON %q: %v", want, err)
	}
	if !reflect.DeepEqual(gotVal, wantVal) {
		t.Errorf("unexpected JSON\n got: %s\nwant: %s", got, want)
	}
}

// TestIdpUserResourceModelMatchesSchema keeps the Terraform model in lockstep
// with the schema.
func TestIdpUserResourceModelMatchesSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, IdpUserResourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)
}

func TestIdpUserResource_Metadata(t *testing.T) {
	r := New()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_idp_user" {
		t.Fatalf("expected gravitino_idp_user, got %s", resp.TypeName)
	}
}

func TestIdpUserResource_Schema(t *testing.T) {
	s := idpUserSchema(t, New())

	for _, name := range []string{"id", "name", "password", "old_password", "enabled", "groups"} {
		if _, ok := s.Attributes[name]; !ok {
			t.Fatalf("missing attribute %s", name)
		}
	}
	if len(s.Attributes) != 6 {
		t.Errorf("expected exactly 6 attributes, got %d", len(s.Attributes))
	}

	oldPassword, ok := s.Attributes["old_password"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("old_password is not a string attribute: %T", s.Attributes["old_password"])
	}
	if !oldPassword.Sensitive {
		t.Error("old_password must be sensitive")
	}
	if !oldPassword.Optional {
		t.Error("old_password must be optional")
	}

	enabled, ok := s.Attributes["enabled"].(schema.BoolAttribute)
	if !ok {
		t.Fatalf("enabled is not a bool attribute: %T", s.Attributes["enabled"])
	}
	if !enabled.Optional || !enabled.Computed {
		t.Errorf("enabled must be optional and computed, got optional=%t computed=%t", enabled.Optional, enabled.Computed)
	}
}

func TestIdpUserResource_Create(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   string
	)

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpAddUserResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-1234"),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolNull(),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("expected POST, got %s", gotMethod)
	}
	if gotPath != "/api/idp/users" {
		t.Errorf("expected path /api/idp/users, got %s", gotPath)
	}
	// Gravitino 1.3.x does not define `enabled`, so the create must not send it.
	assertJSONEquals(t, gotBody, idpAddUserRequestExample)

	state := idpUserState(t, resp.State)
	if state.ID.ValueString() != "alice" {
		t.Errorf("id = %q, want alice", state.ID.ValueString())
	}
	if state.Name.ValueString() != "alice" {
		t.Errorf("name = %q, want alice", state.Name.ValueString())
	}
	if state.Password.ValueString() != "Passw0rd-1234" {
		t.Errorf("password must be kept in state, got %q", state.Password.ValueString())
	}
	if state.Enabled.IsNull() || state.Enabled.IsUnknown() || !state.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want the 1.3.x default true as a known value", state.Enabled)
	}
	if state.Groups.IsNull() || state.Groups.IsUnknown() {
		t.Fatalf("groups must be a known set, got %v", state.Groups)
	}
	if n := len(state.Groups.Elements()); n != 0 {
		t.Errorf("expected 0 groups, got %d", n)
	}
}

// TestIdpUserResource_CreateOn200SendsEnabled asserts the 2.0.0 create sends
// the enabled flag and stores the value the server reports.
func TestIdpUserResource_CreateOn200SendsEnabled(t *testing.T) {
	var gotBody string

	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpDisabledUserAddResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-1234"),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolValue(false),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertJSONEquals(t, gotBody, idpAddDisabledUserV2RequestExample)

	state := idpUserState(t, resp.State)
	if state.Enabled.IsNull() || state.Enabled.IsUnknown() || state.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want a known false", state.Enabled)
	}
}

// TestIdpUserResource_CreateOn200WithoutEnabledOmitsIt keeps the server default
// authoritative when the attribute is not configured.
func TestIdpUserResource_CreateOn200WithoutEnabledOmitsIt(t *testing.T) {
	var gotBody string

	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpAddUserResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-1234"),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolUnknown(),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertJSONEquals(t, gotBody, idpAddUserV2RequestExample)

	state := idpUserState(t, resp.State)
	if state.Enabled.IsNull() || state.Enabled.IsUnknown() || !state.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want the server's known true", state.Enabled)
	}
}

// TestIdpUserResource_CreateRejectsServerBefore130 asserts the built-in IDP
// API is refused with a version diagnostic on Gravitino 1.2.1.
func TestIdpUserResource_CreateRejectsServerBefore130(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.2.1"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	r := New()
	r.(*IdpUserResource).SetClient(c)
	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-1234"),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolNull(),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	if !strings.Contains(resp.Diagnostics[0].Summary(), "1.3.0") || !strings.Contains(resp.Diagnostics[0].Detail(), "1.2.1") {
		t.Errorf("diagnostics = %v, want Gravitino 1.3.0 and the detected 1.2.1", resp.Diagnostics)
	}
	for _, path := range requests {
		if path != "/api/version" {
			t.Errorf("unexpected request %q before the version gate", path)
		}
	}
}

// TestIdpUserResource_CreateRejectsEnabledOn130 asserts an explicit false is
// refused with a 2.0.0 diagnostic instead of being silently ignored.
func TestIdpUserResource_CreateRejectsEnabledOn130(t *testing.T) {
	var requests []string
	r := newIdpUserResourceWithVersion(t, "1.3.0", func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpAddUserResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-1234"),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolValue(false),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	detail := resp.Diagnostics[0].Summary() + ": " + resp.Diagnostics[0].Detail()
	for _, want := range []string{"2.0.0", "1.3.0"} {
		if !strings.Contains(detail, want) {
			t.Errorf("diagnostics must mention %q, got: %s", want, detail)
		}
	}
	if len(requests) != 0 {
		t.Errorf("the create must not reach the API, got requests %v", requests)
	}
}

// TestIdpUserResource_CreateRejectsOldPasswordOn130 covers the other 2.0.0-only
// attribute.
func TestIdpUserResource_CreateRejectsOldPasswordOn130(t *testing.T) {
	var requests []string
	r := newIdpUserResourceWithVersion(t, "1.3.0", func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpAddUserResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	plan := IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("alice"),
		Password:    types.StringValue("Passw0rd-5678"),
		OldPassword: types.StringValue("Passw0rd-1234"),
		Enabled:     types.BoolNull(),
		Groups:      types.SetNull(types.StringType),
	}

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "2.0.0") {
		t.Errorf("diagnostics = %v, want Gravitino 2.0.0", resp.Diagnostics)
	}
	if len(requests) != 0 {
		t.Errorf("the create must not reach the API, got requests %v", requests)
	}
}

func TestIdpUserResource_Read(t *testing.T) {
	var gotPath string

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpUserGetResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	state := idpUserModel("alice", "Passw0rd-1234", true)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotPath != "/api/idp/users/alice" {
		t.Errorf("expected path /api/idp/users/alice, got %s", gotPath)
	}

	got := idpUserState(t, resp.State)
	if got.ID.ValueString() != "alice" {
		t.Errorf("id = %q, want alice", got.ID.ValueString())
	}
	groups := got.Groups.Elements()
	if len(groups) != 1 || groups[0].(types.String).ValueString() != "engineers" {
		t.Errorf("groups = %v, want [engineers]", groups)
	}
	if got.Password.ValueString() != "Passw0rd-1234" {
		t.Errorf("password must be preserved by Read, got %q", got.Password.ValueString())
	}
	// The 1.3.x response has no enabled field; every user there is enabled.
	if got.Enabled.IsNull() || got.Enabled.IsUnknown() || !got.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want the 1.3.x default true", got.Enabled)
	}
}

// TestIdpUserResource_ReadOn200ReadsEnabled asserts the 2.0.0 flag is stored.
func TestIdpUserResource_ReadOn200ReadsEnabled(t *testing.T) {
	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpDisabledUserGetResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	state := idpUserModel("alice", "Passw0rd-1234", true)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	got := idpUserState(t, resp.State)
	if got.Enabled.IsNull() || got.Enabled.IsUnknown() || got.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want a known false from the 2.0.0 response", got.Enabled)
	}
}

func TestIdpUserResource_ReadNotFound(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			// IdpNotFoundException of the spec: the 404 payload carries
			// application code 1003, not the HTTP status.
			name: "gravitino error body",
			body: idpUserNotFoundExample,
		},
		{
			// A Gravitino without the idp-basic plugin answers with an empty
			// Jetty 404 because the route does not exist at all.
			name: "empty body",
			body: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(tc.body))
			})

			ctx := context.Background()
			s := idpUserSchema(t, r)
			state := idpUserModel("missing-user", "Passw0rd-1234", true)

			resp := &resource.ReadResponse{State: tfsdk.State{Schema: s}}
			r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)}}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !resp.State.Raw.IsNull() {
				t.Error("a 404 must remove the resource from state")
			}
		})
	}
}

// TestIdpUserResource_UpdateChangesPassword covers the Gravitino 1.3.x body:
// PUT /idp/users/{user} with `password`.
func TestIdpUserResource_UpdateChangesPassword(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   string
	)

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpUserUpdateResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-5678", true)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodPut {
		t.Errorf("expected PUT, got %s", gotMethod)
	}
	if gotPath != "/api/idp/users/alice" {
		t.Errorf("expected path /api/idp/users/alice, got %s", gotPath)
	}
	// PUT /idp/users/{user} accepts the password and nothing else.
	assertJSONEquals(t, gotBody, idpChangePasswordRequestExample)

	got := idpUserState(t, resp.State)
	if got.Password.ValueString() != "Passw0rd-5678" {
		t.Errorf("password = %q, want Passw0rd-5678", got.Password.ValueString())
	}
	groups := got.Groups.Elements()
	if len(groups) != 1 || groups[0].(types.String).ValueString() != "engineers" {
		t.Errorf("groups = %v, want [engineers] from the update response", groups)
	}
}

// TestIdpUserResource_UpdateChangesPasswordOn200 covers the Gravitino 2.0.0
// endpoint: PUT /idp/users/{user}/password with `newPassword`.
func TestIdpUserResource_UpdateChangesPasswordOn200(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   string
	)

	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpUserUpdateResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-5678", true)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodPut {
		t.Errorf("expected PUT, got %s", gotMethod)
	}
	if gotPath != "/api/idp/users/alice/password" {
		t.Errorf("expected path /api/idp/users/alice/password, got %s", gotPath)
	}
	assertJSONEquals(t, gotBody, idpChangeUserPasswordV2RequestExample)

	got := idpUserState(t, resp.State)
	if got.Password.ValueString() != "Passw0rd-5678" {
		t.Errorf("password = %q, want Passw0rd-5678", got.Password.ValueString())
	}
}

// TestIdpUserResource_UpdateSelfServicePasswordSendsOldPassword covers the
// oldPassword a non-admin user passes when changing their own password.
func TestIdpUserResource_UpdateSelfServicePasswordSendsOldPassword(t *testing.T) {
	var gotBody string

	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpUserUpdateResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-5678", true)
	plan.OldPassword = types.StringValue("Passw0rd-1234")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	assertJSONEquals(t, gotBody, idpChangeOwnPasswordV2RequestExample)

	got := idpUserState(t, resp.State)
	if got.OldPassword.ValueString() != "Passw0rd-1234" {
		t.Errorf("old_password = %q, want it kept in state", got.OldPassword.ValueString())
	}
}

// TestIdpUserResource_UpdateRejectsOldPasswordOn130 asserts the self-service
// field is refused with a version diagnostic on Gravitino 1.3.x.
func TestIdpUserResource_UpdateRejectsOldPasswordOn130(t *testing.T) {
	var called bool

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code": 1001, "type": "RuntimeException", "message": "must not be called"}`))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-5678", true)
	plan.OldPassword = types.StringValue("Passw0rd-1234")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	detail := resp.Diagnostics[0].Summary() + ": " + resp.Diagnostics[0].Detail()
	for _, want := range []string{"2.0.0", "1.3.0"} {
		if !strings.Contains(detail, want) {
			t.Errorf("diagnostics must mention %q, got: %s", want, detail)
		}
	}
	if called {
		t.Error("the update must not reach the API")
	}
}

// TestIdpUserResource_UpdateEnabledOn200 toggles the flag through
// PUT /idp/users/{user}/enabled.
func TestIdpUserResource_UpdateEnabledOn200(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   string
	)

	r := newIdpUserResourceWithVersion(t, "2.0.0", func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpDisabledUserUpdateResponseV2Example))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-1234", false)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodPut {
		t.Errorf("expected PUT, got %s", gotMethod)
	}
	if gotPath != "/api/idp/users/alice/enabled" {
		t.Errorf("expected path /api/idp/users/alice/enabled, got %s", gotPath)
	}
	assertJSONEquals(t, gotBody, idpUpdateUserEnabledRequestExample)

	got := idpUserState(t, resp.State)
	if got.Enabled.IsNull() || got.Enabled.IsUnknown() || got.Enabled.ValueBool() {
		t.Errorf("enabled = %v, want a known false", got.Enabled)
	}
}

// TestIdpUserResource_UpdateEnabledRejectsOn130 asserts the flag cannot be
// toggled on an older server.
func TestIdpUserResource_UpdateEnabledRejectsOn130(t *testing.T) {
	var called bool

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code": 1001, "type": "RuntimeException", "message": "must not be called"}`))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)
	plan := idpUserModel("alice", "Passw0rd-1234", false)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "2.0.0") {
		t.Errorf("diagnostics = %v, want Gravitino 2.0.0", resp.Diagnostics)
	}
	if called {
		t.Error("the update must not reach the API")
	}
}

func TestIdpUserResource_UpdateWithoutPasswordChange(t *testing.T) {
	var called bool

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code": 1001, "type": "RuntimeException", "message": "must not be called"}`))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)

	state := idpUserModel("alice", "Passw0rd-1234", true)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: idpUserRaw(t, s, state)},
		State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if called {
		t.Error("unchanged attributes must not trigger a request")
	}
}

func TestIdpUserResource_Delete(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
	)

	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(idpRemoveResponseExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	state := idpUserModel("alice", "Passw0rd-1234", true)

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodDelete {
		t.Errorf("expected DELETE, got %s", gotMethod)
	}
	if gotPath != "/api/idp/users/alice" {
		t.Errorf("expected path /api/idp/users/alice, got %s", gotPath)
	}
}

func TestIdpUserResource_DeleteNotFoundIsSuccess(t *testing.T) {
	r := newIdpUserResourceWithServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(idpUserNotFoundExample))
	})

	ctx := context.Background()
	s := idpUserSchema(t, r)
	state := idpUserModel("alice", "Passw0rd-1234", true)

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: idpUserRaw(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("deleting an already deleted user must succeed: %v", resp.Diagnostics)
	}
}

func TestIdpUserResource_ImportState(t *testing.T) {
	r := New().(resource.ResourceWithImportState)

	ctx := context.Background()
	s := idpUserSchema(t, New())

	nullRaw := idpUserRaw(t, s, IdpUserResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringNull(),
		Password:    types.StringNull(),
		OldPassword: types.StringNull(),
		Enabled:     types.BoolNull(),
		Groups:      types.SetNull(types.StringType),
	})
	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "alice"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var name types.String
	if diags := resp.State.GetAttribute(ctx, path.Root("name"), &name); diags.HasError() {
		t.Fatalf("failed to read imported name: %v", diags)
	}
	if name.ValueString() != "alice" {
		t.Errorf("imported name = %q, want alice", name.ValueString())
	}
}

func TestIdpUserResource_ImportState_Invalid(t *testing.T) {
	r := New().(resource.ResourceWithImportState)

	for _, id := range []string{"", "bad:name"} {
		t.Run(id, func(t *testing.T) {
			ctx := context.Background()
			s := idpUserSchema(t, New())

			nullRaw := idpUserRaw(t, s, IdpUserResourceModel{
				ID:          types.StringNull(),
				Name:        types.StringNull(),
				Password:    types.StringNull(),
				OldPassword: types.StringNull(),
				Enabled:     types.BoolNull(),
				Groups:      types.SetNull(types.StringType),
			})
			resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error diagnostic for import identifier %q", id)
			}
		})
	}
}

// TestIdpUserDTOsMatchSpec guards the client DTOs against the spec examples.
func TestIdpUserDTOsMatchSpec(t *testing.T) {
	var addRequest models.IdpAddUserRequest
	if err := json.Unmarshal([]byte(idpAddUserRequestExample), &addRequest); err != nil {
		t.Fatalf("failed to decode AddUserRequest example: %v", err)
	}
	if addRequest.User != "alice" || addRequest.Password != "Passw0rd-1234" {
		t.Errorf("unexpected AddUserRequest: %+v", addRequest)
	}

	var changeRequest models.IdpChangePasswordRequest
	if err := json.Unmarshal([]byte(idpChangePasswordRequestExample), &changeRequest); err != nil {
		t.Fatalf("failed to decode ChangePasswordRequest example: %v", err)
	}
	if changeRequest.Password != "Passw0rd-5678" {
		t.Errorf("unexpected ChangePasswordRequest: %+v", changeRequest)
	}

	var addResponse models.IdpUserResponse
	if err := json.Unmarshal([]byte(idpAddUserResponseExample), &addResponse); err != nil {
		t.Fatalf("failed to decode IdpUserAddResponse example: %v", err)
	}
	if addResponse.Code != 0 || addResponse.User.Name != "alice" || len(addResponse.User.Groups) != 0 {
		t.Errorf("unexpected IdpUserAddResponse: %+v", addResponse)
	}

	var getResponse models.IdpUserResponse
	if err := json.Unmarshal([]byte(idpUserGetResponseExample), &getResponse); err != nil {
		t.Fatalf("failed to decode IdpUserGetResponse example: %v", err)
	}
	if getResponse.User.Name != "alice" || len(getResponse.User.Groups) != 1 || getResponse.User.Groups[0] != "engineers" {
		t.Errorf("unexpected IdpUserGetResponse: %+v", getResponse)
	}
}

// TestIdpUserDTOsMatchV2Spec guards the Gravitino 2.0.0 DTOs against the v2
// spec examples: the renamed password fields, the enabled body and the enabled
// flag on IdpUser.
func TestIdpUserDTOsMatchV2Spec(t *testing.T) {
	var ownChange models.IdpChangePasswordV2Request
	if err := json.Unmarshal([]byte(idpChangeOwnPasswordV2RequestExample), &ownChange); err != nil {
		t.Fatalf("failed to decode ChangeOwnUserPasswordRequest example: %v", err)
	}
	if ownChange.NewPassword != "Passw0rd-5678" || ownChange.OldPassword != "Passw0rd-1234" {
		t.Errorf("unexpected ChangePasswordRequest (own): %+v", ownChange)
	}

	var adminReset models.IdpChangePasswordV2Request
	if err := json.Unmarshal([]byte(idpChangeUserPasswordV2RequestExample), &adminReset); err != nil {
		t.Fatalf("failed to decode ChangeUserPasswordRequest example: %v", err)
	}
	if adminReset.NewPassword != "Passw0rd-5678" || adminReset.OldPassword != "" {
		t.Errorf("unexpected ChangePasswordRequest (service admin): %+v", adminReset)
	}

	var enabledRequest models.IdpUpdateUserEnabledRequest
	if err := json.Unmarshal([]byte(idpUpdateUserEnabledRequestExample), &enabledRequest); err != nil {
		t.Fatalf("failed to decode UpdateUserEnabledRequest example: %v", err)
	}
	if enabledRequest.Enabled {
		t.Errorf("unexpected UpdateUserEnabledRequest: %+v", enabledRequest)
	}

	var getResponse models.IdpUserResponse
	if err := json.Unmarshal([]byte(idpUserGetResponseV2Example), &getResponse); err != nil {
		t.Fatalf("failed to decode IdpUserGetResponse (2.0.0) example: %v", err)
	}
	if getResponse.User.Name != "alice" || !getResponse.User.IsEnabled() {
		t.Errorf("unexpected IdpUserGetResponse (2.0.0): %+v", getResponse)
	}

	var disabledResponse models.IdpUserResponse
	if err := json.Unmarshal([]byte(idpDisabledUserGetResponseV2Example), &disabledResponse); err != nil {
		t.Fatalf("failed to decode the disabled IdpUserGetResponse example: %v", err)
	}
	if disabledResponse.User.IsEnabled() {
		t.Errorf("unexpected disabled IdpUserGetResponse: %+v", disabledResponse)
	}

	// A v1.3.x response has no enabled field; it must mean "enabled".
	var legacyResponse models.IdpUserResponse
	if err := json.Unmarshal([]byte(idpUserGetResponseExample), &legacyResponse); err != nil {
		t.Fatalf("failed to decode the 1.3.x IdpUserGetResponse example: %v", err)
	}
	if legacyResponse.User.Enabled != nil || !legacyResponse.User.IsEnabled() {
		t.Errorf("a missing enabled flag must default to true, got %+v", legacyResponse.User)
	}
}
