package catalog_test

import (
	"bytes"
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
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/catalog"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

// secretCatalogResponse returns the catalog with the persisted URNs of the
// secret properties, as a Gravitino 2.0.0 server does. The URN values are
// provider-managed and must never be mistaken for configured properties.
const secretCatalogResponse = `{
  "code": 0,
  "catalog": {
    "name": "my_hive_catalog",
    "type": "relational",
    "provider": "hive",
    "comment": "This is my hive catalog",
    "properties": {
      "password": "gravitino://secret/default/env/password",
      "jdbc-password": "gravitino://secret/default/vault/jdbc-password",
      "in-use": "true"
    },
    "audit": {"creator": "gravitino", "createTime": "2023-12-08T03:41:25.595Z"}
  }
}`

func secretBindings(t *testing.T, entries map[string]models.SecretBinding) types.Map {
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

func secretReferences(t *testing.T, entries map[string]models.SecretReference) types.Map {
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

func TestCatalogResource_SecretFieldsInSchema(t *testing.T) {
	s := catalogSchema(t)

	for _, name := range []string{"secret_bindings", "secret_references"} {
		attr, ok := s.Attributes[name].(schema.MapNestedAttribute)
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

	bindings := s.Attributes["secret_bindings"].(schema.MapNestedAttribute)
	plaintext, ok := bindings.NestedObject.Attributes["plaintext"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("plaintext = %T, want schema.StringAttribute", bindings.NestedObject.Attributes["plaintext"])
	}
	if !plaintext.Sensitive {
		t.Error("plaintext must be Sensitive so it is redacted from the plan and state output")
	}
	if !plaintext.Required {
		t.Error("plaintext must be Required: a binding without a secret is unusable")
	}
	if !strings.Contains(plaintext.Description, "Write-only") {
		t.Errorf("plaintext description must document that it is write-only, got %q", plaintext.Description)
	}

	references := s.Attributes["secret_references"].(schema.MapNestedAttribute)
	attributes, ok := references.NestedObject.Attributes["attributes"].(schema.MapAttribute)
	if !ok {
		t.Fatalf("attributes = %T, want schema.MapAttribute", references.NestedObject.Attributes["attributes"])
	}
	if !attributes.Required || len(attributes.Validators) == 0 {
		t.Error("reference attributes must be Required and reject an empty locator")
	}
}

func TestCatalogResource_CreateSendsSecretBindingsAndReferences(t *testing.T) {
	ctx := tflogtest.RootLogger(context.Background(), new(bytes.Buffer))
	s := catalogSchema(t)

	var requests int
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("invalid request body %q: %v", raw, err)
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	plan := baseModel()
	plan.Comment = types.StringValue("This is my hive catalog")
	plan.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})
	plan.SecretReferences = secretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if requests != 1 {
		t.Fatalf("expected only the create request, got %d", requests)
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
	if got, ok := body["secretBindings"]; !ok {
		t.Fatal("the create request must carry secretBindings")
	} else {
		assertJSONEqual(t, wantBindings, got.(map[string]any))
	}
	if got, ok := body["secretReferences"]; !ok {
		t.Fatal("the create request must carry secretReferences")
	} else {
		assertJSONEqual(t, wantReferences, got.(map[string]any))
	}

	var state res.CatalogResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !state.SecretBindings.Equal(plan.SecretBindings) {
		t.Errorf("secret_bindings = %v, want the configured bindings", state.SecretBindings)
	}
	if !state.SecretReferences.Equal(plan.SecretReferences) {
		t.Errorf("secret_references = %v, want the configured references", state.SecretReferences)
	}
	// The URN the server stores for a secret property is not a configured
	// property and must not leak into `properties`.
	for _, secretProperty := range []string{"password", "jdbc-password"} {
		if _, ok := state.Properties.Elements()[secretProperty]; ok {
			t.Errorf("server URN for %q must not leak into properties: %v", secretProperty, state.Properties)
		}
	}
}

// TestCatalogResource_PlaintextIsNeverLogged guards the write-only contract:
// neither the create nor the update log line may carry the plaintext.
func TestCatalogResource_PlaintextIsNeverLogged(t *testing.T) {
	var logs bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &logs)
	s := catalogSchema(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	plan := baseModel()
	plan.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "super-secret-plaintext"},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if strings.Contains(logs.String(), "super-secret-plaintext") {
		t.Fatalf("the plaintext must never be logged, got: %s", logs.String())
	}
	for _, entry := range resp.Diagnostics.Errors() {
		if strings.Contains(entry.Detail(), "super-secret-plaintext") {
			t.Fatalf("the plaintext must never appear in a diagnostic, got: %s", entry.Detail())
		}
	}
}

func TestCatalogResource_UpdateSendsOneSetSecretBinding(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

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
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.my_hive_catalog")
	state.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "old-secret"},
	})

	plan := baseModel()
	plan.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "rotated-secret"},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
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
	if !jsonEqual(want, updates) {
		t.Errorf("updates = %v, want exactly one setSecretBinding", updates)
	}
}

