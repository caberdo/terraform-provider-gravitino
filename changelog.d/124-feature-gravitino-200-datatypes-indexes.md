`gravitino_table` accepts the six data-skipping index types Gravitino `2.0.0` added
(`data_skipping_ngrambfv1`, `data_skipping_tokenbfv1`, `data_skipping_text`,
`data_skipping_vector_similarity`, `data_skipping_annoy` and `data_skipping_usearch`), and the
`gravitino_table` / `gravitino_view` column types `variant`, `null`, `geometry`, `geography`,
`geometry(<srid>)` and `geography(<crs>,<algorithm>)`. On an older server those values fail with
an explicit `Requires Gravitino >= 2.0.0` diagnostic instead of the server's opaque `400`. The
`1.3.1` data-skipping index types and the `external` column type keep their existing gate, and the
client now accepts the named-argument `geography(crs, algorithm)` form, whose parameters Gravitino
validates.
