package tfutil

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

func TestUnexposedProperties(t *testing.T) {
	configured := map[string]string{
		"echoed":     "one",
		"masked":     "secret",
		"omitted":    "two",
		"alsoMasked": "secret",
	}
	server := map[string]string{
		"echoed":     "one",
		"masked":     MaskedPropertyValue,
		"alsoMasked": MaskedPropertyValue,
		"serverOnly": "value",
	}

	got := UnexposedProperties(configured, server)
	want := []string{"alsoMasked", "masked", "omitted"}
	if len(got) != len(want) {
		t.Fatalf("UnexposedProperties = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("UnexposedProperties = %v, want %v (sorted)", got, want)
		}
	}

	if got := UnexposedProperties(nil, server); len(got) != 0 {
		t.Fatalf("UnexposedProperties(nil) = %v, want none", got)
	}
	allEchoed := map[string]string{"key": "value"}
	if got := UnexposedProperties(allEchoed, allEchoed); len(got) != 0 {
		t.Fatalf("UnexposedProperties(echoed) = %v, want none", got)
	}
}

func TestIsMaskedPropertyValue(t *testing.T) {
	if !IsMaskedPropertyValue("******") {
		t.Fatal("the Gravitino mask placeholder must be recognised")
	}
	for _, value := range []string{"", "secret", "*****", "*******"} {
		if IsMaskedPropertyValue(value) {
			t.Fatalf("IsMaskedPropertyValue(%q) = true, want false", value)
		}
	}
}

func TestAppendUnexposedPropertyWarning(t *testing.T) {
	var none diag.Diagnostics
	AppendUnexposedPropertyWarning(&none, path.Root("properties"), "catalog", map[string]string{"env": "dev"}, map[string]string{"env": "dev"})
	if len(none.Warnings()) != 0 || none.HasError() {
		t.Fatalf("an echoed property must not produce a diagnostic, got %v", none)
	}

	var diags diag.Diagnostics
	AppendUnexposedPropertyWarning(&diags, path.Root("properties"), "catalog",
		map[string]string{"region": "eu", "s3-secret-access-key": "secret"},
		map[string]string{"s3-secret-access-key": MaskedPropertyValue},
	)
	if diags.HasError() {
		t.Fatalf("the warning must not be an error: %v", diags)
	}
	warnings := diags.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("expected exactly one warning, got %d: %v", len(warnings), warnings)
	}
	detail := warnings[0].Detail()
	for _, want := range []string{"region", "s3-secret-access-key", "catalog", MaskedPropertyValue} {
		if !strings.Contains(detail, want) {
			t.Fatalf("warning detail %q must contain %q", detail, want)
		}
	}
	if warnings[0].Summary() != "Gravitino omitted or masked configured property values" {
		t.Fatalf("unexpected warning summary: %s", warnings[0].Summary())
	}
}
