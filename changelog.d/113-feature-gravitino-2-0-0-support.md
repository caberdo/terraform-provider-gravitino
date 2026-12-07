Gravitino `2.0.0` is supported from the same build, and the acceptance matrix now covers `1.1.1`,
`1.2.1`, `1.3.0`, `1.3.1` and `2.0.0`. `2.0.0` selects policies through tags and removed the direct
associations, so `gravitino_policy_association` and the `gravitino_policy_objects` data source fail
with an explicit diagnostic naming the release and the replacement (`gravitino_tag_association` /
`gravitino_tag_objects`); a refresh drops the association from state and destroy skips the removed
request. The `gravitino_secrets` data source is served from `2.0.0`, which shipped the secrets API
(the 1.4 line never released), and the job live fixture passes the template placeholder argument
`2.0.0` requires.
