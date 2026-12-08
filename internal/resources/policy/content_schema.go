package policy

import (
	"regexp"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// policyContentBlocks returns the optional single nested block of every
// built-in policy type. A policy sets exactly the block that matches its
// policy_type; the resource validates that on create and update.
func policyContentBlocks() map[string]schema.Block {
	return map[string]schema.Block{
		"iceberg_compaction": schema.SingleNestedBlock{
			Description: "Content of a `system_iceberg_compaction` policy: Iceberg compaction thresholds, rewrite " +
				"options and TMS execution peers. Requires Gravitino >= 2.0.0.",
			Attributes: mergeAttributes(policyExecutionPeerAttributes(true), map[string]schema.Attribute{
				"min_data_file_mse": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(405323966463344),
					Description: "The minimum data-file mean squared error that makes a partition worth compacting. Defaults to 405323966463344.",
					Validators:  []validator.Int64{int64validator.AtLeast(0)},
				},
				"min_delete_file_number": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(1),
					Description: "The minimum number of delete files that makes a partition worth compacting. Defaults to 1.",
					Validators:  []validator.Int64{int64validator.AtLeast(0)},
				},
				"data_file_mse_weight": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(1),
					Description: "The scoring weight of the data-file mean squared error. Defaults to 1.",
					Validators:  []validator.Int64{int64validator.AtLeast(0)},
				},
				"delete_file_number_weight": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(100),
					Description: "The scoring weight of the delete-file count. Defaults to 100.",
					Validators:  []validator.Int64{int64validator.AtLeast(0)},
				},
				"max_partition_num": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(50),
					Description: "The maximum number of partitions to compact per run. Defaults to 50.",
					Validators:  []validator.Int64{int64validator.AtLeast(1)},
				},
				"rewrite_strategy": schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString("binpack"),
					Description: "The Iceberg rewrite_data_files strategy: `binpack` or `sort`. Defaults to `binpack`. `sort` requires a non-empty sort_order; `binpack` requires an empty one.",
					Validators:  []validator.String{stringvalidator.OneOf("binpack", "sort")},
				},
				"sort_order": schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString(""),
					Description: "The Iceberg rewrite_data_files top-level sort_order. Required when rewrite_strategy is `sort` and must be empty for `binpack`.",
				},
				"rewrite_options": schema.MapAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
					Description: "Rewrite options passed to Iceberg. Keys must match `[A-Za-z0-9._-]+` and values must be non-blank; do not include the `job.options.` prefix.",
				},
			}),
		},
		"iceberg_orphan_file_removal": schema.SingleNestedBlock{
			Description: "Content of a `system_iceberg_orphan_file_removal` policy: table-level orphan cleanup. " +
				"Orphan cleanup is time-trigger-only, so commit_trigger must be false or omitted. Requires Gravitino >= 2.0.0.",
			Attributes: mergeAttributes(policyExecutionPeerAttributes(false), map[string]schema.Attribute{
				"older_than_days": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(3),
					Description: "The minimum age of orphan files in days, including for dry runs. Defaults to 3.",
					Validators:  []validator.Int64{int64validator.Between(1, 36500)},
				},
				"location": schema.StringAttribute{
					Optional:    true,
					Description: "An optional scan location within the target table's storage root.",
				},
				"dry_run": schema.BoolAttribute{
					Optional:    true,
					Computed:    true,
					Default:     booldefault.StaticBool(false),
					Description: "When true, list candidates without deleting them. Defaults to false.",
				},
			}),
		},
		"iceberg_rewrite_manifests": schema.SingleNestedBlock{
			Description: "Content of a `system_iceberg_rewrite_manifests` policy: manifest-count thresholds for one " +
				"resolved Iceberg partition spec. Requires Gravitino >= 2.0.0.",
			Attributes: mergeAttributes(policyExecutionPeerAttributes(true), map[string]schema.Attribute{
				"manifest_count_threshold": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(100),
					Description: "The inclusive manifest count that triggers a rewrite, matching Iceberg's commit.manifest.min-count-to-merge. Defaults to 100.",
					Validators:  []validator.Int64{int64validator.AtLeast(1)},
				},
				"spec_id": schema.Int64Attribute{
					Optional:    true,
					Description: "The existing partition spec ID. Omit it to use Iceberg's current default at evaluation.",
					Validators:  []validator.Int64{int64validator.AtLeast(0)},
				},
				"use_caching": schema.BoolAttribute{
					Optional:    true,
					Description: "An optional caching setting. Omit it to preserve the Iceberg runtime default.",
				},
			}),
		},
		"iceberg_snapshot_expiration": schema.SingleNestedBlock{
			Description: "Content of a `system_iceberg_snapshot_expiration` policy: snapshot expiration options. " +
				"Requires Gravitino >= 2.0.0.",
			Attributes: mergeAttributes(policyExecutionPeerAttributes(true), map[string]schema.Attribute{
				"older_than_days": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(5),
					Description: "The minimum age of snapshots eligible for expiration, in days. Defaults to 5 (the Iceberg default).",
					Validators:  []validator.Int64{int64validator.Between(1, 36500)},
				},
				"retain_last": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(1),
					Description: "The minimum number of recent snapshots to keep regardless of age. Defaults to 1.",
					Validators:  []validator.Int64{int64validator.AtLeast(1)},
				},
				"stream_results": schema.BoolAttribute{
					Optional:    true,
					Computed:    true,
					Default:     booldefault.StaticBool(false),
					Description: "Whether the expire job streams intermediate delete results. Defaults to false.",
				},
			}),
		},
		"row_filter": schema.SingleNestedBlock{
			Description: "Content of a `system_row_filter` policy, a restricted-sql-v1 row-filter expression. " +
				"Experimental in Gravitino 2.0.0. Requires Gravitino >= 2.0.0.",
			Attributes: map[string]schema.Attribute{
				"expression": schema.StringAttribute{
					Optional:    true,
					Description: "Required when this block is set. A complete restricted-sql-v1 definition such as `(region STRING) RETURNS BOOLEAN -> region = 'US'`. Parameters must be declared and the body must return BOOLEAN; the UTF-8 source must not exceed 16 KiB.",
					Validators:  []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must contain a non-whitespace character")},
				},
			},
		},
		"column_mask": schema.SingleNestedBlock{
			Description: "Content of a `system_column_mask` policy, a restricted-sql-v1 column-mask expression. " +
				"Experimental in Gravitino 2.0.0. Requires Gravitino >= 2.0.0.",
			Attributes: map[string]schema.Attribute{
				"expression": schema.StringAttribute{
					Optional:    true,
					Description: "Required when this block is set. A complete restricted-sql-v1 definition such as `(value STRING) RETURNS STRING -> show_last_4(value)`. Exactly one parameter is required and its type must equal the return type; the UTF-8 source must not exceed 16 KiB.",
					Validators:  []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must contain a non-whitespace character")},
				},
			},
		},
		"access_control": schema.SingleNestedBlock{
			Description: "Content of a `system_access_control` policy: privileges granted to the listed roles. " +
				"Experimental in Gravitino 2.0.0. Requires Gravitino >= 2.0.0.",
			Attributes: map[string]schema.Attribute{
				"privileges": schema.SetAttribute{
					Optional:    true,
					ElementType: types.StringType,
					Description: "Required when this block is set. The privileges granted when the rule matches. One or more of: " + joinValues(models.AccessControlPrivileges) + ".",
					Validators: []validator.Set{
						setvalidator.SizeAtLeast(1),
						setvalidator.ValueStringsAre(stringvalidator.OneOf(models.AccessControlPrivileges...)),
					},
				},
				"applicable_roles": schema.SetAttribute{
					Optional:    true,
					ElementType: types.StringType,
					Description: "Required when this block is set. The names of the roles the rule applies to; must contain at least one role.",
					Validators: []validator.Set{
						setvalidator.SizeAtLeast(1),
					},
				},
			},
		},
	}
}

