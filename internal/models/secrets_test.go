package models

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The payloads below are copied literally from the v2.0.0 OpenAPI spec:
// secrets.yaml#/components/examples and the catalogs.yaml/schemas.yaml/
// filesets.yaml Set*SecretBindingRequest/Set*SecretReferenceRequest examples.

const (
	specSecretBindingUpdateBody = `{
		"@type": "setSecretBinding",
		"property": "password",
		"provider": "env",
		"plaintext": "secret-value"
	}`

	specSecretReferenceUpdateBody = `{
		"@type": "setSecretReference",
		"property": "password",
		"provider": "vault",
		"attributes": {
			"path": "secret/data/my-password"
		}
	}`

	specSecretProviderListBody = `{
		"code": 0,
		"providers": [
			{
				"name": "memory",
				"type": "memory"
			}
		]
	}`
)

func jsonMap(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return got
}

func specMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var want map[string]any
	if err := json.Unmarshal([]byte(raw), &want); err != nil {
		t.Fatalf("invalid spec payload: %v", err)
	}
	return want
}

func TestSetSecretBindingRequestsMatchSpec(t *testing.T) {
	binding := SecretBinding{Provider: "env", Plaintext: "secret-value"}
	want := specMap(t, specSecretBindingUpdateBody)

	cases := map[string]any{
		"catalog": NewSetCatalogSecretBindingRequest("password", binding),
		"schema":  NewSetSchemaSecretBindingRequest("password", binding),
		"fileset": NewSetFilesetSecretBindingRequest("password", binding),
	}
	for name, req := range cases {
		if got := jsonMap(t, req); !reflect.DeepEqual(got, want) {
			t.Errorf("%s setSecretBinding payload = %v, want %v", name, got, want)
		}
	}
}

func TestSetSecretReferenceRequestsMatchSpec(t *testing.T) {
	reference := SecretReference{
		Provider:   "vault",
		Attributes: map[string]string{"path": "secret/data/my-password"},
	}
	want := specMap(t, specSecretReferenceUpdateBody)

	cases := map[string]any{
		"catalog": NewSetCatalogSecretReferenceRequest("password", reference),
		"schema":  NewSetSchemaSecretReferenceRequest("password", reference),
		"fileset": NewSetFilesetSecretReferenceRequest("password", reference),
	}
	for name, req := range cases {
		got := jsonMap(t, req)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s setSecretReference payload = %v, want %v", name, got, want)
		}
	}
}

func TestCreateRequestsMarshalSecretBindingsAndReferences(t *testing.T) {
	bindings := map[string]SecretBinding{"password": {Provider: "env", Plaintext: "secret-value"}}
	references := map[string]SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	}

	requests := map[string]any{
		"catalog": CatalogCreateRequest{Name: "c", Type: "relational", SecretBindings: bindings, SecretReferences: references},
		"schema":  SchemaCreateRequest{Name: "s", SecretBindings: bindings, SecretReferences: references},
		"fileset": FilesetCreateRequest{Name: "f", SecretBindings: bindings, SecretReferences: references},
	}

	for name, req := range requests {
		got := jsonMap(t, req)
		wantBindings := map[string]any{
			"password": map[string]any{"provider": "env", "plaintext": "secret-value"},
		}
		wantReferences := map[string]any{
			"jdbc-password": map[string]any{
				"provider":   "vault",
				"attributes": map[string]any{"path": "secret/data/my-password"},
			},
		}
		if !reflect.DeepEqual(got["secretBindings"], wantBindings) {
			t.Errorf("%s secretBindings = %v, want %v", name, got["secretBindings"], wantBindings)
		}
		if !reflect.DeepEqual(got["secretReferences"], wantReferences) {
			t.Errorf("%s secretReferences = %v, want %v", name, got["secretReferences"], wantReferences)
		}
	}
}

