Gravitino `2.0.0` adds ontologies and ontology mappings. The new `gravitino_ontology` resource manages a
metalake-scoped ontology with a nested `definition` (`ai_context`, `prefixes`, `requires`, `annotations`
and the `ontology` concepts with their `relationships` and `roles`), plus `comment` and `properties`,
and reports the audit block. `gravitino_ontology_mapping` manages a mapping under
`metalake/catalog/schema/semantic-model`: `ontology`, a nested `definition` with `concept_mappings`
and `nonportable_extensions`, `comment` and `properties`. Renames, comments, properties and
definitions are applied in place through the documented update requests; the recursive
`referentMappings`/`children` subtrees are JSON text because Terraform cannot express recursive
blocks. `ai_context` and every annotation value are JSON text and are compared semantically, so
whitespace and member order never cause drift.

Both resources can be created from a standalone Apache Ossie document through `ossie_document` and
`ossie_format` (`POST .../ossie`); the document is sent verbatim and the definition is filled during
apply, so a YAML or JSON document is never re-encoded. The `gravitino_ontologies`,
`gravitino_ontology`, `gravitino_ontology_mappings`, `gravitino_ontology_mapping` data sources read
the names, one ontology, the mappings of a semantic model or of an ontology, and one mapping;
`gravitino_ontology_ossie` and `gravitino_ontology_mapping_ossie` export the latest document
verbatim for a lossless round trip.

Every surface is gated on `Requires Gravitino >= 2.0.0` and fails on an older server with an explicit
diagnostic instead of the server's opaque response.
