package models

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// SecretBindingTFSDK is the Terraform model of one `secret_bindings` entry.
type SecretBindingTFSDK struct {
	Provider  types.String `tfsdk:"provider"`
	Plaintext types.String `tfsdk:"plaintext"`
}

// SecretReferenceTFSDK is the Terraform model of one `secret_references` entry.
type SecretReferenceTFSDK struct {
	Provider   types.String `tfsdk:"provider"`
	Attributes types.Map    `tfsdk:"attributes"`
}

// SecretBindingAttrTypes describes one `secret_bindings` entry.
var SecretBindingAttrTypes = map[string]attr.Type{
	"provider":  types.StringType,
	"plaintext": types.StringType,
}

// SecretReferenceAttrTypes describes one `secret_references` entry.
var SecretReferenceAttrTypes = map[string]attr.Type{
	"provider":   types.StringType,
	"attributes": types.MapType{ElemType: types.StringType},
}

// SecretBindingType is the element type of the `secret_bindings` map.
func SecretBindingType() attr.Type {
	return types.ObjectType{AttrTypes: SecretBindingAttrTypes}
}

// SecretReferenceType is the element type of the `secret_references` map.
func SecretReferenceType() attr.Type {
	return types.ObjectType{AttrTypes: SecretReferenceAttrTypes}
}

// SecretBindingsFromTF converts a `secret_bindings` map into the API shape. A
// null or unknown map yields an empty (non-nil) map. The caller must not call
// this for a map with unknown elements: SecretMapsKnown guards that.
func SecretBindingsFromTF(ctx context.Context, value types.Map, diags *diag.Diagnostics) map[string]SecretBinding {
	result := make(map[string]SecretBinding)
	if value.IsNull() || value.IsUnknown() {
		return result
	}

	var entries map[string]SecretBindingTFSDK
	diags.Append(value.ElementsAs(ctx, &entries, false)...)
	if diags.HasError() {
		return result
	}
	for property, entry := range entries {
		result[property] = SecretBinding{
			Provider:  entry.Provider.ValueString(),
			Plaintext: entry.Plaintext.ValueString(),
		}
	}
	return result
}

// SecretReferencesFromTF converts a `secret_references` map into the API shape.
// A null or unknown map yields an empty (non-nil) map. The caller must not call
// this for a map with unknown elements: SecretMapsKnown guards that.
func SecretReferencesFromTF(ctx context.Context, value types.Map, diags *diag.Diagnostics) map[string]SecretReference {
	result := make(map[string]SecretReference)
	if value.IsNull() || value.IsUnknown() {
		return result
	}

	var entries map[string]SecretReferenceTFSDK
	diags.Append(value.ElementsAs(ctx, &entries, false)...)
	if diags.HasError() {
		return result
	}
	for property, entry := range entries {
		attributes := make(map[string]string, len(entry.Attributes.Elements()))
		if !entry.Attributes.IsNull() && !entry.Attributes.IsUnknown() {
			diags.Append(entry.Attributes.ElementsAs(ctx, &attributes, false)...)
			if diags.HasError() {
				return result
			}
		}
		result[property] = SecretReference{
			Provider:   entry.Provider.ValueString(),
			Attributes: attributes,
		}
	}
	return result
}

// SecretMapsKnown reports whether every value of the given maps is known. A
// null map counts as known (it configures nothing); an unknown map or an entry
// with an unknown member does not, because such a block is only resolved during
// apply and must not be diffed.
func SecretMapsKnown(values ...types.Map) bool {
	for _, value := range values {
		if value.IsUnknown() {
			return false
		}
		if value.IsNull() {
			continue
		}
		for _, element := range value.Elements() {
			object, ok := element.(types.Object)
			if !ok || object.IsUnknown() {
				return false
			}
			for _, attribute := range object.Attributes() {
				if attribute.IsUnknown() {
					return false
				}
			}
		}
	}
	return true
}

// SecretPropertyNames returns the property names a Terraform model declares as
// secret bindings or references. Their server value is a provider-managed URN,
// not a configured property value, so the resource merges must keep them out of
// the `properties` attribute.
func SecretPropertyNames(bindings, references types.Map) map[string]struct{} {
	names := make(map[string]struct{})
	for _, value := range []types.Map{bindings, references} {
		if value.IsNull() || value.IsUnknown() {
			continue
		}
		for name := range value.Elements() {
			names[name] = struct{}{}
		}
	}
	return names
}

// CheckSecretOverlap returns an error when a property is declared in both
// secret_bindings and secret_references. The API requires exactly one secret
// source per property, and silently dropping one side would leave the
// configuration claiming something the provider never sends.
func CheckSecretOverlap(bindings, references types.Map) error {
	if bindings.IsNull() || bindings.IsUnknown() || references.IsNull() || references.IsUnknown() {
		return nil
	}
	overlapping := make([]string, 0)
	for name := range bindings.Elements() {
		if _, ok := references.Elements()[name]; ok {
			overlapping = append(overlapping, name)
		}
	}
	if len(overlapping) == 0 {
		return nil
	}
	sort.Strings(overlapping)
	return fmt.Errorf("property key(s) %s are declared in both secret_bindings and secret_references; the API requires exactly one secret source per property",
		strings.Join(overlapping, ", "))
}
