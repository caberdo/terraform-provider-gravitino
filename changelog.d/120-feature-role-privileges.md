`gravitino_role` accepts the 19 privileges and three securable object types that Gravitino
`2.0.0` added to `roles.yaml`: `PROBE_TABLE_LIKE`, `USE_SECRETS`, `INCLUDE_CREDENTIAL_SECRETS`,
`VIEW_TAG`, `VIEW_POLICY`, `VIEW_SECRET_PROVIDERS`, `CREATE_VIEW`, `SELECT_VIEW`,
`CREATE_SEMANTIC_MODEL`, `USE_SEMANTIC_MODEL`, `MODIFY_SEMANTIC_MODEL`, `MANAGE_DOMAIN`,
`USE_DOMAIN`, `CREATE_ONTOLOGY`, `USE_ONTOLOGY`, `MODIFY_ONTOLOGY`, `VIEW_DEFINITION`,
`CREATE_DEFINITION`, `MANAGE_DEFINITIONS`, and the securable object types `DOMAIN`,
`SEMANTIC_MODEL` and `ONTOLOGY`. The `gravitino_roles` data source accepts the same object types
as `resource_type`. Every new value is rejected on an older server with an explicit
`Requires Gravitino >= 2.0.0` diagnostic that names the offending privilege or object type,
instead of the server's opaque `400`; the existing `1.3.1` values keep working unchanged.
