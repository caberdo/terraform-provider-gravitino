package schema_test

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
	resourceschema "github.com/gravitino/terraform-provider-gravitino/internal/resources/schema"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// secretSchemaResponse is the shape a Gravitino 2.0.0 server returns for a
// schema with one secret property: the property maps to the persisted URN, never
// to the plaintext.
const secretSchemaResponse = `{
	"code": 0,
	"schema": {
		"name": "my_hive_schema",
		"comment": "This is my Hive schema",
		"properties": {
			"env": "dev",
			"password": "gravitino://secret/default/env/password"
		},
		"audit": {
			"creator": "gravitino",
			"createTime": "2023-12-08T08:37:43.531Z"
		}
	}
}`

func schemaSecretBindings(t *testing.T, entries map[string]models.SecretBinding) types.Map {
	t.Helper()
	values := make(map[string]attr.Value, len(entries))
	for property, binding := range entries {
		values[property] = types.ObjectValueMust(models.SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue(binding.Provider),
			"plaintext": types.StringValue(binding.Plaintext),
		})
	}
	return types.MapValueMust(models.SecretBindingType(), values)
}

func schemaSecretReferences(t *testing.T, entries map[string]models.SecretReference) types.Map {
	t.Helper()
	values := make(map[string]attr.Value, len(entries))
	for property, reference := range entries {
		attributes := make(map[string]attr.Value, len(reference.Attributes))
		for key, value := range reference.Attributes {
			attributes[key] = types.StringValue(value)
		}
		values[property] = types.ObjectValueMust(models.SecretReferenceAttrTypes, map[string]attr.Value{
			"provider":   types.StringValue(reference.Provider),
			"attributes": types.MapValueMust(types.StringType, attributes),
		})
	}
	return types.MapValueMust(models.SecretReferenceType(), values)
}

func TestSchemaResource_SecretFieldsInSchema(t *testing.T) {
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	for _, name := range []string{"secret_bindings", "secret_references"} {
		attr, ok := s.Attributes[name].(resourceSchema.MapNestedAttribute)
		if !ok {
			t.Fatalf("%s = %T, want schema.MapNestedAttribute", name, s.Attributes[name])
		}
		if !attr.Optional || attr.Required || attr.Computed {
			t.Errorf("%s must be Optional only, got required=%t optional=%t computed=%t", name, attr.Required, attr.Optional, attr.Computed)
		}
		if !strings.Contains(attr.Description, "Requires Gravitino >= 2.0.0") {
			t.Errorf("%s description must name the required version, got %q", name, attr.Description)
		}
	}

	plaintext := s.Attributes["secret_bindings"].(resourceSchema.MapNestedAttribute).NestedObject.Attributes["plaintext"].(resourceSchema.StringAttribute)
	if !plaintext.Sensitive || !plaintext.Required {
		t.Errorf("plaintext must be a Required Sensitive attribute, got sensitive=%t required=%t", plaintext.Sensitive, plaintext.Required)
	}
}

func TestSchemaResource_CreateSendsSecretBindingsAndReferences(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("invalid request body %q: %v", raw, err)
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	r := unitSchemaResource(t, server.URL)

	plan := unitSchemaModel(t, s, "This is my Hive schema", map[string]string{"env": "dev"})
	plan.SecretBindings = schemaSecretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})
	plan.SecretReferences = schemaSecretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: unitSchemaValue(t, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	wantBindings := map[string]any{
		"password": map[string]any{"provider": "env", "plaintext": "secret-value"},
	}
	wantReferences := map[string]any{
		"jdbc-password": map[string]any{
			"provider":   "vault",
			"attributes": map[string]any{"path": "secret/data/my-password"},
		},
	}
	assertSchemaJSONEqual(t, wantBindings, body["secretBindings"].(map[string]any))
	assertSchemaJSONEqual(t, wantReferences, body["secretReferences"].(map[string]any))

	var state resourceschema.SchemaResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !state.SecretBindings.Equal(plan.SecretBindings) || !state.SecretReferences.Equal(plan.SecretReferences) {
		t.Errorf("secret maps = %v / %v, want the configured maps", state.SecretBindings, state.SecretReferences)
	}
	if _, ok := state.Properties.Elements()["password"]; ok {
		t.Errorf("the persisted URN must not leak into properties: %v", state.Properties)
	}
}

