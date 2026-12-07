Gravitino `2.0.0` adds the knowledge base API. The new `gravitino_kb_article` resource manages
articles with a nested `body` object (`format` plus `content`, so Markdown or HTML is never
re-encoded as a JSON string), `title`, `status`, the governing `domains`, `terms`, `objects`,
`comment`, `synonyms`, `source_reference` and `properties`, and reports the owner, audit block and
revision token. Shrinking `domains` sends the documented `DELETE .../domains/{domain}` request;
growing it uses `updateDomains`. Term and asset bindings are diffed with `addTerms`/`removeTerms`
and `addObjects`/`removeObjects`.

The `gravitino_kb_article`, `gravitino_kb_articles`, `gravitino_kb_article_terms` and
`gravitino_kb_article_objects` data sources read the metadata, the body and the paginated binding
lists; the binding data sources expose `has_more`. Every surface is gated with
`Requires Gravitino >= 2.0.0` and fails with an explicit diagnostic on an older server instead of
the server's opaque response.
