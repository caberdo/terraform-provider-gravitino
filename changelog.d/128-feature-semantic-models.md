`gravitino_semantic_model` manages a Gravitino `2.0.0` Semantic Model end to end:
the nested `definition` covers `ai_context`, datasets with their fields, relationships,
metrics and custom extensions as framework list and object models, and comment, property
and definition changes are applied in place. Renaming a model, including moving it to
another schema through `newSchemaName`, is a separate `rename` request, and every update
carries the revision last read as `expectedRevision`, so a concurrent edit fails with an
explicit revision-conflict diagnostic naming the refresh that resolves it.
`gravitino_semantic_model_ossie` imports a standalone Apache Ossie YAML or JSON document
verbatim, and `gravitino_semantic_model_ossie` (data source) exports the document byte
for byte, so an exported document round-trips through a re-import without loss. The
`gravitino_semantic_model`, `gravitino_semantic_models`, `gravitino_semantic_model_revisions`,
`gravitino_semantic_model_metrics` and `gravitino_semantic_model_datasets` data sources
cover reads, revisions, cross-model metrics and table/view dataset associations. Every
operation is gated on `Requires Gravitino >= 2.0.0`, which introduced the Semantic Model
API.
