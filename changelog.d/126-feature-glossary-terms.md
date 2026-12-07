`gravitino_term` manages a Gravitino `2.0.0` glossary term end to end, with
`gravitino_term`, `gravitino_terms`, `gravitino_term_bindings`,
`gravitino_term_hierarchy` and `gravitino_term_revision` for reads. Term names are
single path segments and may contain dots, and an import ID splits only on the first
dot, so `my_metalake.session.events` round-trips unchanged. Update requests carry the
revision token from state as `expectedRevision`; a concurrent edit fails with an
explicit revision-conflict diagnostic naming the refresh that resolves it. Every
operation is gated on `Requires Gravitino >= 2.0.0`, which introduced the terms API.
