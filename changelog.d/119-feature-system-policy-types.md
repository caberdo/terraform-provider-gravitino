`gravitino_policy` supports the seven built-in policy types Gravitino `2.0.0` added:
`system_iceberg_compaction`, `system_iceberg_orphan_file_removal`,
`system_iceberg_rewrite_manifests`, `system_iceberg_snapshot_expiration`, `system_row_filter`,
`system_column_mask` and `system_access_control`. Each type has a typed nested content block;
`policy_type` accepts the case-insensitive request spelling the API documents and the request
carries the canonical lower-case form. The provider rejects content of another type and validates
the mutually exclusive `timeTrigger`/`commitTrigger` modes, `minIntervalMs`, the compaction
`sortOrder` rules and the option bags before sending a request. Every built-in type fails with an
explicit `Requires Gravitino >= 2.0.0` diagnostic on an older server; `custom` is unchanged.
`supported_object_types` is now optional (required for `custom`) and documents that `2.0.0` no
longer enforces it.