func TestSecretProviderListResponseMatchesSpec(t *testing.T) {
	var got SecretProviderListResponse
	if err := json.Unmarshal([]byte(specSecretProviderListBody), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Code != 0 {
		t.Errorf("code = %d, want 0", got.Code)
	}
	want := []SecretProvider{{Name: "memory", Type: "memory"}}
	if !reflect.DeepEqual(got.Providers, want) {
		t.Errorf("providers = %v, want %v", got.Providers, want)
	}
}

func TestDiffSecretProperties(t *testing.T) {
	binding := SecretBinding{Provider: "env", Plaintext: "secret-value"}
	otherBinding := SecretBinding{Provider: "env", Plaintext: "rotated-value"}
	reference := SecretReference{Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}}
	otherReference := SecretReference{Provider: "vault", Attributes: map[string]string{"path": "secret/data/other"}}

	tests := []struct {
		name       string
		oldB, newB map[string]SecretBinding
		oldR, newR map[string]SecretReference
		want       []SecretUpdate
	}{
		{name: "nothing changes"},
		{
			name: "add a binding",
			newB: map[string]SecretBinding{"password": binding},
			want: []SecretUpdate{{Property: "password", Binding: &binding}},
		},
		{
			name: "rotate the plaintext",
			oldB: map[string]SecretBinding{"password": binding},
			newB: map[string]SecretBinding{"password": otherBinding},
			want: []SecretUpdate{{Property: "password", Binding: &otherBinding}},
		},
		{
			name: "change the provider",
			oldB: map[string]SecretBinding{"password": binding},
			newB: map[string]SecretBinding{"password": {Provider: "vault", Plaintext: "secret-value"}},
			want: []SecretUpdate{{Property: "password", Binding: &SecretBinding{Provider: "vault", Plaintext: "secret-value"}}},
		},
		{
			name: "remove a binding",
			oldB: map[string]SecretBinding{"password": binding},
			want: []SecretUpdate{{Property: "password"}},
		},
		{
			name: "add a reference",
			newR: map[string]SecretReference{"jdbc-password": reference},
			want: []SecretUpdate{{Property: "jdbc-password", Reference: &reference}},
		},
		{
			name: "change reference attributes",
			oldR: map[string]SecretReference{"jdbc-password": reference},
			newR: map[string]SecretReference{"jdbc-password": otherReference},
			want: []SecretUpdate{{Property: "jdbc-password", Reference: &otherReference}},
		},
		{
			name: "remove a reference",
			oldR: map[string]SecretReference{"jdbc-password": reference},
			want: []SecretUpdate{{Property: "jdbc-password"}},
		},
		{
			name: "switch a binding to a reference",
			oldB: map[string]SecretBinding{"password": binding},
			newR: map[string]SecretReference{"password": reference},
			want: []SecretUpdate{{Property: "password", Reference: &reference}},
		},
		{
			name: "switch a reference to a binding",
			oldR: map[string]SecretReference{"password": reference},
			newB: map[string]SecretBinding{"password": binding},
			want: []SecretUpdate{{Property: "password", Binding: &binding}},
		},
		{
			name: "changes are ordered by property",
			oldB: map[string]SecretBinding{"a": binding},
			newB: map[string]SecretBinding{"b": binding},
			newR: map[string]SecretReference{"c": reference},
			want: []SecretUpdate{
				{Property: "a"},
				{Property: "b", Binding: &binding},
				{Property: "c", Reference: &reference},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DiffSecretProperties(tc.oldB, tc.oldR, tc.newB, tc.newR)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("DiffSecretProperties() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestSecretMapsFromTF(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	bindings := types.MapValueMust(SecretBindingType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue("env"),
			"plaintext": types.StringValue("secret-value"),
		}),
	})
	references := types.MapValueMust(SecretReferenceType(), map[string]attr.Value{
		"jdbc-password": types.ObjectValueMust(SecretReferenceAttrTypes, map[string]attr.Value{
			"provider": types.StringValue("vault"),
			"attributes": types.MapValueMust(types.StringType, map[string]attr.Value{
				"path": types.StringValue("secret/data/my-password"),
			}),
		}),
	})

	gotBindings := SecretBindingsFromTF(ctx, bindings, &diags)
	gotReferences := SecretReferencesFromTF(ctx, references, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	wantBindings := map[string]SecretBinding{"password": {Provider: "env", Plaintext: "secret-value"}}
	if !reflect.DeepEqual(gotBindings, wantBindings) {
		t.Errorf("bindings = %v, want %v", gotBindings, wantBindings)
	}
	wantReferences := map[string]SecretReference{
		"jdbc-password": {Provider: "vault", Attributes: map[string]string{"path": "secret/data/my-password"}},
	}
	if !reflect.DeepEqual(gotReferences, wantReferences) {
		t.Errorf("references = %v, want %v", gotReferences, wantReferences)
	}

	// A null map is an empty set of secret properties, never an error.
	if got := SecretBindingsFromTF(ctx, types.MapNull(SecretBindingType()), &diags); len(got) != 0 {
		t.Errorf("null bindings = %v, want empty", got)
	}
	if diags.HasError() {
		t.Fatalf("a null map must not produce diagnostics: %v", diags)
	}
}

func TestSecretMapsKnown(t *testing.T) {
	known := types.MapValueMust(SecretBindingType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue("env"),
			"plaintext": types.StringValue("secret-value"),
		}),
	})
	unknownElement := types.MapValueMust(SecretBindingType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue("env"),
			"plaintext": types.StringUnknown(),
		}),
	})

	if !SecretMapsKnown(types.MapNull(SecretBindingType()), known) {
		t.Error("a null map and a fully known map must count as known")
	}
	if SecretMapsKnown(types.MapUnknown(SecretBindingType())) {
		t.Error("a wholly unknown map must not count as known")
	}
	if SecretMapsKnown(known, unknownElement) {
		t.Error("a map with an unknown element must not count as known")
	}
}

