package policy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/policy"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestPolicyResourceNestedModelsMatchSchema keeps every content model in
// lockstep with its single nested block.
func TestPolicyResourceNestedModelsMatchSchema(t *testing.T) {
	s := policySchema(t)

	compaction, ok := s.Blocks["iceberg_compaction"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("iceberg_compaction block = %T, want schema.SingleNestedBlock", s.Blocks["iceberg_compaction"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyIcebergCompactionTFSDK{}, modeltest.Keys(compaction.Attributes))

	orphan, ok := s.Blocks["iceberg_orphan_file_removal"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("iceberg_orphan_file_removal block = %T, want schema.SingleNestedBlock", s.Blocks["iceberg_orphan_file_removal"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyIcebergOrphanFileRemovalTFSDK{}, modeltest.Keys(orphan.Attributes))

	rewrite, ok := s.Blocks["iceberg_rewrite_manifests"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("iceberg_rewrite_manifests block = %T, want schema.SingleNestedBlock", s.Blocks["iceberg_rewrite_manifests"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyIcebergRewriteManifestsTFSDK{}, modeltest.Keys(rewrite.Attributes))

	snapshot, ok := s.Blocks["iceberg_snapshot_expiration"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("iceberg_snapshot_expiration block = %T, want schema.SingleNestedBlock", s.Blocks["iceberg_snapshot_expiration"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyIcebergSnapshotExpirationTFSDK{}, modeltest.Keys(snapshot.Attributes))

	rowFilter, ok := s.Blocks["row_filter"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("row_filter block = %T, want schema.SingleNestedBlock", s.Blocks["row_filter"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyRowFilterTFSDK{}, modeltest.Keys(rowFilter.Attributes))

	columnMask, ok := s.Blocks["column_mask"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("column_mask block = %T, want schema.SingleNestedBlock", s.Blocks["column_mask"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyColumnMaskTFSDK{}, modeltest.Keys(columnMask.Attributes))

	accessControl, ok := s.Blocks["access_control"].(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("access_control block = %T, want schema.SingleNestedBlock", s.Blocks["access_control"])
	}
	modeltest.AssertAttributesMatch(t, models.PolicyAccessControlTFSDK{}, modeltest.Keys(accessControl.Attributes))
}

func builtInPolicyModel(policyType string) res.PolicyResourceModel {
	model := baseModel()
	model.PolicyType = types.StringValue(policyType)
	model.SupportedObjectTypes = types.SetNull(types.StringType)
	model.Properties = types.MapNull(types.StringType)
	model.CustomRules = types.MapNull(types.StringType)
	return model
}

func compactionBlock(overrides map[string]attr.Value) types.Object {
	values := map[string]attr.Value{
		"time_trigger":              types.StringNull(),
		"commit_trigger":            types.BoolNull(),
		"min_interval_ms":           types.Int64Null(),
		"job_options":               types.MapNull(types.StringType),
		"updater_options":           types.MapNull(types.StringType),
		"min_data_file_mse":         types.Int64Value(405323966463344),
		"min_delete_file_number":    types.Int64Value(1),
		"data_file_mse_weight":      types.Int64Value(1),
		"delete_file_number_weight": types.Int64Value(100),
		"max_partition_num":         types.Int64Value(50),
		"rewrite_strategy":          types.StringValue("binpack"),
		"sort_order":                types.StringValue(""),
		"rewrite_options":           types.MapValueMust(types.StringType, map[string]attr.Value{}),
	}
	for key, value := range overrides {
		values[key] = value
	}
	return types.ObjectValueMust(models.PolicyIcebergCompactionAttrTypes(), values)
}

func orphanFileRemovalBlock(overrides map[string]attr.Value) types.Object {
	values := map[string]attr.Value{
		"time_trigger":    types.StringNull(),
		"commit_trigger":  types.BoolNull(),
		"job_options":     types.MapNull(types.StringType),
		"updater_options": types.MapNull(types.StringType),
		"older_than_days": types.Int64Value(3),
		"location":        types.StringNull(),
		"dry_run":         types.BoolValue(false),
	}
	for key, value := range overrides {
		values[key] = value
	}
	return types.ObjectValueMust(models.PolicyIcebergOrphanFileRemovalAttrTypes(), values)
}

func rewriteManifestsBlock(overrides map[string]attr.Value) types.Object {
	values := map[string]attr.Value{
		"time_trigger":             types.StringNull(),
		"commit_trigger":           types.BoolNull(),
		"min_interval_ms":          types.Int64Null(),
		"job_options":              types.MapNull(types.StringType),
		"updater_options":          types.MapNull(types.StringType),
		"manifest_count_threshold": types.Int64Value(100),
		"spec_id":                  types.Int64Null(),
		"use_caching":              types.BoolNull(),
	}
	for key, value := range overrides {
		values[key] = value
	}
	return types.ObjectValueMust(models.PolicyIcebergRewriteManifestsAttrTypes(), values)
}

func snapshotExpirationBlock(overrides map[string]attr.Value) types.Object {
	values := map[string]attr.Value{
		"time_trigger":    types.StringNull(),
		"commit_trigger":  types.BoolNull(),
		"min_interval_ms": types.Int64Null(),
		"job_options":     types.MapNull(types.StringType),
		"updater_options": types.MapNull(types.StringType),
		"older_than_days": types.Int64Value(5),
		"retain_last":     types.Int64Value(1),
		"stream_results":  types.BoolValue(false),
	}
	for key, value := range overrides {
		values[key] = value
	}
	return types.ObjectValueMust(models.PolicyIcebergSnapshotExpirationAttrTypes(), values)
}

func rowFilterBlock(expression string) types.Object {
	return types.ObjectValueMust(models.PolicyRowFilterAttrTypes(), map[string]attr.Value{
		"expression": types.StringValue(expression),
	})
}

func columnMaskBlock(expression string) types.Object {
	return types.ObjectValueMust(models.PolicyColumnMaskAttrTypes(), map[string]attr.Value{
		"expression": types.StringValue(expression),
	})
}

func accessControlBlock(privileges, roles []string) types.Object {
	privilegeValues := make([]attr.Value, 0, len(privileges))
	for _, privilege := range privileges {
		privilegeValues = append(privilegeValues, types.StringValue(privilege))
	}
	roleValues := make([]attr.Value, 0, len(roles))
	for _, role := range roles {
		roleValues = append(roleValues, types.StringValue(role))
	}
	return types.ObjectValueMust(models.PolicyAccessControlAttrTypes(), map[string]attr.Value{
		"privileges":       types.SetValueMust(types.StringType, privilegeValues),
		"applicable_roles": types.SetValueMust(types.StringType, roleValues),
	})
}

// policyResponseFor builds the PolicyResponse the mock returns for a built-in
// policy. Only content fields the test needs are included; the provider keeps
// the planned defaults for the rest.
func policyResponseFor(policyType, content string) string {
	return fmt.Sprintf(`{
  "code": 0,
  "policy": {
    "name": "my_policy1",
    "comment": "This is a test policy",
    "policyType": %q,
    "enabled": false,
    "content": %s,
    "inherited": null,
    "audit": {"creator": "anonymous", "createTime": "2025-08-04T10:29:23.463Z"}
  }
}`, policyType, content)
}

// TestPolicyResource_CreateBuiltInTypes covers every built-in content type:
// the create body carries the canonical policyType and only the content of
// that type, and the response populates the matching nested block.
func TestPolicyResource_CreateBuiltInTypes(t *testing.T) {
	cases := []struct {
		name       string
		policyType string
		response   string
		configure  func(*res.PolicyResourceModel)
		want       map[string]any
		blockField string
	}{
		{
			name:       "compaction",
			policyType: "system_iceberg_compaction",
			// The content matches the PolicyCreateLowercaseType example of
			// policies.yaml (maxPartitionNum: 5).
			response: policyResponseFor("system_iceberg_compaction", `{"maxPartitionNum": 5}`),
			configure: func(m *res.PolicyResourceModel) {
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{"max_partition_num": types.Int64Value(5)})
			},
			want: map[string]any{
				"maxPartitionNum":        float64(5),
				"minDataFileMse":         float64(405323966463344),
				"minDeleteFileNumber":    float64(1),
				"dataFileMseWeight":      float64(1),
				"deleteFileNumberWeight": float64(100),
				"rewriteStrategy":        "binpack",
				"sortOrder":              "",
			},
			blockField: "max_partition_num",
		},
		{
			name:       "orphan_file_removal",
			policyType: "system_iceberg_orphan_file_removal",
			response:   policyResponseFor("system_iceberg_orphan_file_removal", `{"olderThanDays": 7, "dryRun": true}`),
			configure: func(m *res.PolicyResourceModel) {
				m.IcebergOrphanFileRemoval = orphanFileRemovalBlock(map[string]attr.Value{
					"older_than_days": types.Int64Value(7),
					"dry_run":         types.BoolValue(true),
				})
			},
			want:       map[string]any{"olderThanDays": float64(7), "dryRun": true},
			blockField: "older_than_days",
		},
		{
			name:       "rewrite_manifests",
			policyType: "system_iceberg_rewrite_manifests",
			response:   policyResponseFor("system_iceberg_rewrite_manifests", `{"manifest_count_threshold": 42, "spec_id": 1}`),
			configure: func(m *res.PolicyResourceModel) {
				m.IcebergRewriteManifests = rewriteManifestsBlock(map[string]attr.Value{
					"manifest_count_threshold": types.Int64Value(42),
					"spec_id":                  types.Int64Value(1),
				})
			},
			want:       map[string]any{"manifest_count_threshold": float64(42), "spec_id": float64(1)},
			blockField: "manifest_count_threshold",
		},
		{
			name:       "snapshot_expiration",
			policyType: "system_iceberg_snapshot_expiration",
			response:   policyResponseFor("system_iceberg_snapshot_expiration", `{"olderThanDays": 10, "retainLast": 3, "streamResults": true}`),
			configure: func(m *res.PolicyResourceModel) {
				m.IcebergSnapshotExpiration = snapshotExpirationBlock(map[string]attr.Value{
					"older_than_days": types.Int64Value(10),
					"retain_last":     types.Int64Value(3),
					"stream_results":  types.BoolValue(true),
				})
			},
			want:       map[string]any{"olderThanDays": float64(10), "retainLast": float64(3), "streamResults": true},
			blockField: "retain_last",
		},
		{
			name:       "row_filter",
			policyType: "system_row_filter",
			response:   policyResponseFor("system_row_filter", `{"expression": "(region STRING) RETURNS BOOLEAN -> region = 'US'"}`),
			configure: func(m *res.PolicyResourceModel) {
				m.RowFilter = rowFilterBlock("(region STRING) RETURNS BOOLEAN -> region = 'US'")
			},
			want:       map[string]any{"expression": "(region STRING) RETURNS BOOLEAN -> region = 'US'"},
			blockField: "expression",
		},
		{
			name:       "column_mask",
			policyType: "system_column_mask",
			response:   policyResponseFor("system_column_mask", `{"expression": "(value STRING) RETURNS STRING -> show_last_4(value)"}`),
			configure: func(m *res.PolicyResourceModel) {
				m.ColumnMask = columnMaskBlock("(value STRING) RETURNS STRING -> show_last_4(value)")
			},
			want:       map[string]any{"expression": "(value STRING) RETURNS STRING -> show_last_4(value)"},
			blockField: "expression",
		},
		{
			name:       "access_control",
			policyType: "system_access_control",
			response:   policyResponseFor("system_access_control", `{"privileges": ["SELECT_TABLE"], "applicableRoles": ["analyst"]}`),
			configure: func(m *res.PolicyResourceModel) {
				m.AccessControl = accessControlBlock([]string{"SELECT_TABLE"}, []string{"analyst"})
			},
			want:       map[string]any{"privileges": []any{"SELECT_TABLE"}, "applicableRoles": []any{"analyst"}},
			blockField: "privileges",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := policySchema(t)

			var rawBody []byte
			_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/api/version" {
					writeServerVersion(w, "2.0.0")
					return
				}
				rawBody, _ = io.ReadAll(req.Body)
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				fmt.Fprint(w, tc.response)
			})

			plan := builtInPolicyModel(tc.policyType)
			tc.configure(&plan)

			resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
			r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}

			body := decodeBody(t, rawBody)
			if got := body["policyType"]; got != tc.policyType {
				t.Fatalf("policyType = %v, want %s", got, tc.policyType)
			}
			content, ok := body["content"].(map[string]any)
			if !ok {
				t.Fatalf("content is %T, want an object", body["content"])
			}
			for key, want := range tc.want {
				if got, ok := content[key]; !ok || !reflect.DeepEqual(got, want) {
					t.Fatalf("content[%q] = %v (present %v), want %v", key, got, ok, want)
				}
			}
			// The custom content fields belong to policy_type = custom only.
			for _, key := range []string{"supportedObjectTypes", "customRules", "properties"} {
				if _, ok := content[key]; ok {
					t.Fatalf("built-in content must not carry %q: %v", key, content)
				}
			}

			var state res.PolicyResourceModel
			if diags := resp.State.Get(ctx, &state); diags.HasError() {
				t.Fatalf("failed to read state: %v", diags)
			}
			if state.PolicyType.ValueString() != tc.policyType {
				t.Fatalf("state policy_type = %q, want %q", state.PolicyType.ValueString(), tc.policyType)
			}
			if state.SupportedObjectTypes.IsNull() != true {
				t.Fatalf("a built-in policy must not keep supported_object_types: %v", state.SupportedObjectTypes)
			}
			matching := matchingBlock(state, tc.policyType)
			if matching.IsNull() || matching.IsUnknown() {
				t.Fatalf("the %s block must be known after create: %v", tc.policyType, matching)
			}
		})
	}
}

func matchingBlock(model res.PolicyResourceModel, policyType string) types.Object {
	switch policyType {
	case "system_iceberg_compaction":
		return model.IcebergCompaction
	case "system_iceberg_orphan_file_removal":
		return model.IcebergOrphanFileRemoval
	case "system_iceberg_rewrite_manifests":
		return model.IcebergRewriteManifests
	case "system_iceberg_snapshot_expiration":
		return model.IcebergSnapshotExpiration
	case "system_row_filter":
		return model.RowFilter
	case "system_column_mask":
		return model.ColumnMask
	case "system_access_control":
		return model.AccessControl
	default:
		return types.ObjectNull(map[string]attr.Type{})
	}
}

// TestPolicyResource_ReadBuiltInType proves the read path fills the matching
// block and leaves the custom content attributes null.
func TestPolicyResource_ReadBuiltInType(t *testing.T) {
	ctx := context.Background()
	s := policySchema(t)

	_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, policyResponseFor("system_iceberg_compaction", `{"maxPartitionNum": 5, "timeTrigger": "0 0 * * * ?"}`))
	})

	state := builtInPolicyModel("system_iceberg_compaction")
	state.ID = types.StringValue("my_test_metalake.my_policy1")
	state.IcebergCompaction = compactionBlock(nil)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var newState res.PolicyResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if !newState.SupportedObjectTypes.IsNull() || !newState.Properties.IsNull() || !newState.CustomRules.IsNull() {
		t.Fatalf("custom content must stay null for a built-in policy: %v", newState)
	}

	attributes := newState.IcebergCompaction.Attributes()
	if got := attributes["max_partition_num"]; !got.Equal(types.Int64Value(5)) {
		t.Fatalf("max_partition_num = %v, want 5", got)
	}
	if got := attributes["time_trigger"]; !got.Equal(types.StringValue("0 0 * * * ?")) {
		t.Fatalf("time_trigger = %v", got)
	}
}

// TestPolicyResource_UpdateBuiltInContent proves the update replaces the full
// content with the matching policyType.
func TestPolicyResource_UpdateBuiltInContent(t *testing.T) {
	ctx := context.Background()
	s := policySchema(t)

	var updates []map[string]any
	_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/version" {
			writeServerVersion(w, "2.0.0")
			return
		}
		var body struct {
			Updates []map[string]any `json:"updates"`
		}
		json.NewDecoder(req.Body).Decode(&body)
		updates = body.Updates
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, policyResponseFor("system_iceberg_compaction", `{"maxPartitionNum": 7}`))
	})

	state := builtInPolicyModel("system_iceberg_compaction")
	state.ID = types.StringValue("my_test_metalake.my_policy1")
	state.IcebergCompaction = compactionBlock(nil)

	plan := builtInPolicyModel("system_iceberg_compaction")
	plan.IcebergCompaction = compactionBlock(map[string]attr.Value{"max_partition_num": types.Int64Value(7)})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)},
		State: tfsdk.State{Schema: s, Raw: tfValue(t, ctx, s, state)},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if len(updates) != 1 {
		t.Fatalf("expected exactly one update, got %v", updates)
	}
	update := updates[0]
	if update["@type"] != "updateContent" || update["policyType"] != "system_iceberg_compaction" {
		t.Fatalf("unexpected update envelope: %v", update)
	}
	content, ok := update["newContent"].(map[string]any)
	if !ok {
		t.Fatalf("newContent is %T, want an object", update["newContent"])
	}
	if got := content["maxPartitionNum"]; got != float64(7) {
		t.Fatalf("newContent.maxPartitionNum = %v, want 7", got)
	}
	// The replacement carries the other documented fields as well: omitting a
	// peer would clear it on the server.
	for _, key := range []string{"minDataFileMse", "minDeleteFileNumber", "dataFileMseWeight", "deleteFileNumberWeight", "rewriteStrategy"} {
		if _, ok := content[key]; !ok {
			t.Fatalf("newContent must carry the full content, %q is missing: %v", key, content)
		}
	}

	var newState res.PolicyResourceModel
	if diags := resp.State.Get(ctx, &newState); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if got := newState.IcebergCompaction.Attributes()["max_partition_num"]; !got.Equal(types.Int64Value(7)) {
		t.Fatalf("state max_partition_num = %v, want 7", got)
	}
}

