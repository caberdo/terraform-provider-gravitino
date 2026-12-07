Gravitino `2.0.0` extends the shared metadata object type enums. `gravitino_tag_association`, the
`gravitino_object_tags` data source, `gravitino_policy.supported_object_types`, the
`gravitino_object_policies` data source, `gravitino_statistics` and `gravitino_credentials` now
accept `SEMANTIC_MODEL` and `ONTOLOGY`, and `gravitino_owner` accepts `DOMAIN`, `GLOSSARY_TERM` and
`KNOWLEDGE_BASE_ARTICLE`. Every new value is rejected on an older server with an explicit
`Requires Gravitino >= 2.0.0` diagnostic instead of the server's opaque `400`; the existing `1.3.1`
values keep working unchanged and the `gravitino_policy_association` resource remains limited to
servers that still serve direct policy associations.
