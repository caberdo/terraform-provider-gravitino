`gravitino_tag` supports the assignment values Gravitino `2.0.0` added: the
create-only `allowed_values` attribute constrains the values a tag may be
assigned with, and the computed `assignment_values` reports the values the
server returns. `gravitino_tag_association` gains an optional `assignments` set
of `{name, value}` entries next to the existing `tags`, and
`gravitino_object_tags` gains an `assignments` list that includes inherited
values. A value-bearing association sends the `application/vnd.gravitino.v2+json`
request; a name-only association keeps the exact v1 payload, and every
value-bearing attribute is rejected on a server older than `2.0.0` with an
explicit diagnostic. Existing configurations and state are unchanged.