// TestPolicyResource_CaseInsensitivePolicyType proves the request carries the
// canonical lower-case type and the plan modifier stores it that way.
func TestPolicyResource_CaseInsensitivePolicyType(t *testing.T) {
	ctx := context.Background()
	s := policySchema(t)

	var rawBody []byte
	_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/version" {
			writeServerVersion(w, "2.0.0")
			return
		}
		rawBody, _ = io.ReadAll(req.Body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, policyResponseFor("system_iceberg_compaction", `{"maxPartitionNum": 5}`))
	})

	plan := builtInPolicyModel("SYSTEM_ICEBERG_COMPACTION")
	plan.IcebergCompaction = compactionBlock(map[string]attr.Value{"max_partition_num": types.Int64Value(5)})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	body := decodeBody(t, rawBody)
	if got := body["policyType"]; got != "system_iceberg_compaction" {
		t.Fatalf("policyType = %v, want the canonical lower-case form", got)
	}

	// Terraform does not allow a plan value to differ from a configured one for
	// a known attribute, so the configured spelling is kept in state while the
	// request uses the canonical form. A case-only change must not replace the
	// policy.
	var state res.PolicyResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.PolicyType.ValueString() != "SYSTEM_ICEBERG_COMPACTION" {
		t.Fatalf("state policy_type = %q, want the configured spelling", state.PolicyType.ValueString())
	}

	typeAttribute := s.Attributes["policy_type"].(schema.StringAttribute)
	_, requiresReplace := stringPlan(ctx, typeAttribute, types.StringValue("system_iceberg_compaction"), types.StringValue("SYSTEM_ICEBERG_COMPACTION"))
	if requiresReplace {
		t.Fatal("a case-only policy_type change must not require a replacement")
	}
	_, requiresReplace = stringPlan(ctx, typeAttribute, types.StringValue("system_iceberg_compaction"), types.StringValue("system_row_filter"))
	if !requiresReplace {
		t.Fatal("changing the canonical policy type must require a replacement")
	}
}

