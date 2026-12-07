package job

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// rfc3339Validator accepts the ISO-8601 instants that jobs.yaml requires for the
// queuedAfter/startedAfter/finishedAfter filters, so a typo fails the plan with
// a clear message instead of the server's opaque 400.
type rfc3339Validator struct{}

func (rfc3339Validator) Description(_ context.Context) string {
	return "must be an ISO-8601 instant, for example 2026-08-18T00:00:00Z"
}

func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (rfc3339Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid ISO-8601 instant",
			fmt.Sprintf("%q is not an ISO-8601 instant such as 2026-08-18T00:00:00Z.", value))
	}
}