func TestCheckSecretOverlap(t *testing.T) {
	binding := types.MapValueMust(SecretBindingType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue("env"),
			"plaintext": types.StringValue("secret-value"),
		}),
	})
	reference := types.MapValueMust(SecretReferenceType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretReferenceAttrTypes, map[string]attr.Value{
			"provider":   types.StringValue("vault"),
			"attributes": types.MapValueMust(types.StringType, map[string]attr.Value{"path": types.StringValue("secret/data/p")}),
		}),
	})

	if err := CheckSecretOverlap(types.MapNull(SecretBindingType()), types.MapNull(SecretReferenceType())); err != nil {
		t.Errorf("null maps must not overlap, got %v", err)
	}
	if err := CheckSecretOverlap(binding, types.MapNull(SecretReferenceType())); err != nil {
		t.Errorf("a single secret source must be accepted, got %v", err)
	}
	err := CheckSecretOverlap(binding, reference)
	if err == nil {
		t.Fatal("a property declared in both maps must be rejected")
	}
	if !strings.Contains(err.Error(), "password") {
		t.Errorf("the diagnostic must name the property, got %v", err)
	}
}

func TestSecretPropertyNames(t *testing.T) {
	bindings := types.MapValueMust(SecretBindingType(), map[string]attr.Value{
		"password": types.ObjectValueMust(SecretBindingAttrTypes, map[string]attr.Value{
			"provider":  types.StringValue("env"),
			"plaintext": types.StringValue("secret-value"),
		}),
	})
	references := types.MapValueMust(SecretReferenceType(), map[string]attr.Value{
		"jdbc-password": types.ObjectValueMust(SecretReferenceAttrTypes, map[string]attr.Value{
			"provider":   types.StringValue("vault"),
			"attributes": types.MapValueMust(types.StringType, map[string]attr.Value{"path": types.StringValue("secret/data/p")}),
		}),
	})

	got := SecretPropertyNames(bindings, references)
	for _, name := range []string{"password", "jdbc-password"} {
		if _, ok := got[name]; !ok {
			t.Errorf("SecretPropertyNames() = %v, missing %q", got, name)
		}
	}
	if len(got) != 2 {
		t.Errorf("SecretPropertyNames() = %v, want exactly two keys", got)
	}
	if len(SecretPropertyNames(types.MapNull(SecretBindingType()), types.MapNull(SecretReferenceType()))) != 0 {
		t.Error("null maps must yield no property names")
	}
}