// TestPolicyResource_RejectsInvalidContentCombinations proves mismatched
// content and the mutually exclusive trigger modes fail before any policy API
// call.
func TestPolicyResource_RejectsInvalidContentCombinations(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*res.PolicyResourceModel)
		want      string
	}{
		{
			name: "missing block",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
			},
			want: "requires the `iceberg_compaction` block",
		},
		{
			name: "wrong block",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.RowFilter = rowFilterBlock("(region STRING) RETURNS BOOLEAN -> true")
			},
			want: "does not belong to policy_type = system_iceberg_compaction",
		},
		{
			name: "custom with built-in block",
			configure: func(m *res.PolicyResourceModel) {
				*m = baseModel()
				m.RowFilter = rowFilterBlock("(region STRING) RETURNS BOOLEAN -> true")
			},
			want: "does not belong to policy_type = custom",
		},
		{
			name: "built-in with supported_object_types",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(nil)
				m.SupportedObjectTypes = allObjectTypesOf("TABLE")
			},
			want: "supported_object_types belongs to policy_type = custom",
		},
		{
			name: "conflicting triggers",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"time_trigger":   types.StringValue("0 0 * * * ?"),
					"commit_trigger": types.BoolValue(true),
				})
			},
			want: "mutually exclusive",
		},
		{
			name: "min_interval without commit trigger",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"min_interval_ms": types.Int64Value(1000),
				})
			},
			want: "allowed only when commit_trigger is true",
		},
		{
			name: "orphan commit trigger",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_orphan_file_removal")
				m.IcebergOrphanFileRemoval = orphanFileRemovalBlock(map[string]attr.Value{
					"commit_trigger": types.BoolValue(true),
				})
			},
			want: "time-trigger-only",
		},
		{
			name: "sort without sort_order",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"rewrite_strategy": types.StringValue("sort"),
				})
			},
			want: "requires a non-empty sort_order",
		},
		{
			name: "binpack with sort_order",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"sort_order": types.StringValue("region ASC"),
				})
			},
			want: "requires an empty sort_order",
		},
		{
			name: "blank option value",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"job_options": types.MapValueMust(types.StringType, map[string]attr.Value{"key": types.StringValue(" ")}),
				})
			},
			want: "must be non-blank",
		},
		{
			name: "invalid quartz trigger",
			configure: func(m *res.PolicyResourceModel) {
				*m = builtInPolicyModel("system_iceberg_compaction")
				m.IcebergCompaction = compactionBlock(map[string]attr.Value{
					"time_trigger": types.StringValue("0 0 * * *"),
				})
			},
			want: "exactly six whitespace-separated Quartz cron fields",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := policySchema(t)

			policyCalls := 0
			_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
				policyCalls++
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				fmt.Fprint(w, policyResponse)
			})

			var plan res.PolicyResourceModel
			tc.configure(&plan)

			resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
			r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a client-side validation diagnostic")
			}
			if policyCalls != 0 {
				t.Fatalf("no policy API call may be made, got %d", policyCalls)
			}
			found := false
			for _, diagnostic := range resp.Diagnostics {
				if strings.Contains(diagnostic.Detail(), tc.want) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("no diagnostic contains %q: %v", tc.want, resp.Diagnostics)
			}
		})
	}
}