// policyExecutionPeerAttributes returns the TMS execution peer attributes
// shared by the maintenance content types. Orphan cleanup has no
// min_interval_ms because policies.yaml rejects it for that type.
func policyExecutionPeerAttributes(includeMinInterval bool) map[string]schema.Attribute {
	attributes := map[string]schema.Attribute{
		"time_trigger": schema.StringAttribute{
			Optional:    true,
			Description: "An optional six-field Quartz cron expression (`second minute hour day-of-month month day-of-week`). Mutually exclusive with commit_trigger=true.",
		},
		"commit_trigger": schema.BoolAttribute{
			Optional:    true,
			Description: "When true, a successful Iceberg REST table update can enqueue commit-triggered maintenance. Mutually exclusive with a non-blank time_trigger.",
		},
		"job_options": schema.MapAttribute{
			Optional:    true,
			ElementType: types.StringType,
			Description: "An optional Spark/job option bag. Keys and values must be non-blank.",
		},
		"updater_options": schema.MapAttribute{
			Optional:    true,
			ElementType: types.StringType,
			Description: "An optional updater option bag (for example `gravitino_uri`). Keys and values must be non-blank.",
		},
	}
	if includeMinInterval {
		attributes["min_interval_ms"] = schema.Int64Attribute{
			Optional:    true,
			Description: "An optional cooldown in milliseconds after a finished run of this policy on a table. Allowed only when commit_trigger is true. Omit it to use the per-type default.",
			Validators:  []validator.Int64{int64validator.AtLeast(0)},
		}
	}
	return attributes
}

func mergeAttributes(base, extra map[string]schema.Attribute) map[string]schema.Attribute {
	merged := make(map[string]schema.Attribute, len(base)+len(extra))
	for name, attribute := range base {
		merged[name] = attribute
	}
	for name, attribute := range extra {
		merged[name] = attribute
	}
	return merged
}

func joinValues(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ", "
		}
		result += value
	}
	return result
}
