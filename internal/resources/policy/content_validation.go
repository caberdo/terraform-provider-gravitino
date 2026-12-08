package policy

import (
	"context"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// validatePolicyContent rejects a configuration whose content does not belong
// to its policy_type, and validates the trigger modes and options that the API
// only rejects with an opaque 400. It reports whether the configuration may be
// sent.
func validatePolicyContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) bool {
	policyType := models.CanonicalPolicyType(model.PolicyType.ValueString())

	expectedBlock := ""
	for _, block := range model.contentBlocks() {
		if block.policyType == policyType {
			expectedBlock = block.name
		}
	}

	if expectedBlock == "" && policyType != "custom" {
		diags.AddAttributeError(
			path.Root("policy_type"),
			"Unsupported policy_type value",
			"policy_type must be `custom` or one of the built-in types: "+strings.Join(models.PolicyBuiltInTypes, ", ")+".",
		)
		return false
	}

	for _, block := range model.contentBlocks() {
		configured := policyBlockConfigured(block.object)
		switch {
		case block.name == expectedBlock && !configured:
			diags.AddAttributeError(
				path.Root(block.name),
				"Missing policy content",
				"policy_type = "+policyType+" requires the `"+block.name+"` block.",
			)
		case block.name != expectedBlock && configured:
			diags.AddAttributeError(
				path.Root(block.name),
				"Policy content does not match policy_type",
				"The `"+block.name+"` block does not belong to policy_type = "+policyType+". Remove it or select its policy type.",
			)
		}
	}

	if policyType == "custom" {
		if model.SupportedObjectTypes.IsNull() || len(listFromTF(model.SupportedObjectTypes)) == 0 {
			diags.AddAttributeError(
				path.Root("supported_object_types"),
				"Missing supported_object_types",
				"policy_type = custom requires at least one supported_object_types value (policies.yaml minItems: 1).",
			)
		}
	} else {
		if !model.SupportedObjectTypes.IsNull() {
			diags.AddAttributeError(
				path.Root("supported_object_types"),
				"Policy content does not match policy_type",
				"supported_object_types belongs to policy_type = custom; a built-in policy uses only its matching content block.",
			)
		}
		if !model.Properties.IsNull() && !model.Properties.IsUnknown() {
			diags.AddAttributeError(
				path.Root("properties"),
				"Policy content does not match policy_type",
				"properties belongs to policy_type = custom; a built-in policy uses only its matching content block.",
			)
		}
		if !model.CustomRules.IsNull() && !model.CustomRules.IsUnknown() {
			diags.AddAttributeError(
				path.Root("custom_rules"),
				"Policy content does not match policy_type",
				"custom_rules belongs to policy_type = custom; a built-in policy uses only its matching content block.",
			)
		}
	}

	switch policyType {
	case "system_iceberg_compaction":
		validateCompactionContent(ctx, model, diags)
	case "system_iceberg_orphan_file_removal":
		validateOrphanFileRemovalContent(ctx, model, diags)
	case "system_iceberg_rewrite_manifests":
		validateRewriteManifestsContent(ctx, model, diags)
	case "system_iceberg_snapshot_expiration":
		validateSnapshotExpirationContent(ctx, model, diags)
	case "system_row_filter":
		validateExpressionContent(ctx, model.RowFilter, "row_filter", diags)
	case "system_column_mask":
		validateExpressionContent(ctx, model.ColumnMask, "column_mask", diags)
	case "system_access_control":
		validateAccessControlContent(ctx, model, diags)
	}

	return !diags.HasError()
}

func policyBlockConfigured(value types.Object) bool {
	return !value.IsNull() && !value.IsUnknown()
}

func validateCompactionContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) {
	content, decoded := models.PolicyIcebergCompactionFromTFSDK(ctx, model.IcebergCompaction)
	diags.Append(decoded...)
	if decoded.HasError() || content == nil {
		return
	}

	validateExecutionPeers(path.Root("iceberg_compaction"), content.TimeTrigger, content.CommitTrigger, content.MinIntervalMs, diags)
	validateOptionBag(path.Root("iceberg_compaction").AtName("job_options"), content.JobOptions, diags)
	validateOptionBag(path.Root("iceberg_compaction").AtName("updater_options"), content.UpdaterOptions, diags)

	strategy := "binpack"
	if content.RewriteStrategy != nil {
		strategy = strings.ToLower(strings.TrimSpace(*content.RewriteStrategy))
	}
	sortOrder := ""
	if content.SortOrder != nil {
		sortOrder = strings.TrimSpace(*content.SortOrder)
	}
	switch strategy {
	case "sort":
		if sortOrder == "" {
			diags.AddAttributeError(
				path.Root("iceberg_compaction").AtName("sort_order"),
				"Missing sort_order",
				"rewrite_strategy = sort requires a non-empty sort_order.",
			)
		}
	case "binpack":
		if sortOrder != "" {
			diags.AddAttributeError(
				path.Root("iceberg_compaction").AtName("sort_order"),
				"Invalid sort_order",
				"rewrite_strategy = binpack requires an empty sort_order.",
			)
		}
	}

	for key, value := range content.RewriteOptions {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
			diags.AddAttributeError(
				path.Root("iceberg_compaction").AtName("rewrite_options"),
				"Invalid rewrite_options",
				"rewrite_options keys and values must be non-blank.",
			)
			break
		}
		if strings.HasPrefix(key, "job.options.") {
			diags.AddAttributeError(
				path.Root("iceberg_compaction").AtName("rewrite_options"),
				"Invalid rewrite_options key",
				"rewrite_options keys must not include the `job.options.` prefix.",
			)
			break
		}
	}
}

func validateOrphanFileRemovalContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) {
	content, decoded := models.PolicyIcebergOrphanFileRemovalFromTFSDK(ctx, model.IcebergOrphanFileRemoval)
	diags.Append(decoded...)
	if decoded.HasError() || content == nil {
		return
	}

	// policies.yaml restricts commitTrigger on this type to false/null and has
	// no minIntervalMs, so a commit-triggered orphan cleanup is invalid.
	if content.CommitTrigger != nil && *content.CommitTrigger {
		diags.AddAttributeError(
			path.Root("iceberg_orphan_file_removal").AtName("commit_trigger"),
			"Invalid trigger mode",
			"system_iceberg_orphan_file_removal is time-trigger-only; commit_trigger must be false or omitted.",
		)
	}

	validateExecutionPeers(path.Root("iceberg_orphan_file_removal"), content.TimeTrigger, content.CommitTrigger, nil, diags)
	validateOptionBag(path.Root("iceberg_orphan_file_removal").AtName("job_options"), content.JobOptions, diags)
	validateOptionBag(path.Root("iceberg_orphan_file_removal").AtName("updater_options"), content.UpdaterOptions, diags)
}

func validateRewriteManifestsContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) {
	content, decoded := models.PolicyIcebergRewriteManifestsFromTFSDK(ctx, model.IcebergRewriteManifests)
	diags.Append(decoded...)
	if decoded.HasError() || content == nil {
		return
	}

	validateExecutionPeers(path.Root("iceberg_rewrite_manifests"), content.TimeTrigger, content.CommitTrigger, content.MinIntervalMs, diags)
	validateOptionBag(path.Root("iceberg_rewrite_manifests").AtName("job_options"), content.JobOptions, diags)
	validateOptionBag(path.Root("iceberg_rewrite_manifests").AtName("updater_options"), content.UpdaterOptions, diags)
}

func validateSnapshotExpirationContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) {
	content, decoded := models.PolicyIcebergSnapshotExpirationFromTFSDK(ctx, model.IcebergSnapshotExpiration)
	diags.Append(decoded...)
	if decoded.HasError() || content == nil {
		return
	}

	validateExecutionPeers(path.Root("iceberg_snapshot_expiration"), content.TimeTrigger, content.CommitTrigger, content.MinIntervalMs, diags)
	validateOptionBag(path.Root("iceberg_snapshot_expiration").AtName("job_options"), content.JobOptions, diags)
	validateOptionBag(path.Root("iceberg_snapshot_expiration").AtName("updater_options"), content.UpdaterOptions, diags)
}