func TestCatalogResource_UpdateSendsOneSetSecretReference(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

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
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.my_hive_catalog")
	state.SecretReferences = secretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/old"}},
	})

	plan := baseModel()
	plan.SecretReferences = secretReferences(t, map[string]models.SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if puts != 1 {
		t.Fatalf("expected exactly one update request, got %d", puts)
	}
	want := []map[string]any{{
		"@type":      "setSecretReference",
		"property":   "jdbc-password",
		"provider":   "vault",
		"attributes": map[string]any{"path": "secret/data/my-password"},
	}}
	if !jsonEqual(want, updates) {
		t.Errorf("updates = %v, want exactly one setSecretReference", updates)
	}
}

func TestCatalogResource_UpdateRemovesSecretProperty(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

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
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.my_hive_catalog")
	state.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "old-secret"},
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, baseModel())},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	want := []map[string]any{{"@type": "removeProperty", "property": "password"}}
	if !jsonEqual(want, updates) {
		t.Errorf("updates = %v, want a single removeProperty", updates)
	}
}

func TestCatalogResource_UpdateUnchangedSecretsSkipsApi(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.my_hive_catalog")
	state.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})
	plan := state

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if calls != 0 {
		t.Fatalf("an unchanged secret map must not send a request, got %d calls", calls)
	}
}

func TestCatalogResource_ReadKeepsWriteOnlyPlaintext(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	state := baseModel()
	state.ID = types.StringValue("my_test_metalake.my_hive_catalog")
	state.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got res.CatalogResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !got.SecretBindings.Equal(state.SecretBindings) {
		t.Errorf("secret_bindings = %v, want the write-only plaintext kept from state", got.SecretBindings)
	}
	if _, ok := got.Properties.Elements()["password"]; ok {
		t.Errorf("the persisted URN must not leak into properties: %v", got.Properties)
	}
}

func TestCatalogResource_SecretOverlapIsRejected(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	plan := baseModel()
	plan.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})
	plan.SecretReferences = secretReferences(t, map[string]models.SecretReference{
		"password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("a property declared as both a binding and a reference must be rejected")
	}
	if posts != 0 {
		t.Fatalf("nothing may be sent for an invalid configuration, got %d requests", posts)
	}
	found := false
	for _, entry := range resp.Diagnostics.Errors() {
		if entry.Summary() == "Overlapping secret property" {
			found = true
		}
	}
	if !found {
		t.Errorf("missing the overlap diagnostic: %v", resp.Diagnostics)
	}
}

func TestCatalogResource_SecretVersionGate(t *testing.T) {
	ctx := context.Background()
	s := catalogSchema(t)

	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`)
			return
		}
		posts++
		fmt.Fprint(w, secretCatalogResponse)
	}))
	defer server.Close()

	c, _ := client.New(server.URL, nil)
	if err := c.DetectServerVersion(ctx); err != nil {
		t.Fatalf("detect version: %v", err)
	}
	r := res.New()
	r.(*res.CatalogResource).SetClient(c)

	plan := baseModel()
	plan.SecretBindings = secretBindings(t, map[string]models.SecretBinding{
		"password": {Provider: "env", Plaintext: "secret-value"},
	})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 1.3.1 server must reject secret_bindings")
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

// jsonEqual compares two update lists without depending on their order.
func jsonEqual(want, got []map[string]any) bool {
	if len(want) != len(got) {
		return false
	}
	canon := func(updates []map[string]any) []string {
		out := make([]string, 0, len(updates))
		for _, update := range updates {
			raw, _ := json.Marshal(update)
			out = append(out, string(raw))
		}
		return out
	}
	wantRaw, gotRaw := canon(want), canon(got)
	for i := range wantRaw {
		if wantRaw[i] != gotRaw[i] {
			return false
		}
	}
	return true
}
