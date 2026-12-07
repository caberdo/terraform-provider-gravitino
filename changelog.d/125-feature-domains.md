`gravitino_domain` manages Gravitino 2.0.0 domains, business areas that group data
assets, glossary terms and knowledge base articles. It supports in-place updates of the
comment, properties, parent, status and backing tag plus an in-place rename, and it binds
or creates the backing tag the domain selects its members with. The `gravitino_domains`,
`gravitino_domain`, `gravitino_domain_objects` and `gravitino_object_domains` data sources
read the domains and their membership. Every call is rejected on a server older than
Gravitino 2.0.0 with an explicit `Requires Gravitino >= 2.0.0` diagnostic.