func validateExpressionContent(ctx context.Context, block types.Object, blockName string, diags *diag.Diagnostics) {
	if !policyBlockConfigured(block) {
		return
	}

	var expression *string
	switch blockName {
	case "row_filter":
		content, decoded := models.PolicyRowFilterFromTFSDK(ctx, block)
		diags.Append(decoded...)
		if decoded.HasError() || content == nil {
			return
		}
		expression = &content.Expression
	case "column_mask":
		content, decoded := models.PolicyColumnMaskFromTFSDK(ctx, block)
		diags.Append(decoded...)
		if decoded.HasError() || content == nil {
			return
		}
		expression = &content.Expression
	}

	if expression != nil && strings.TrimSpace(*expression) == "" {
		diags.AddAttributeError(
			path.Root(blockName).AtName("expression"),
			"Missing expression",
			"The expression of a restricted-sql-v1 policy must contain a non-whitespace character.",
		)
	}
}

func validateAccessControlContent(ctx context.Context, model *PolicyResourceModel, diags *diag.Diagnostics) {
	content, decoded := models.PolicyAccessControlFromTFSDK(ctx, model.AccessControl)
	diags.Append(decoded...)
	if decoded.HasError() || content == nil {
		return
	}

	if len(content.Privileges) == 0 {
		diags.AddAttributeError(
			path.Root("access_control").AtName("privileges"),
			"Missing privileges",
			"system_access_control requires at least one privilege (policies.yaml minItems: 1).",
		)
	}
	for _, privilege := range content.Privileges {
		if !isAccessControlPrivilege(privilege) {
			diags.AddAttributeError(
				path.Root("access_control").AtName("privileges"),
				"Invalid privilege",
				privilege+" is not one of: "+strings.Join(models.AccessControlPrivileges, ", ")+".",
			)
			break
		}
	}
	if len(content.ApplicableRoles) == 0 {
		diags.AddAttributeError(
			path.Root("access_control").AtName("applicable_roles"),
			"Missing applicable_roles",
			"system_access_control requires at least one role (policies.yaml minItems: 1).",
		)
	}
}

// validateExecutionPeers enforces the mutually exclusive trigger modes and the
// six-field Quartz cron format of policies.yaml.
func validateExecutionPeers(blockPath path.Path, timeTrigger *string, commitTrigger *bool, minIntervalMs *int64, diags *diag.Diagnostics) {
	hasTimeTrigger := timeTrigger != nil && strings.TrimSpace(*timeTrigger) != ""
	if timeTrigger != nil {
		if strings.TrimSpace(*timeTrigger) == "" {
			diags.AddAttributeError(
				blockPath.AtName("time_trigger"),
				"Invalid time_trigger",
				"time_trigger must be a six-field Quartz cron expression (`second minute hour day-of-month month day-of-week`) or omitted.",
			)
		} else if len(strings.Fields(*timeTrigger)) != 6 {
			diags.AddAttributeError(
				blockPath.AtName("time_trigger"),
				"Invalid time_trigger",
				"time_trigger must contain exactly six whitespace-separated Quartz cron fields (`second minute hour day-of-month month day-of-week`).",
			)
		}
	}

	if hasTimeTrigger && commitTrigger != nil && *commitTrigger {
		diags.AddAttributeError(
			blockPath.AtName("commit_trigger"),
			"Conflicting trigger modes",
			"time_trigger and commit_trigger=true are mutually exclusive; set at most one trigger mode.",
		)
	}

	if minIntervalMs != nil && (commitTrigger == nil || !*commitTrigger) {
		diags.AddAttributeError(
			blockPath.AtName("min_interval_ms"),
			"Invalid min_interval_ms",
			"min_interval_ms is allowed only when commit_trigger is true.",
		)
	}
}

func validateOptionBag(optionPath path.Path, options map[string]string, diags *diag.Diagnostics) {
	for key, value := range options {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
			diags.AddAttributeError(
				optionPath,
				"Invalid option bag",
				"Option keys and values must be non-blank.",
			)
			return
		}
	}
}

func isAccessControlPrivilege(privilege string) bool {
	for _, allowed := range models.AccessControlPrivileges {
		if privilege == allowed {
			return true
		}
	}
	return false
}