func TestSchemaResource_UpdateSendsOneSetSecretBinding(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	var updates []map[string]any
	puts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			puts++
			var body struct {
				Updates []map[string]any `json:"updates"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			updates = body.Updates
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	r := unitSchemaResource(t, server.URL)

	state := unitSchemaModel(t, s, "This is my Hive schema", map[string]string{"env": "dev"})
	state.SecretBindings = schemaSecretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "old-secret"},
	})

	plan := unitSchemaModel(t, s, "This is my Hive schema", map[string]string{"env": "dev"})
	plan.SecretBindings = schemaSecretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "rotated-secret"},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: unitSchemaValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: unitSchemaValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if puts != 1 {
		t.Fatalf("expected exactly one update request, got %d", puts)
	}
	want := []map[string]any{{
		"@type":     "setSecretBinding",
		"property":  "password",
		"provider":  "env",
		"plaintext": "rotated-secret",
	}}
	if !schemaUpdatesEqual(want, updates) {
		t.Errorf("updates = %v, want exactly one setSecretBinding", updates)
	}
}

func TestSchemaResource_UpdateSendsOneSetSecretReference(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	var updates []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body struct {
				Updates []map[string]any `json:"updates"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			updates = body.Updates
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	r := unitSchemaResource(t, server.URL)

	state := unitSchemaModel(t, s, "This is my Hive schema", nil)
	state.SecretReferences = schemaSecretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/old"}},
	})

	plan := unitSchemaModel(t, s, "This is my Hive schema", nil)
	plan.SecretReferences = schemaSecretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: unitSchemaValue(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: unitSchemaValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	want := []map[string]any{{
		"@type":      "setSecretReference",
		"property":   "jdbc-password",
		"provider":   "vault",
		"attributes": map[string]any{"path": "secret/data/my-password"},
	}}
	if !schemaUpdatesEqual(want, updates) {
		t.Errorf("updates = %v, want exactly one setSecretReference", updates)
	}
}

func TestSchemaResource_UpdateRemovesSecretProperty(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	var updates []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body struct {
				Updates []map[string]any `json:"updates"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			updates = body.Updates
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	r := unitSchemaResource(t, server.URL)

	state := unitSchemaModel(t, s, "This is my Hive schema", nil)
	state.SecretBindings = schemaSecretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "old-secret"},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: unitSchemaValue(t, s, unitSchemaModel(t, s, "This is my Hive schema", nil))},
		State: tfsdk.State{Schema: s, Raw: unitSchemaValue(t, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	want := []map[string]any{{"@type": "removeProperty", "property": "password"}}
	if !schemaUpdatesEqual(want, updates) {
		t.Errorf("updates = %v, want a single removeProperty", updates)
	}
}

func TestSchemaResource_ReadKeepsPlaintextAndFiltersUrn(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	r := unitSchemaResource(t, server.URL)

	state := unitSchemaModel(t, s, "This is my Hive schema", map[string]string{"env": "dev"})
	state.SecretBindings = schemaSecretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: unitSchemaValue(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: unitSchemaValue(t, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got resourceschema.SchemaResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !got.SecretBindings.Equal(state.SecretBindings) {
		t.Errorf("secret_bindings = %v, want the write-only plaintext kept from state", got.SecretBindings)
	}
	if _, ok := got.Properties.Elements()["password"]; ok {
		t.Errorf("the persisted URN must not leak into properties: %v", got.Properties)
	}
	if value, ok := got.Properties.Elements()["env"].(types.String); !ok || value.ValueString() != "dev" {
		t.Errorf("ordinary properties must still refresh, got %v", got.Properties)
	}
}

func TestSchemaResource_SecretVersionGate(t *testing.T) {
	ctx := context.Background()
	s := unitSchemaSchema(t, resourceschema.NewSchemaResource())

	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`)
			return
		}
		posts++
		fmt.Fprint(w, secretSchemaResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	if err := c.DetectServerVersion(ctx); err != nil {
		t.Fatalf("detect version: %v", err)
	}
	r := resourceschema.NewSchemaResource().(*resourceschema.SchemaResource)
	r.SetClient(c)

	plan := unitSchemaModel(t, s, "This is my Hive schema", nil)
	plan.SecretReferences = schemaSecretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/p"}},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: unitSchemaValue(t, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 1.3.1 server must reject secret_references")
	}
	if posts != 0 {
		t.Fatalf("the create must not be sent, got %d requests", posts)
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

func assertSchemaJSONEqual(t *testing.T, want, got map[string]any) {
	t.Helper()
	wantRaw, _ := json.Marshal(want)
	gotRaw, _ := json.Marshal(got)
	if string(wantRaw) != string(gotRaw) {
		t.Errorf("payload = %s, want %s", gotRaw, wantRaw)
	}
}

func schemaUpdatesEqual(want, got []map[string]any) bool {
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		wantRaw, _ := json.Marshal(want[i])
		gotRaw, _ := json.Marshal(got[i])
		if string(wantRaw) != string(gotRaw) {
			return false
		}
	}
	return true
}