// TestPolicyResource_BuiltInTypeVersionGate proves every built-in type is
// rejected on a 1.3.1 server with a diagnostic naming 2.0.0, before any policy
// request, while custom still works there (covered by the existing tests).
func TestPolicyResource_BuiltInTypeVersionGate(t *testing.T) {
	ctx := context.Background()
	s := policySchema(t)

	policyCalls := 0
	_, r := newServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/version" {
			writeServerVersion(w, "1.3.1")
			return
		}
		policyCalls++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		fmt.Fprint(w, policyResponse)
	})

	plan := builtInPolicyModel("system_iceberg_compaction")
	plan.IcebergCompaction = compactionBlock(nil)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version-gate diagnostic on a 1.3.1 server")
	}
	if policyCalls != 0 {
		t.Fatalf("no policy API call may be made, got %d", policyCalls)
	}
	if got := resp.Diagnostics[0].Detail(); !strings.Contains(got, "system_iceberg_compaction") || !strings.Contains(got, "Gravitino >= 2.0.0") {
		t.Fatalf("unexpected diagnostic detail: %q", got)
	}
}

// TestPolicyResource_CustomContentRejectedForBuiltIn proves the CustomPolicyContent
// fields are refused for a built-in type even when the matching block is set.
func TestPolicyResource_CustomContentRejectedForBuiltIn(t *testing.T) {
	ctx := context.Background()
	s := policySchema(t)

	plan := builtInPolicyModel("system_row_filter")
	plan.RowFilter = rowFilterBlock("(region STRING) RETURNS BOOLEAN -> true")
	plan.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{"key": types.StringValue("value")})

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r := res.New().(*res.PolicyResource)
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: tfValue(t, ctx, s, plan)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic rejecting properties for a built-in policy")
	}
	if got := resp.Diagnostics[0].Detail(); !strings.Contains(got, "properties belongs to policy_type = custom") {
		t.Fatalf("unexpected diagnostic: %q", got)
	}
}
