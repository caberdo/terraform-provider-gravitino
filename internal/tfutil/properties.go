package tfutil

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

// MaskedPropertyValue is the placeholder Gravitino 2.0.0 returns instead of a
// hidden property's value (for example a credential). The value is not the
// configured one, so it must never be written to state.
const MaskedPropertyValue = "******"

// IsMaskedPropertyValue reports whether value is Gravitino's mask placeholder.
func IsMaskedPropertyValue(value string) bool {
	return value == MaskedPropertyValue
}

// UnexposedProperties returns, sorted, the keys of configured whose value the
// server did not echo: keys the response omits (Gravitino 2.0.0 omits reserved
// and hidden properties from API responses) and keys whose server value is the
// mask placeholder.
func UnexposedProperties(configured, server map[string]string) []string {
	keys := make([]string, 0, len(configured))
	for key := range configured {
		value, ok := server[key]
		if !ok || IsMaskedPropertyValue(value) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// AppendUnexposedPropertyWarning appends at most one warning when Gravitino did
// not return the configured value of one or more properties. It is the single
// diagnostic the provider emits for this case: the merge keeps the configured
// value in state, so the warning explains why the value the server reports
// differs instead of failing the apply.
func AppendUnexposedPropertyWarning(diags *diag.Diagnostics, attribute path.Path, entity string, configured, server map[string]string) {
	keys := UnexposedProperties(configured, server)
	if len(keys) == 0 {
		return
	}

	noun := "property"
	if len(keys) > 1 {
		noun = "properties"
	}
	diags.AddAttributeWarning(
		attribute,
		"Gravitino omitted or masked configured property values",
		fmt.Sprintf(
			"The server did not return the configured value of %s %s for %s. Terraform keeps the configured value in state, so this is not a diff, but a change made outside Terraform to these keys is not detected. Gravitino 2.0.0 omits reserved and hidden properties from API responses and masks other hidden properties as %q (credentials, for example).",
			noun,
			strings.Join(keys, ", "),
			entity,
			MaskedPropertyValue,
		),
	)
}
