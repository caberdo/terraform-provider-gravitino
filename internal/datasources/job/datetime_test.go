package job

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRFC3339Validator(t *testing.T) {
	tests := []struct {
		name      string
		value     types.String
		wantError bool
	}{
		{name: "null is not validated", value: types.StringNull()},
		{name: "unknown is not validated", value: types.StringUnknown()},
		{name: "UTC instant", value: types.StringValue("2026-08-18T00:00:00Z")},
		{name: "offset instant", value: types.StringValue("2026-08-18T00:00:00+02:00")},
		{name: "date only is rejected", value: types.StringValue("2026-08-18"), wantError: true},
		{name: "words are rejected", value: types.StringValue("yesterday"), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			rfc3339Validator{}.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("queued_after"),
				ConfigValue: tt.value,
			}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantError, resp.Diagnostics)
			}
			if tt.wantError {
				diag := resp.Diagnostics.Errors()[0]
				if got := diag.Summary(); !strings.Contains(got, "ISO-8601") {
					t.Errorf("summary = %q, want it to mention ISO-8601", got)
				}
			}
		})
	}

	if desc := (rfc3339Validator{}).Description(context.Background()); desc == "" {
		t.Error("Description() must not be empty")
	}
	if desc := (rfc3339Validator{}).MarkdownDescription(context.Background()); desc == "" {
		t.Error("MarkdownDescription() must not be empty")
	}
}
