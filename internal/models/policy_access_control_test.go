package models

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestPolicyAccessControlToTFSDKNormalizesPrivileges pins the response shape a
// real Gravitino 2.0.0 server sends: the privilege enum comes back in lowercase
// even though the schema plans and validates the canonical uppercase form.
func TestPolicyAccessControlToTFSDKNormalizesPrivileges(t *testing.T) {
	content := &AccessControlContent{
		Privileges:      []string{"select_table", "use_ontology"},
		ApplicableRoles: []string{"analyst"},
	}

	object, diags := PolicyAccessControlToTFSDK(context.Background(), content, types.ObjectNull(PolicyAccessControlAttrTypes()))
	if diags.HasError() {
		t.Fatalf("PolicyAccessControlToTFSDK() diagnostics = %v", diags)
	}

	privileges := object.Attributes()["privileges"].(types.Set)
	got := make(map[string]bool, len(privileges.Elements()))
	for _, element := range privileges.Elements() {
		got[element.(types.String).ValueString()] = true
	}

	for _, want := range []string{"SELECT_TABLE", "USE_ONTOLOGY"} {
		if !got[want] {
			t.Fatalf("privileges = %v, want %q in the canonical uppercase form", got, want)
		}
	}
}
