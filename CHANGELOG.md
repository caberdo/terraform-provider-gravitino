## Unreleased

## [0.15.0] - 2026-12-08

FEATURES:
- The provider now supports Gravitino `1.1.1`, `1.2.0`, `1.2.1`, `1.3.0` and `1.3.1` from one
  build. Resources and data sources that a later release introduced fail on an older server with an
  explicit diagnostic naming the required version instead of the server's opaque `404`/`400`:
  `gravitino_function` requires `1.2.0`; `gravitino_view`, `gravitino_idp_user`,
  `gravitino_idp_group`, `gravitino_principal` and the health data sources require `1.3.0`; a
  `gravitino_role` privilege update requires `1.2.0`; and group owners plus the `FUNCTION` role
  object type and function privileges require `1.3.0`. The acceptance matrix runs against every
  supported release. Apache published no final `1.2.1` image, so the `1.2.1` cell aliases the
  published `1.2.1-rc2` image, which reports version `1.2.1`.
- Gravitino `2.0.0` is supported from the same build, and the acceptance matrix now covers `1.1.1`,
  `1.2.1`, `1.3.0`, `1.3.1` and `2.0.0`. `2.0.0` selects policies through tags and removed the direct
  associations, so `gravitino_policy_association` and the `gravitino_policy_objects` data source fail
  with an explicit diagnostic naming the release and the replacement (`gravitino_tag_association` /
  `gravitino_tag_objects`); a refresh drops the association from state and destroy skips the removed
  request. The `gravitino_secrets` data source is served from `2.0.0`, which shipped the secrets API
  (the 1.4 line never released), and the job live fixture passes the template placeholder argument
  `2.0.0` requires.
- `gravitino_tag` supports the assignment values Gravitino `2.0.0` added: the
  create-only `allowed_values` attribute constrains the values a tag may be
  assigned with, and the computed `assignment_values` reports the values the
  server returns. `gravitino_tag_association` gains an optional `assignments` set
  of `{name, value}` entries next to the existing `tags`, and
  `gravitino_object_tags` gains an `assignments` list that includes inherited
  values. A value-bearing association sends the `application/vnd.gravitino.v2+json`
  request; a name-only association keeps the exact v1 payload, and every
  value-bearing attribute is rejected on a server older than `2.0.0` with an
  explicit diagnostic. Existing configurations and state are unchanged.
- `gravitino_tag_policy_association` attaches a policy to a tag, the governance
  model Gravitino `2.0.0` uses instead of direct policy associations. The new
  resource takes `metalake`, `tag`, `policy` and `selector_type` (`ALL_VALUES` or
  `TAG_VALUE`), plus `selector_value` when the selector is `TAG_VALUE`, and imports
  as `metalake.tag.policy.selector_type[.selector_value]`. The new
  `gravitino_tag_policies` and `gravitino_policy_tags` data sources list the
  associations in both directions. A `404` on destroy is treated as success and a
  `409` on create is idempotent when the existing selector matches. Every surface
  is rejected on a server older than `2.0.0` with an explicit diagnostic, and the
  `gravitino_policy_association` diagnostic now names the new resource.
- `gravitino_policy` supports the seven built-in policy types Gravitino `2.0.0` added:
  `system_iceberg_compaction`, `system_iceberg_orphan_file_removal`,
  `system_iceberg_rewrite_manifests`, `system_iceberg_snapshot_expiration`, `system_row_filter`,
  `system_column_mask` and `system_access_control`. Each type has a typed nested content block;
  `policy_type` accepts the case-insensitive request spelling the API documents and the request
  carries the canonical lower-case form. The provider rejects content of another type and validates
  the mutually exclusive `timeTrigger`/`commitTrigger` modes, `minIntervalMs`, the compaction
  `sortOrder` rules and the option bags before sending a request. Every built-in type fails with an
  explicit `Requires Gravitino >= 2.0.0` diagnostic on an older server; `custom` is unchanged.
  `supported_object_types` is now optional (required for `custom`) and documents that `2.0.0` no
  longer enforces it.
- `gravitino_role` accepts the 19 privileges and three securable object types that Gravitino
  `2.0.0` added to `roles.yaml`: `PROBE_TABLE_LIKE`, `USE_SECRETS`, `INCLUDE_CREDENTIAL_SECRETS`,
  `VIEW_TAG`, `VIEW_POLICY`, `VIEW_SECRET_PROVIDERS`, `CREATE_VIEW`, `SELECT_VIEW`,
  `CREATE_SEMANTIC_MODEL`, `USE_SEMANTIC_MODEL`, `MODIFY_SEMANTIC_MODEL`, `MANAGE_DOMAIN`,
  `USE_DOMAIN`, `CREATE_ONTOLOGY`, `USE_ONTOLOGY`, `MODIFY_ONTOLOGY`, `VIEW_DEFINITION`,
  `CREATE_DEFINITION`, `MANAGE_DEFINITIONS`, and the securable object types `DOMAIN`,
  `SEMANTIC_MODEL` and `ONTOLOGY`. The `gravitino_roles` data source accepts the same object types
  as `resource_type`. Every new value is rejected on an older server with an explicit
  `Requires Gravitino >= 2.0.0` diagnostic that names the offending privilege or object type,
  instead of the server's opaque `400`; the existing `1.3.1` values keep working unchanged.
- `gravitino_catalog`, `gravitino_schema` and `gravitino_fileset` gain optional
  `secret_bindings` and `secret_references` maps that declare secret properties
  through Gravitino's secrets API. A binding carries a provider and a sensitive
  `plaintext` that the server writes through the provider; a reference carries a
  provider and its locator attributes. The provider sends both in the create
  request and applies each change in place with exactly one `setSecretBinding` or
  `setSecretReference` update; removing an entry removes the property. `plaintext`
  is write-only: it is never logged, never refreshed from the API and never
  returned by it. All four attributes require Gravitino `2.0.0` or newer and fail
  with an explicit diagnostic on an older server. The new
  `gravitino_secret_providers` data source lists the registered providers with
  their name and type, and also requires Gravitino `2.0.0` or newer.
- `gravitino_fileset` changes its `type` in place on Gravitino `2.0.0` or newer,
  through the `updateType` request: converting `managed` to `external` and back
  keeps the fileset identity, its storage location and its files. Converting to
  `external` retains the data when the fileset is destroyed; converting to
  `managed` hands the data to Gravitino, which then deletes it on destroy. An
  older server cannot change the type, so the same change still plans a
  replacement there, warns in the plan that it requires Gravitino `>= 2.0.0`, and
  drops the existing fileset (and a managed fileset's data) first.
- `gravitino_job` and the `gravitino_job`/`gravitino_jobs` data sources expose the Gravitino
  `2.0.0` job additions: `runtime_job_template` (the resolved template that was submitted, with the
  placeholders replaced), and the captured `stdout`/`stderr` output, which is only fetched by an
  opt-in `include_output = true` with optional `output_max_lines`/`output_max_bytes` caps. The
  `gravitino_jobs` data source also accepts the `queued_after`, `started_after`, `finished_after`,
  `sort_by` and `sort_order` filters, and sends `job_template` to the server as `jobTemplateName`.
  Without `include_output` no output parameter is sent and `stdout`/`stderr` stay null, so a plan
  never pulls large logs. The output is not marked sensitive: it is opt-in, and a job's logs are
  part of the state the run produces. Every new field and argument requires Gravitino `>= 2.0.0`
  and fails with an explicit diagnostic on an older server; `runtime_job_template` is null there.
- `gravitino_table` accepts the six data-skipping index types Gravitino `2.0.0` added
  (`data_skipping_ngrambfv1`, `data_skipping_tokenbfv1`, `data_skipping_text`,
  `data_skipping_vector_similarity`, `data_skipping_annoy` and `data_skipping_usearch`), and the
  `gravitino_table` / `gravitino_view` column types `variant`, `null`, `geometry`, `geography`,
  `geometry(<srid>)` and `geography(<crs>,<algorithm>)`. On an older server those values fail with
  an explicit `Requires Gravitino >= 2.0.0` diagnostic instead of the server's opaque `400`. The
  `1.3.1` data-skipping index types and the `external` column type keep their existing gate, and the
  client now accepts the named-argument `geography(crs, algorithm)` form, whose parameters Gravitino
  validates.
- `gravitino_domain` manages Gravitino 2.0.0 domains, business areas that group data
  assets, glossary terms and knowledge base articles. It supports in-place updates of the
  comment, properties, parent, status and backing tag plus an in-place rename, and it binds
  or creates the backing tag the domain selects its members with. The `gravitino_domains`,
  `gravitino_domain`, `gravitino_domain_objects` and `gravitino_object_domains` data sources
  read the domains and their membership. Every call is rejected on a server older than
  Gravitino 2.0.0 with an explicit `Requires Gravitino >= 2.0.0` diagnostic.
- `gravitino_term` manages a Gravitino `2.0.0` glossary term end to end, with
  `gravitino_term`, `gravitino_terms`, `gravitino_term_bindings`,
  `gravitino_term_hierarchy` and `gravitino_term_revision` for reads. Term names are
  single path segments and may contain dots, and an import ID splits only on the first
  dot, so `my_metalake.session.events` round-trips unchanged. Update requests carry the
  revision token from state as `expectedRevision`; a concurrent edit fails with an
  explicit revision-conflict diagnostic naming the refresh that resolves it. Every
  operation is gated on `Requires Gravitino >= 2.0.0`, which introduced the terms API.
- Gravitino `2.0.0` adds the knowledge base API. The new `gravitino_kb_article` resource manages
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
- `gravitino_semantic_model` manages a Gravitino `2.0.0` Semantic Model end to end:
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
- Gravitino `2.0.0` adds ontologies and ontology mappings. The new `gravitino_ontology` resource manages a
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
- Gravitino `2.0.0` extends the shared metadata object type enums. `gravitino_tag_association`, the
  `gravitino_object_tags` data source, `gravitino_policy.supported_object_types`, the
  `gravitino_object_policies` data source, `gravitino_statistics` and `gravitino_credentials` now
  accept `SEMANTIC_MODEL` and `ONTOLOGY`, and `gravitino_owner` accepts `DOMAIN`, `GLOSSARY_TERM` and
  `KNOWLEDGE_BASE_ARTICLE`. Every new value is rejected on an older server with an explicit
  `Requires Gravitino >= 2.0.0` diagnostic instead of the server's opaque `400`; the existing `1.3.1`
  values keep working unchanged and the `gravitino_policy_association` resource remains limited to
  servers that still serve direct policy associations.
- The provider gains an optional `active_roles` set that sends Gravitino's
  `X-Gravitino-Active-Roles` header on every request, narrowing each call to the union of just the
  listed roles instead of every role the caller holds. Names are sorted and percent-encoded as the
  Gravitino documentation requires, so non-ASCII names, commas and a literal `%` are supported; an
  unset or empty set sends no header. `active_roles` requires Gravitino `2.0.0` or newer and fails the
  provider configuration with an explicit diagnostic on an older or unidentifiable server. It is a
  per-provider setting, so use a second provider block with an `alias` to vary the active roles per
  resource. Can also be set through the comma-separated `GRAVITINO_ACTIVE_ROLES` environment variable.

BUG FIXES:
- `gravitino_idp_user` updates a password on Gravitino `2.0.0` again, using
  `PUT /idp/users/{user}/password` with `newPassword` (and, for a self-service change, the new optional
  sensitive `old_password`); servers before `2.0.0` keep the old `PUT /idp/users/{user}` request with
  `password`. The resource and its data source now expose `enabled`, which Gravitino `2.0.0` added and
  updates through `PUT /idp/users/{user}/enabled`; on older servers a non-default `enabled` value or
  `old_password` fails with an explicit `Requires Gravitino >= 2.0.0` diagnostic instead of being
  ignored. Existing state needs no migration: `enabled` defaults to `true`, the value older servers
  always report.
- `gravitino_policy` with `policy_type = "system_access_control"` now applies on Gravitino `2.0.0`. The
  server returns the access-control privilege enum in lowercase (`select_table`) while the schema
  plans the canonical uppercase form, which made every create fail with "Provider produced
  inconsistent result after apply"; the read path now maps the privileges back to uppercase. The
  live test creates a real `gravitino_role` for `applicable_roles` instead of naming a role that a
  fresh metalake does not have.
- `gravitino_catalog`, `gravitino_schema` and `gravitino_fileset` keep a configured
  property value in state when Gravitino `2.0.0` omits or masks it in the API
  response. The server omits reserved and hidden properties and returns other
  hidden values (credentials, for example) as `******`; storing that mask failed
  the apply with "inconsistent values for sensitive attribute" on a catalog and
  caused a perpetual diff on a schema or fileset. The configured value now stays
  in state, and one warning names the keys the server did not return, because a
  change made outside Terraform to those keys cannot be detected.

CHORES:
- The CI, release and coverage tooling moves to `caberdo/terraform-provider-kit` at `v0.17.0`.
  Its weekly maintenance check no longer asks the supported-versions matrix for stable releases below
  the declared support floor, so a young support window no longer produces a version-matrix issue that
  cannot be fixed without testing releases the provider does not support.

## [0.14.0] - 2026-11-17

SECURITY:
- **The module now requires Go 1.27.4, which closes GO-2026-6859.** `net/http` in Go 1.27.3 has a
  header race in `MaxBytesReader` that a remote peer can turn into an HTTP/1 server crash. The
  provider and its acceptance harness both reach the affected code through `net/http`, so the
  `Vulnerability Scan` job failed on a module declaring Go 1.27.3 even though the dependency set was
  unchanged. `go.mod` now declares `go 1.27.4`, the version the other providers in the family
  already build with, and `govulncheck ./...` reports no reachable vulnerability. No provider
  behaviour, schema or state changes.

CHORES:
- **The project moves from Apache-2.0 to the MIT License.** `LICENSE` now holds the MIT text;
  `NOTICE` records the upstream works the project derives from and which third-party material the
  MIT licence does not cover; `README.md`, `.github/CONTRIBUTING.md`, `.github/SECURITY.md` and
  `.github/OPENSSF-BEST-PRACTICES.md` state MIT. Releases up to and including `0.13.0` stay
  available under Apache-2.0; this applies from this release onward. `main.go` was rewritten against
  the public `providerserver` API so no MPL-2.0 source remains in the entry point. The workflow
  configuration under `.github/workflows/` adapted from an AGPL-3.0 project has been replaced by the
  shared MIT-licensed reusable workflows from `caberdo/terraform-provider-kit`, so no AGPL-3.0
  material remains. No provider behaviour, schema or state changes.
- The CI, release and coverage tooling now comes from `caberdo/terraform-provider-kit` at
  `v0.16.0`. The released version is the last git tag rather than a `VERSION` file, every pull
  request that changes code, workflows, docs or examples adds a fragment under `changelog.d/`, and
  the README install constraint and changelog headings were repaired where they disagreed.
- The repository now runs a **weekly maintenance pipeline**: it reports which upstream release the
  supported-versions matrix does not cover, runs the acceptance suite against that release as a
  canary so a version bump can be judged as a matrix edit or a code change, and reports when the
  repository is behind the shared CI kit or pins two different kit versions. Findings appear as one
  issue per category and close themselves when resolved; nothing is bumped automatically.

## [0.13.0] - 2026-10-27

BREAKING CHANGES:
- **`gravitino_metalake` and `gravitino_catalog` no longer force-drop by default (issue #78, epic #84).**
  Both resources gain `force_destroy`, defaulting to `false`. A destroy now sends `force=false`.
  The provider first disables the object (removing no metadata), which Gravitino requires even for
  an empty object, and then refuses to drop one that still contains catalogs or schemas; it reports
  a diagnostic that names `force_destroy` and the command that retries the destroy after it is
  enabled, and restores the previous in-use state when the drop is refused, instead of silently
  cascading to objects Terraform may not manage.
  **Upgrade path:** add `force_destroy = true` to every `gravitino_metalake` and `gravitino_catalog`
  whose `terraform destroy` must keep removing nested objects, or remove those objects first.
  Existing state stays valid — the attribute defaults to `false` — and imported resources adopt the
  same safe default.

DEPRECATIONS:
- **`gravitino_roles_list` is deprecated in favour of `gravitino_metalake_roles` (issue #80).**
  `gravitino_metalake_roles` lists every role in one metalake with the same `metalake` and `names`
  arguments, and follows the `gravitino_<scope>_<plural>` shape the rest of the surface uses.
  `gravitino_roles_list` keeps its current behaviour and will be removed in the next major release;
  migrate by renaming the data source type in the configuration.

SECURITY:
- **The released binary no longer reaches any known vulnerability (issue #73, epic #85).** `go.mod`
  now requires Go **1.27.3**, whose `crypto/x509` fix closes GO-2026-6809, and
  `golang.org/x/net` **v0.60.0**, which closes the five HTTP/2 advisories GO-2026-6603,
  GO-2026-6610, GO-2026-6611, GO-2026-6612 and GO-2026-6617. `govulncheck ./...` reports no
  vulnerability reachable from the provider. A `Vulnerability Scan` CI job runs the same scan on
  every pull request and on `main`; it is a prerequisite of the `Test` job, so reintroducing a
  reachable advisory fails the pipeline instead of being noticed by hand.

FEATURES:
- **`in_use` on `gravitino_metalake` and `gravitino_catalog` (issue #71, epic #84).** Both resources
  expose the Gravitino in-use flag as an Optional+Computed boolean that is written through the
  existing PATCH endpoints (`{"inUse": ...}`), so a catalog or metalake can be disabled during
  maintenance without dropping its metadata and re-enabled later. The create path defaults an
  omitted value to `true` (Gravitino's creation default) and sends the PATCH only for `false`; an
  in-place change is a PATCH, never a replacement. Gravitino returns no top-level `inUse` field;
  the same state is exposed only as the reserved `in-use` property, which the resource filters out
  as server-managed, so the provider does not detect a change made outside Terraform. State records
  what the provider last wrote, an imported object reports `true` (the creation default) until it
  is written, and the `gravitino_metalake`/`gravitino_catalog` data sources expose the server value
  in `properties`. The schema description and generated docs state this caveat explicitly.
- **Statistics are writable through Terraform (issue #70, epic #83).**
  `gravitino_statistics` and `gravitino_partition_statistics` manage the custom statistics of a
  metadata object and of a table's partitions. Both read `listStatistics` / `listPartitionStatistics`
  before every apply and send only what changed: differing entries through `updateStatistics` /
  `updatePartitionStatistics` (`PUT`) and entries removed from the configuration through
  `dropStatistics` / `dropPartitionStatistics` (`POST`, because the API has no `DELETE` for
  statistics). Read keeps only modifiable, non-reserved statistics, so catalog-supplied values never
  reach state and are never dropped. Gravitino's refusals become actionable diagnostics: `409
  UnmodifiableStatisticException` explains that the underlying catalog owns the statistic, `501
  UnsupportedOperationException` that the catalog does not implement statistics at all. Statistic
  names are validated in the plan (`custom-` prefix, at most 128 characters), which is the only
  shape Gravitino 1.3.x accepts, instead of the server's opaque `400 IllegalStatisticNameException`.
  Both resources support import with `metalake.object_type.object_full_name` and
  `metalake.catalog.schema.table`.
- **Statistics value typing is fixed and documented.** `statistics` is a map of strings and
  `partitions` a map of maps of strings: the API's `updates`/`statistics` objects are untyped JSON
  (`additionalProperties: {}`), the provider writes every value as a JSON string and renders a value
  read back as a string (a non-string value as its JSON encoding).
- **Metadata-governance associations are usable from Terraform (issues #68, #69, epic #82).**
  `gravitino_tag_association` and `gravitino_policy_association` attach existing tags or policies
  to a catalog, schema, table, view, column, fileset, topic, model or function and detach them
  again. Both resources update in place through `associateTags` / `associatePolicies`
  (`tagsToAdd`/`tagsToRemove`, `policiesToAdd`/`policiesToRemove`) and destroy by sending one
  remove request, because the API has no `DELETE` for an association; a 404 is treated as success.
  Read uses the detailed listing and ignores inherited associations, so a resource records only the
  attachments it owns and never tries to detach one that belongs to an ancestor. The policy
  resource also reads each policy before attaching it and rejects an object type the policy does
  not list in `supported_object_types` with a diagnostic naming the allowed types, instead of the
  API's opaque `400`. Both resources validate the shared `metadataObjectType` enum, reject VIEW
  (and FUNCTION for policies) against a server older than 1.3.1 with an explicit version
  diagnostic, and support import with `metalake.object_type.object_full_name`.
- **New data sources for both associations.** `gravitino_object_tags` and
  `gravitino_object_policies` list the tags or policies attached to one metadata object (including
  inherited ones); `gravitino_tag_objects` and `gravitino_policy_objects` list the metadata objects
  a tag or policy is directly attached to. Object types are canonicalised to the upper-case API
  spelling in the results.

BUG FIXES:
- **`gravitino_statistics` and `gravitino_partition_statistics` decoded a schema that does not
  exist.** `models.Statistics` expected `type`/`properties`, which no published Gravitino release
  returns. The data sources now expose the `Statistic` schema of `statistics.yaml` — `value` as a
  string (non-strings as their JSON encoding), `reserved`, `modifiable` and `audit` — and keep a
  numeric value such as `{"value": 42}` instead of failing to decode the whole listing.
- **Policy object listing decoded the wrong schema.** `ListObjectsForPolicy` expected an
  `identifiers` array, but `GET /metalakes/{metalake}/policies/{policy}/objects` returns
  `metadataObjects`; the `gravitino_policy_objects` data source now sees the real list. The
  policy-for-object listing requests `?details=true`, which is the only form that distinguishes a
  direct attachment from an inherited one.

ENHANCEMENTS:
- **HTTP requests survive a briefly unavailable or rate-limiting server (issue #77, epic #85).** The
  provider gains a `timeout` attribute (a Go duration such as `"60s"`, default `30s`, also read
  from `GRAVITINO_TIMEOUT`) and the client retries a transient failure up to three times with
  exponential backoff and jitter: `429`, `500`, `502`, `503`, `504` and a reset connection,
  honouring `Retry-After` up to a 2 s cap. Only requests that are safe to repeat are retried —
  `GET`, `PUT`, `PATCH`, `DELETE` and the two read-only catalog connection probes — so a create
  (`POST`) is never repeated and a `503` after a committed write cannot duplicate an object. Each
  retry is logged at `WARN` with the attempt, status and delay. A request that exceeds `timeout`
  now fails with an error naming the configured duration, and every request carries
  `User-Agent: terraform-provider-gravitino/<version>` so a server operator can identify provider
  traffic.

## [0.12.0] - 2026-10-22

BUG FIXES:
- **`gravitino_table` plans with unknown nested blocks.** The resource and data source models now
  represent `column`, `sort_order`, `distribution`, `partitioning` and `index` with the Plugin
  Framework list/object types instead of Go slices, so a plan whose block value is not known yet
  (for example a `dynamic` block over an apply-time value) no longer fails with
  `Value Conversion Error ... Target Type: []models.ColumnTFSDK` (issue #66). A regression test
  plans an unknown `column` block through Terraform Core, and a schema/model test keeps the slice
  model and the framework boundary model in lockstep.
- **`gravitino_view` plans with unknown columns and representations.** The resource and data source
  models use the same framework list types, so an unknown `column` or `representation` list no
  longer fails with the same conversion error; a regression test plans both through Terraform
  Core.

## [0.11.0] - 2026-10-22

BUG FIXES:
- **`gravitino_table` always sends `distribution.funcArgs`.** Gravitino's
  `JsonUtils.DistributionDeserializer` dereferences `node.get("funcArgs")` without a null
  check, so a create request that omitted the member failed with `400 Malformed json
  request` and a `NullPointerException`, as reported for a `lakehouse-iceberg` (REST)
  catalog in issue #64. `models.Distribution` now marshals a nil argument list as the
  schema default `[]`, and regression tests pin both that payload (a distribution with
  only `number`) and the server-default path where the block is omitted.

## [0.10.0] - 2026-10-19

ENHANCEMENTS:
- **The README coverage badge and block are generated.** `scripts/coverage-readme.sh` renders the
  badge and the per-scope block from `.github/coverage-baseline.txt` (`make coverage-readme`), so
  the number the README publishes is the one the coverage gate enforces; `make coverage-readme-check`
  exits non-zero when the committed README has drifted from the baseline. The hand-written coverage
  table and its three ad-hoc figures are gone.
- **CI publishes coverage, unit and merged.** `make coverage`, `make coverage-html` and
  `make coverage-merge` (`scripts/coverage-summary.sh`, `scripts/merge-coverage.sh`) render Go
  cover profiles as per-package Markdown tables, weakest package first. `merge-coverage.sh` keys
  blocks by position, so the merged profile has one line per block whatever the inputs, and
  `coverage-summary.sh` rejects any other shape (exit 2) instead of printing a wrong number. The
  `test` job publishes the unit profile in its job summary; the `Coverage` job (pull requests) and
  the `acceptance` job (`main`) merge it with the profile the instrumented acceptance container
  writes — 83.4% merged.
- **A coverage floor fails a pull request that drops it.** `.github/coverage-baseline.txt` records
  the merged coverage of `internal/client`, `internal/models`, `internal/provider` and the total
  against a per-scope floor; `make coverage-gate` (`scripts/coverage-gate.sh`) prints a
  coverage/floor/delta table, names every scope below its floor, and exits 2 — never 0 — when the
  profile is absent, the baseline cannot be parsed, or a scope named in the baseline is missing
  from the profile. The new `Coverage` job runs it (and `coverage-readme.sh --check`, so the
  published README block cannot drift) on every pull request after the acceptance container, so
  the floor is never compared against a unit-only number. The `Coverage` job runs the container
  against the newest supported server (`GRAVITINO_VERSION` from `.github/gravitino-versions.txt`),
  so it is never compared against a 1.3.0 run either. Floors sit below the measurement (total
  83.4% measured, 82.5 enforced) so environment jitter cannot fail a run on its own.
- **The measured coverage gaps are closed.** Merged coverage rose from 79.2% to **83.4%**
  (6387/7661; 86.8% of the `go.mod` toolchain's statements for the same block set), and eight
  previously weak areas are now gated scopes: `internal/datasources/schema` 8.1% → 94.6%,
  `internal/provider` 70.3% → 94.6%, `internal/client/auth` 45.9% → 76.7% (the Kerberos/SPNEGO
  provider, its transport and its failure paths), `internal/datasources/policy` 50.4% → 86.1%,
  `internal/datasources/role` 62.7% → 85.6%, `internal/datasources/fileset` 66.3% → 86.5%,
  `internal/datasources/partition` 68.8% → 92.2% and `internal/resources/partition` 70.8% →
  92.4%. Every mock payload is the `examples:` block of the matching OpenAPI spec;
  `internal/datasources/secrets` stays deliberately ungated because it wraps the Gravitino 1.4
  secrets API, which the supported servers cannot serve. The 80% milestone is met; 90% is next.
- **`main` repeats the coverage gate in the newest acceptance cell.** The version-list job now also
  emits `latest` (version-sorted max of `.github/gravitino-versions.txt`) and the acceptance job
  runs `scripts/coverage-gate.sh` on the merged profile only in that cell; the older cells are not
  gated because they legitimately skip the version-gated tests. The combined-coverage step now
  fails when either profile is missing — naming the input — instead of exiting 0, so the gate
  never reports "profile not found" in place of the real cause.
- **OpenSSF Scorecard.** The supply-chain assessment now runs weekly, on pushes to `main` and on
  branch-protection changes, publishes its result for the README badge and uploads the SARIF to
  code scanning.
- **CI hygiene.** Every pinned action comment now names the release its SHA belongs to, and
  Dependabot may only bump `golang` in the compose stack, so the Gravitino server image stays on
  the version `.github/gravitino-versions.txt` drives. The gosec summary step no longer trips
  `actionlint` (shellcheck `SC2086`/`SC2129`), so the workflow passes the linter cleanly.

DOCUMENTATION:
- **Documentation pack.** `ARCHITECTURE.md` describes the package layout, request flow,
  authentication and version-gating layers; `GOVERNANCE.md` records roles, decision making and
  release authority; `ROADMAP.md` states the supported Gravitino versions and planned surface;
  `NOTICE` lists the upstream works this project derives from and their licences.
- **OpenSSF evidence pack.** `.github/OPENSSF-BEST-PRACTICES.md` answers the OpenSSF Best
  Practices criteria with references to the files and commands that satisfy them.
- **Contribution and security guides expanded.** `.github/CONTRIBUTING.md` and
  `.github/SECURITY.md` now cover development setup, review conventions and the provider's
  security model.
- **`README.md` links the documentation set** from a new `Project documents` section and reports the
  coverage construction the floor enforces, per scope, with the measured numbers.

## [0.9.0] - 2026-10-08

FEATURES:
- **`gravitino_policy` data source.** Reads a single policy by `metalake` and `name`,
  exposing `comment`, `policy_type`, `enabled`, `supported_object_types`, `properties`,
  `custom_rules` and `audit`. This completes the documented "get + list" pair for every
  resource (`gravitino_policies` lists them); docs and an example are generated.

BUG FIXES:
- **`gravitino_table` no longer drops properties on an unrelated update.** `properties`
  now carries `UseStateForUnknown` and the update path skips property reconciliation when
  the planned map is unknown, so changing another attribute with `properties` left
  unconfigured no longer sends a `removeProperty` for every stored key (regression test
  added).
- **Function data types are validated and version-gated like columns.** `gravitino_function`
  parameter, return type and return column data types are parsed with the same rules as
  table/view columns, and the `external` data type is refused on Gravitino < 1.3.1 with an
  explicit diagnostic instead of the server's opaque 400. Parameter default values keep
  accepting arbitrary JSON expressions.
- **`gravitino_model`, `gravitino_model_version` and `gravitino_view` keep the planned
  properties** on create/update instead of adopting the server map wholesale, avoiding
  "Provider produced inconsistent result after apply" and property drift.
- **`gravitino_catalog` sets a null `audit`** when the server omits it, instead of leaving
  the computed value unknown.
- **Silent data loss in `gravitino_statistics` / `gravitino_partition_statistics`** fixed: a
  conversion failure is now reported as a diagnostic instead of dropping the record.
- **OAuth client-credentials refresh is single-flight** and clamps a non-positive
  `expires_in`, so concurrent requests share one token and a misreported expiry no longer
  forces a refresh per request. Kerberos: the transport base is set under a lock, `Close` is
  nil-safe, `KRB5_CONFIG` errors are surfaced and the `Negotiate` scheme match is
  case-insensitive.
- **Error and state consistency:** health and partition-statistics data sources use the
  shared `client.NewResourceError`; `gravitino_metalakes` returns an empty list rather than
  null; the HTTP error decoder only treats a JSON body as a Gravitino error envelope when it
  carries a `type`/`message`.

ENHANCEMENTS:
- **Client errors name the request:** request and decode failures now read
  `<METHOD> <path> failed: ...` (never the body), making bad routes and proxies far easier
  to diagnose.
- **`client.New` validates the URI** (scheme must be http/https, host must not be empty).
- **`gravitino_idp_group.users` is guarded against an unknown plan** so it cannot wipe
  membership, and every compound `id` uses the shared `models.CompoundID` plan modifier,
  which is rename-aware.
- **The live acceptance pre-check authenticates like the provider** (`GRAVITINO_*`), so the
  gate works against a secured server.
- **Provider `auth` documentation** mentions `none` and the `GRAVITINO_USER` fallback.

INTERNAL / TOOLING:
- Dependency and toolchain updates: `go.mod` go directive 1.27.1, refreshed `golang.org/x/*`,
  `google.golang.org/grpc`, `protobuf` and HashiCorp libraries.
- CI: example validation now actually runs (`hashicorp/setup-terraform` plus a fail-closed
  script), a generated-docs drift gate, pinned `golangci-lint` and `goreleaser`, a coverage
  artifact, `go mod tidy`/`verify`, a cross-platform build, and a `dependency-review` job.
- Deduplication: shared `client.FromProviderData` (Configure), `models.AuditToObjectValue`,
  `internal/tfutil`, `internal/resources/resourceutil` (import IDs), client path builders, a
  shared function-definition schema, and `internal/resources/resourcetest`; dead models
  removed.
- Repository hygiene: aligned the repository and registry URLs, added `.editorconfig` and
  `CODEOWNERS`.

## [0.8.0] - 2026-10-02

FEATURES:
- **Catalog connection testing:** New `gravitino_catalog_connection_test` data source. It
  either tests a proposed catalog configuration (`name`, `type`, optional
  `catalog_provider`, `comment`, `properties`) via
  `POST /metalakes/{metalake}/catalogs/testConnection` (Gravitino 1.3.0 or newer), or the
  stored configuration of an existing catalog (`catalog`) via
  `POST /metalakes/{metalake}/catalogs/{catalog}/testConnection`, which requires Gravitino
  1.3.1 or newer and is rejected with a clear diagnostic on older servers. The result is
  exposed as `success` plus the sanitized server `message`; a completed but failed test is
  not a Terraform error.
- **`gravitino_table` and `gravitino_view` columns accept the Gravitino `external`
  data type (Gravitino 1.3.1).** `internal/models/datatype.go` now models the
  `ExternalType` variant of `datatype.yaml#/DataType`
  (`{"type": "external", "catalogString": "<catalog type>"}`), including nested
  occurrences inside struct, list, map and union types; the example in the spec
  misspells the key (`externalType`), the declared property `catalogString` is
  authoritative. The provider detects the server version once at
  `provider.Configure` with `GET /api/version` (best effort: an undetected
  version is treated as current) and refuses an external column type against a
  server older than 1.3.1 with an explicit diagnostic instead of the server's
  opaque HTTP 400 (`client.CheckExternalTypesSupported`,
  `client.SupportsExternalType`).
- **`gravitino_table` supports the Gravitino v1.3.1 index additions.** The `index`
  block gained an optional `properties` map for custom index parameters (for
  example the `granularity` of a ClickHouse data-skipping index) and the
  `index_type` validator accepts the new `data_skipping_minmax`,
  `data_skipping_bloom_filter` and `data_skipping_set` values. Both require
  Gravitino v1.3.1; v1.3.0 does not accept them. The server version is verified
  when a create uses either (`client.CheckIndexesSupported`, `GET /api/version`):
  against a server older than 1.3.1 the create fails with an explicit
  "require Gravitino >= 1.3.1" diagnostic instead of the API's opaque error.
  Changing an index still replaces the table, because the API has no index
  update request.
  Only the configured property keys are tracked: the state keeps them even when a
  catalog drops one, and keys a catalog adds on its own are not surfaced, so the
  immutable index block cannot drift into a replacement on every plan. An
  explicitly empty map stays an empty map.
- **`gravitino_iceberg_rest_service` data source (Gravitino 1.3.1+).** Discovers the
  Iceberg REST service endpoint the server advertises via `GET /api/system/iceberg-rest`,
  optionally scoped to a `metalake`; `uri` is null when the server advertises none for the
  requested metalake. The read verifies the server version
  (`models.ServerVersionAtLeast`, `GET /api/version`) and a 404 from the endpoint is mapped
  to the same explicit "requires Gravitino >= 1.3.1" diagnostic, so a 1.3.0 server never
  surfaces a raw HTTP 404.

ENHANCEMENTS:
- **`gravitino_principal` exposes `service_admin`.** Gravitino 1.3.1 added
  `serviceAdmin` to `GET /api/authn/me` (operation id `getAuthenticatedUser`),
  so the data source now reports whether the configured credential is a
  Gravitino service administrator. Servers predating 1.3.1 omit the field, so
  `service_admin` is then `false`.
- **`gravitino_statistics` and `gravitino_credentials` accept `VIEW` and
  `FUNCTION` as `resource_type`.** Gravitino 1.3.1 added both to the shared
  `metadataObjectType` path parameter used by the statistics and credentials
  endpoints (`models.StatisticsObjectTypes`, `models.CredentialObjectTypes`).
  Both data sources keep static enum validators that accept the union of the
  1.3.0 and 1.3.1 values and verify the server version at read time
  (`client.CheckMetadataObjectTypeSupported`, `GET /api/version`): against a
  server older than 1.3.1 a VIEW/FUNCTION read fails with an explicit
  "requires Gravitino 1.3.1 or newer" diagnostic instead of the endpoint's
  opaque 400. The two lists stay separate constants, as the provider
  deliberately keeps credential-specific enums.
- **`gravitino_policy` supports the `VIEW` and `FUNCTION` object types.** Gravitino 1.3.1
  adds both to `PolicyContentBase.supportedObjectTypes`; `supported_object_types` now
  accepts the union of the 1.3.0 and 1.3.1 enums. The validator and its description
  derive from `models.PolicyObjectTypes`, so they cannot drift from the spec. Against a
  server older than 1.3.1 a create/update naming these two values fails with an explicit
  "require Gravitino >= 1.3.1" diagnostic (`client.CheckPolicyObjectTypesSupported`,
  `GET /api/version`) instead of the API's opaque 400.
- **Documented the Gravitino 1.3.0 vs 1.3.1 compatibility matrix.** `AGENTS.md` and the
  provider index page now list which attributes, data sources and endpoints need
  Gravitino >= 1.3.1 and how the provider behaves on 1.3.0, including the
  on-demand `GET /api/version` check that turns a 1.3.1-only value into an explicit diagnostic
  instead of an opaque server `400`. The acceptance-test image tag is parameterised through
  `GRAVITINO_VERSION` (default `1.3.0`), and the CI acceptance job runs the suite against
  both 1.3.0 and 1.3.1.

FIXES:
- **Changing an index of a table whose configuration omits the index `name` now
  replaces the table.** The replacement detection skipped the `index` block
  whenever a planned index name was unknown, which it always is when `name` is
  omitted and the catalog assigns it. Changing `index_type` or `field_names` in
  such a configuration planned an in-place update that applied nothing and then
  failed with "Provider produced inconsistent result after apply" against the
  refreshed index. The catalog-assigned name no longer hides the other fields;
  a configured name still takes part in the comparison.
- **A bare structural kind name is no longer accepted as a column type.**
  `ParseDataType` matched the string `"external"` (and `"struct"`, `"list"`,
  `"map"`, `"union"`, `"unparsed"`) with the primitive type pattern, so
  validation was bypassed and the provider sent a malformed object such as
  `{"catalogString":"","type":"external"}` or `{"fields":null,"type":"struct"}`
  instead of failing. Structural types must be written as a JSON object, for
  example `type = jsonencode({ type = "external", catalogString = "..." })`.

## [0.7.0] - 2026-09-25

_Releases 0.5.0 through 0.6.2 were tagged without changelog entries._

BREAKING CHANGES:
- **Order-insensitive collections are now `set` attributes.** Attributes that
  Gravitino treats as unordered collections were modeled as lists, causing
  "inconsistent result after apply" when the server returned them in a different
  order than configured (e.g. role privileges on update). The following are now
  sets: `gravitino_role` `securable_objects`/`privileges`, `gravitino_user` and
  `gravitino_group` `roles`, `gravitino_idp_user` `groups`,
  `gravitino_idp_group` `users`, `gravitino_policy` `supported_object_types`,
  `gravitino_model_version` `aliases` (resources and data sources).
- **`gravitino_credentials` now models the real credential list.**
  `GET /metalakes/{metalake}/objects/{type}/{name}/credentials` returns
  `credentials`, a list of `{credentialType, expireTimeInMs, credentialInfo}`
  objects. The data source read a single `credential` object with
  `type`/`value`/`expireTime`, so against a real Gravitino every attribute came
  back empty. The data source now exposes `credentials` (list of objects) with
  `credential_type`, `expire_time_in_ms` (number, `0` means no expiry) and
  `credential_info` (sensitive map of credential type specific key/values). The
  attributes `type`, `value` and `expire_time` no longer exist.
- **`gravitino_principal` no longer exposes `roles`.** `GET /api/authn/me` returns
  `{code, principal}` only, so `roles` could never be populated (it was always an
  empty list). Use `data.gravitino_roles` for role information.
- **`gravitino_roles` now exposes `names`.** `GET
  /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/roles`
  returns a `NameListResponse` (`{code, names}`), not role objects. The data source
  decoded a non-existent `roles` list of `{name, privileges, securable_object}`
  objects, so against a real Gravitino every result was empty. The `roles` attribute
  no longer exists; use `names` (list of role names).
- **`gravitino_role` `properties` and `name` force replacement.** Gravitino v1.3.0
  has no role rename or role property update endpoint (the only role write endpoint
  is `PUT /metalakes/{metalake}/permissions/roles/{role}` for a privilege override),
  so changing `name` or `properties` now destroys and recreates the role. Previously
  a `properties` change was silently dropped, which produced a perpetual diff and
  failed applies.

- **`gravitino_job` now models a job *run*.** Gravitino models jobs as job runs of a
  job template: `POST /metalakes/{metalake}/jobs/runs` starts one and the server
  assigns the id, so a user-supplied job name cannot exist. The resource is configured
  with `metalake`, `job_template` and `job_conf`, exposes `job_id`, `status`,
  `queued_at`, `started_at`, `finished_at` and `audit` as computed values, and uses
  `metalake.<job_id>` as its id (import with `metalake.job_id`); `name`, `template`,
  `parameters` and `schedule` no longer exist. Every configured attribute forces a
  replacement (a new run) and destroy *cancels* the run, because the API has no delete
  (`DELETE /jobs/runs/{jobId}` answers 405).
- **`gravitino_job_template` now models the real template object.** Registering sends
  `{"jobTemplate": {...}}` with `job_type` (`shell`/`spark`) plus that variant's fields
  (`executable`, `arguments`, `environments`, `custom_fields`, `scripts` for shell;
  `class_name`, `jars`, `files`, `archives`, `configs` for spark). The attributes
  `template`, `parameters` and `properties` are gone: the previous body was rejected by
  a real server with `Unrecognized field "name" (class ...JobTemplateRegisterRequest)`,
  and the register response is a bare `{code}`, so create now reads the template back.
  Updates use rename/updateComment/updateTemplate and `job_type` forces replacement
  (the variants are distinct object types). Gravitino refuses to delete a template that
  still has active job runs (HTTP 409 `InUseException`), so destroy the jobs first.
- **`gravitino_job`/`gravitino_jobs` data sources follow the run model:** the get data
  source takes `job_id` instead of `name`; the list data source returns job runs.
- **Internal design notes moved out of `docs/`** (`docs/superpowers/**`,
  `docs/live-acceptance-tests.md` → `contributing/`), because the Terraform Registry
  publishes everything under `docs/` as provider documentation.
- **Dead `/bulk` client and models removed** (no corresponding endpoint in the Gravitino
  v1.3.0 API and no callers).

FIXES:
- **Fix `Malformed json request` when updating schema, topic, view or function.**
  These resources sent update `@type` values that Gravitino does not support for
  the entity, so the server rejected the request with
  `{"code":1001,"type":"IllegalArgumentException","message":"Malformed json request"}`
  (Jackson `InvalidTypeIdException`). Per Gravitino's `*UpdateRequest` DTOs:
  - `gravitino_schema`: dropped `rename`/`updateComment`; `name` and `comment` now
    force replacement (Gravitino only supports `setProperty`/`removeProperty` for
    schemas).
  - `gravitino_topic`: dropped `rename`; `name` now forces replacement (topics have
    no rename).
  - `gravitino_view`: dropped `updateComment`; `comment` now forces replacement
    (views have no comment update; use rename/properties/`replaceView`).
  - `gravitino_function`: dropped `rename`/`setProperty`/`removeProperty`; `name`
    and `properties` now force replacement (functions only support comment and
    definition/implementation updates).
  Also added `UseStateForUnknown` plan modifiers on `id`/`audit` for these
  resources to avoid spurious `-> (known after apply)` diffs. Covered by new
  acceptance tests that assert no unsupported `@type` is ever sent.
- **Fix "inconsistent result after apply" for optional `comment` attributes.**
  `gravitino_schema`, `gravitino_view`, `gravitino_function`, `gravitino_model`, and
  `gravitino_topic` set `comment` to an empty string in state when the server returned
  no comment, while the config had `comment` omitted (null). The read functions now
  normalize an empty server comment to `null`, so apply no longer fails with
  `.comment: was null, but now cty.StringVal("")`. Covered by new acceptance tests.
- **Fix `gravitino_principal` decode against real Gravitino.** `GET /api/authn/me`
  returns `principal` as a plain string (e.g. `"anonymous"`), not an object with
  `name`/`roles`; the data source now decodes the real response shape.
- **Fix property drift on `gravitino_catalog`.** Real Gravitino adds reserved/derived
  catalog properties (`in-use`, `gravitino.bypass.*`) that are absent from the
  config. The resource now keeps only configured/known properties in state, so
  apply no longer fails with `.properties: new element "in-use" has appeared`.
- **`gravitino_credentials` object type enum is credential-specific.** The
  `resource_type` validator borrowed the statistics object type list; it now uses
  the exact `metadataObjectType` enum of the credentials endpoint
  (`models.CredentialObjectTypes`: METALAKE, CATALOG, SCHEMA, TABLE, COLUMN,
  FILESET, TOPIC, MODEL, ROLE), so future changes to the statistics list can no
  longer silently change which object types the data source accepts. Both
  `gravitino_credentials` and `gravitino_principal` now report failures through
  `client.NewResourceError`, so a Gravitino 404/401 diagnostic carries the real
  HTTP status plus the server error type and message.
- **Fix `gravitino_role` against real Gravitino.** The Go model decoded a role body
  with a singular `securableObject` plus a role level `privileges` array, which the
  API never returns: every securable object and privilege was lost (empty state, no
  drift detection). `gravitino_role` and `data.gravitino_role` now use the real
  `Role` model (`name`, `properties`, `securableObjects[].{fullName, type,
  privileges[].{name, condition}}`) plus the `audit` block the server always returns.
  Also:
  - the create request always contains `securableObjects` (verified against
    Gravitino: a request without it is rejected with HTTP 400
    `"securableObjects" can't null`), and may be an empty array;
  - privilege overrides send the complete desired list of securable objects, since
    `PUT /permissions/roles/{role}` replaces the whole set (verified live: an object
    omitted from `overrides` is removed from the role);
  - the values the server returns are always lower case (`metalake`,
    `create_catalog`, `allow`), although input is case-insensitive; the provider
    upper-cases them into state, which removes the "Provider produced inconsistent
    result after apply" failure for real servers;
  - `properties` uses `UseStateForUnknown` plus `RequiresReplaceIfConfigured`, so an
    unconfigured `properties` no longer turns any privilege update into a
    destroy/recreate cycle;
  - `Read` removes the role from state on a Gravitino 404 and `Delete` treats a 404
    as success, both reporting through `client.NewResourceError`; import guards
    against malformed `metalake.role` identifiers instead of panicking;
  - `securable_objects[].full_name` is documented as relative to the metalake
    (verified live: `my_catalog` is accepted for a CATALOG, while the prefixed
    `my_metalake.my_catalog` is rejected with HTTP 400
    `IllegalNamespaceException`), and the example plus a unit test pin the fact
    that the provider never adds a metalake prefix;
  - the object type validators (`gravitino_role.securable_objects[].type` and
    `data.gravitino_roles.resource_type`) use the exact `metadataObjectType` enum
    (`METALAKE`, `CATALOG`, `SCHEMA`, `TABLE`, `FILESET`, `TOPIC`, `ROLE`, `MODEL`,
    `FUNCTION`, `TAG`, `POLICY`, `JOB_TEMPLATE`). Verified against a live server:
    any casing of these values is accepted, while the plural form is rejected with
    HTTP 400 `No enum constant org.apache.gravitino.MetadataObject.Type.CATALOGS`.
    The description of both attributes no longer suggests `catalogs`/`schemas`/
    `tables`. Covered by new unit tests (create body equals the spec example, exact
    override payload, 404 handling, import guards) and acceptance tests against a
    spec-faithful fake server that returns lower case enums like the real one.

- **404 handling now works against a real Gravitino server.** `client.IsNotFoundError`
  matched the substrings `"404"`/`"Not Found"` in the error text, but a Gravitino error
  payload carries an application code in the 1000-1100 range and a message such as
  `Failed to operate metalake(s) [x] operation [LOAD], reason [NoSuchMetalakeException]`,
  which contains neither. A resource deleted out of band therefore produced a hard error
  instead of being removed from state (and any message containing "404" would have
  removed the resource from state by accident). Errors are now typed
  (`client.HTTPError`) and carry the real HTTP status; reads drop the resource from
  state, deletes treat 404 as success. Regression tests use the error payload from
  Gravitino's own OpenAPI examples.
- **Server errors keep their status, type and stack trace.** `NewResourceError` called
  `errors.As` with a value target while the client returns a pointer, so the structured
  branch was dead code and every failure degraded to `message (type)`. Diagnostics now
  include the HTTP status, the Gravitino exception type, the message and the server stack
  trace, plus a bounded body excerpt for non-JSON error responses (proxies, gateways).
- **The request context is no longer discarded.** Client methods take `ctx` and pass it
  to the HTTP request and to the auth provider, so a cancelled provider run aborts
  in-flight requests instead of waiting for the 30s client timeout.
- **Path segments are escaped consistently.** The metalake/user/group/role/owner and
  job-template request paths were built by string interpolation, so a name containing
  `/`, a space or `?` corrupted the request URL — owner and role use dotted object full
  names, which are especially likely to contain such characters.
- **Kerberos: the SPNEGO retry works again.** `hasNegotiateChallenge` only matched a bare
  `Negotiate` header while real servers send `Negotiate <token>`, and the retry reused an
  already consumed request body, sending an empty body with the original
  `Content-Length` on POST/PUT. Both fixed; the body is rewound via `req.GetBody`.
- **`GRAVITINO_KERBEROS_USE_TICKET_CACHE` reports invalid values** instead of silently
  falling back to `false`.
- **Releases ship the Terraform Registry manifest.** `.github/goreleaser.yml` did not
  include `terraform-registry-manifest.json` in the checksums or release assets, so the
  Registry could not read `protocol_versions`; it is now published as
  `terraform-provider-gravitino_<version>_manifest.json`.
- **The release workflow no longer runs twice per tag.** `create-release-tag.yml` pushed
  a `v*` tag (triggering `release.yml`) *and* called it via `workflow_call`, so two
  GoReleaser runs raced on the same release assets.
- **CI and tooling hardening.** `make lint`/`make lint-fix` use `.github/golangci.yml`
  (they previously ran with golangci-lint's default set, so local lint was weaker than
  CI); the test job runs `go build ./...` and `go vet ./...` over the whole module;
  gosec no longer excludes hardcoded credentials (G101); the compose test service fails
  fast (`set -e`) and enforces `GRAVITINO_EXPECT_VERSION`; the Gravitino service enables
  authorization so roles, owners, users and groups are covered by live tests;
  `.gitignore` covers key material (`*.pem`, `*.key`, `*.keytab`, …) and any
  `*.tfstate`; dependabot tracks the pinned container images.
- **Documentation corrections.** `README.md` claimed Go >= 1.22 (go.mod requires 1.26.4),
  used the reserved `provider` argument in its catalog example instead of
  `catalog_provider`, listed 13 of 21 resources and 34 of 47 data sources, and omitted
  the `none` auth method.

ENHANCEMENTS:
- Live acceptance tests (`TestLiveAcc*`) that run against a **real** Gravitino
  server via podman (`make testacc-live` / `make testacc-live-filter F=<test>`),
  covering metalake, catalog, tag, and the health/principal/metalake data sources.
  `acceptance.LivePreCheck` requires `GRAVITINO_URI` to answer `GET /api/version`
  so the tests never silently pass against a mock.
- **Example validation in CI.** `scripts/validate-examples.sh` (also
  `make validate-examples`) builds the provider, points Terraform at it through
  `dev_overrides` and runs `terraform validate` in every module under `examples/`.
  The resource snippets are embedded verbatim in the generated Registry documentation,
  so an example referencing a removed attribute published a broken snippet to users —
  and the script also surfaces provider schema errors. It runs in the test job.
- **Every resource ships an `import.sh`**, so the generated pages document import for
  all of them instead of silently omitting the section.
- **The provider index documents the server requirements per resource**:
  `gravitino_role`/`gravitino_owner`/`gravitino_user`/`gravitino_group` need
  `gravitino.authorization.enable=true`; `gravitino_idp_user`/`gravitino_idp_group` need
  the built-in IDP plugin plus the `basic` authenticator; `gravitino_secrets` needs
  Gravitino 1.4 or newer (the secrets API does not exist in 1.3.x); tables, views,
  functions, partitions and statistics need a lakehouse catalog.
- **Live coverage extended to 23 `TestLiveAcc*` tests.** New live tests cover
  `gravitino_job`/`gravitino_job_template` (shell + spark variants, rename, payload
  assertions), `gravitino_model`/`gravitino_model_version`, `gravitino_role`,
  `gravitino_policy`, `gravitino_user`, `gravitino_group` and `gravitino_owner`, next to
  the existing metalake/catalog/schema/fileset/tag/health/principal tests. They run
  against a real Gravitino 1.3.0 (`make testacc-live`), which now discovers the packages
  containing live tests instead of using a fixed list, so new live tests run in CI
  automatically; `docker-compose.yml` enables
  authorization so the role/owner/user/group endpoints are reachable. The suite already
  caught behaviour the mocks missed: Gravitino serialises enum values in lower case, and
  `securable_objects[].fullName` / the owner `object_full_name` are relative to the
  metalake.
- **Example validation is exact.** `scripts/validate-examples.sh` (Python helper
  `scripts/validate-examples.py`) validates the complete example modules in place and
  concatenates the per-resource snippets into one synthetic module, so every reference
  resolves and Terraform performs its full validation on each snippet. Validating the
  snippets on their own silently skipped "missing required argument" checks — that is how
  a `gravitino_partition` example shipped without the required `type` and a
  `gravitino_table` example kept using the removed `columns` argument.

- **Live test matrix documented** in `contributing/live-acceptance-tests.md`, including
  which catalog provider can host which resource, the measured case handling of enum
  values (accepted case-insensitively, always serialised lower case, so providers must
  canonicalise what they read) and short curl recipes to verify a payload against a
  running server.

- `client.GetVersion()` and `models.VersionResponse` for server-version verification.

## [0.4.6] - 2026-09-09

FIXES:
- **Fix "inconsistent result after apply" for `gravitino_role` securable objects.**
  Gravitino returns privilege names, conditions, and securable object types in
  lowercase (`create_catalog`, `allow`, `metalake`) even though the API accepts
  and the config uses uppercase (`CREATE_CATALOG`, `ALLOW`, `METALAKE`). The
  provider now normalizes these values to uppercase when reading them into state,
  matching the configured values and preventing drift.
- Applied the same normalization to the role data sources for consistency.

ENHANCEMENTS:
- Acceptance test `TestAccRoleResource_CreateWithLowercaseServerValues` and unit
  test `TestSecurableObjectsToTF_NormalizesToUppercase` guarding against the
  case-mismatch regression.

## [0.4.5] - 2026-09-09

FIXES:
- **Fix update failure "Property in-use is immutable or reserved, cannot be
  deleted"** for `gravitino_metalake` (and `gravitino_table`). Gravitino treats
  `in-use` as a reserved property managed via a dedicated endpoint; sending it as
  a regular `removeProperty`/`setProperty` update is rejected. The provider now
  filters reserved properties (`in-use`) out of create requests, state mapping,
  and update diffs so they are never touched as normal properties.

ENHANCEMENTS:
- Unit and acceptance tests covering reserved-property filtering and ensuring
  updates never emit `removeProperty("in-use")`.
- Documentation notes that the reserved `in-use` property is managed by
  Gravitino and filtered out.

## [0.4.4] - 2026-09-09

FIXES:
- **Fix provider panic "assignment to entry in nil map"** in `gravitino_metalake`
  Read. When the metalake had no configured properties (or was imported) and the
  server returned properties, the state merge wrote to a nil map. The merge now
  starts from an initialized map.

ENHANCEMENTS:
- Unit tests covering the nil-map case for `metalakeToState` and
  `mapTableResponseToState`, plus an import acceptance test with server-only
  properties.

## [0.4.3] - 2026-09-09

FIXES:
- **Fix perpetual drift on `properties` when the server drops a configured key**
  (e.g. the reserved `in-use` property). State now merges configured properties
  with server-returned ones, so keys Gravitino does not echo back are preserved
  instead of being dropped. Applies to `gravitino_metalake` and
  `gravitino_table`; both `properties` attributes are now `Optional + Computed`.
- **Fix "inconsistent result: .properties was cty.MapValEmpty, but now null" for
  `gravitino_table`** when `properties = {}` is configured and the server returns
  no properties (metalake already handled in 0.4.2).

ENHANCEMENTS:
- Acceptance tests that reproduce and guard against properties drift and empty
  maps: `TestAccMetalakeResource_NoDriftWithServerDroppedProperty` (incl.
  property removal on update), `TestAccTableResource_NoDriftWithServerDroppedProperty`,
  and `TestAccTableResource_CreateWithEmptyProperties`.

## [0.4.2] - 2026-09-09

FIXES:
- **Fix "Provider produced inconsistent result after apply: .audit was absent,
  but now present"** for `gravitino_metalake` and `gravitino_table`. The `audit`
  attribute was declared as a `SingleNestedBlock` (which cannot be marked
  `Computed`), so Terraform rejected the server-populated audit object in state.
  It is now a `Computed` object attribute, matching every other resource.
- **Fix "inconsistent result: .properties was cty.MapValEmpty, but now null"**
  for `gravitino_metalake` and `gravitino_table`. When `properties = {}` is
  configured (or the server returns no properties), the provider no longer
  overwrites the planned empty map with `null` in state.
- **Centralized audit conversion:** New shared `AuditAttrTypes` and
  `AuditToObjectValue` helpers in `internal/models/audit.go`, replacing
  per-package duplication and the root cause of the drift.
- **Consistent table column/distribution state:** `column` length/precision/scale
  and `comment` now produce state values matching their schema defaults instead
  of `null`, and `distribution.func_args` emits `null` instead of an empty list,
  eliminating further "inconsistent result after apply" errors.
- **Metalake data sources** (`gravitino_metalake`, `gravitino_metalakes`) now use
  the same `Computed` object `audit` attribute for consistency.

ENHANCEMENTS:
- Acceptance tests that reproduce and guard against the "inconsistent result
  after apply" bug: `TestAccMetalakeResource_CreateWithAudit`,
  `TestAccMetalakeResource_CreateWithEmptyProperties`, and
  `TestAccTableResource_CreateWithAudit`.

## [0.4.0] - 2026-09-02

BREAKING CHANGES:
- **Policy resource rewritten** for the Gravitino 1.3.0 policy model. The old
  `effect`, `actions`, `subjects`, `condition`, and `object` fields are replaced
  by the new `policy_type`, `enabled`, `supported_object_types`, `properties`,
  and `custom_rules` schema.

FEATURES:
- **Built-in IDP management:** New `gravitino_idp_user` and `gravitino_idp_group`
  resources and data sources for local authentication (password-based users,
  group membership, enable/disable).
- **Model versions:** New `gravitino_model_version` resource with `gravitino_model_version`
  and `gravitino_model_versions` data sources (link, list, get, update, delete,
  aliases, and URI resolution — 10 endpoints).
- **Job templates:** New `gravitino_job_template` resource with `gravitino_job_template`
  and `gravitino_job_templates` data sources (register/get/update/delete).
- **Secrets:** New `gravitino_secrets` data source exposing resolved plaintext
  secrets for a metadata object.
- **Bulk operations:** Client support for bulk user/group add/remove endpoints.

ENHANCEMENTS:
- **Access control coverage:** `gravitino_user`, `gravitino_group`, `gravitino_role`,
  and `gravitino_owner` resources with get/list data sources.
- **Centralized error handling:** New `client.NewResourceError` and
  `client.IsNotFoundError` helpers used consistently across all resources.
- **Structured logging:** `tflog.Debug` at all CRUD boundaries.
- **Enum validators:** `stringvalidator.OneOf` for all enum fields, backed by
  shared constants in `internal/models/privilege_names.go`.
- **Docker Compose acceptance tests** plus CI acceptance job and Makefile targets.

FIXES:
- Corrected REST paths to match the Gravitino 1.3.0 OpenAPI specification:
  - `/principal` → `/authn/me`
  - `/health/liveness` → `/health/live`, `/health/readiness` → `/health/ready`
  - credentials and statistics now use the `/objects/{type}/{fullName}` path
  - job runs moved to `/jobs/runs`, removed obsolete pause/resume
  - catalog `testConnection` path corrected
  - role privilege override now a single bulk call at `/permissions/roles/{role}`
- Added the `COLUMN` metadata object type.

## [0.3.1] - 2026-07-27

BREAKING CHANGES: None

ENHANCEMENTS:
- **Documentation:** Provider docs now show all 7 auth method examples with HCL snippets
- **Resource examples:** Enriched with more realistic configurations
  - Table: added `sort_orders` and `distribution` example
  - View: added `view_def` (SQL) and properties
  - Function: added `function_body` and properties
  - Partition: multiple partitions across different tables
- **Complete deployment example:** New `examples/complete/main.tf` showing all resources working together in a realistic data platform scenario
- **AGENTS.md:** Updated with auth architecture, missing resources (model_version, job_template), and gokrb5 dependency

## [0.3.0] - 2026-07-27

BREAKING CHANGES: None

FEATURES:
- **Provider authentication:** Full support for all 4 Gravitino auth methods
  - `simple` — OS user or `GRAVITINO_USER` environment variable
  - `basic` — HTTP Basic authentication (unchanged)
  - `oauth` — Static bearer token AND client credentials flow with auto-refresh
  - `kerberos` — SPNEGO authentication via keytab or ticket cache

ENHANCEMENTS:
- Provider config expanded with 8 new attributes: `oauth_client_id`, `oauth_client_secret`, `oauth_server_uri`, `oauth_token_path`, `oauth_scope`, `kerberos_principal`, `kerberos_keytab`, `kerberos_use_ticket_cache`
- Modular auth architecture for easier extensibility
- OAuth2 token refresh with thread-safe caching (90% expiry margin)
- Kerberos SPNEGO with 401 challenge-response retry handling
- New `none` auth option for explicit no-authentication configuration

NOTES:
- `auth = "basic"` and `auth = "oauth"` with `oauth_token` remain fully backward compatible
- Empty or unset `auth` still works (no authentication)
- `gokrb5/v8` added as dependency for Kerberos support

## 0.1.0 (Unreleased)

BREAKING CHANGES: None

FEATURES:
- **New Resource:** `gravitino_metalake`
- **New Resource:** `gravitino_catalog`
- **New Resource:** `gravitino_schema`
- **New Resource:** `gravitino_table` with full column, sort order, distribution, partitioning, and index support
- **New Resource:** `gravitino_tag`
- **New Resource:** `gravitino_fileset`
- **New Resource:** `gravitino_topic`
- **New Resource:** `gravitino_view`
- **New Resource:** `gravitino_function`
- **New Resource:** `gravitino_model`
- **New Resource:** `gravitino_partition`
- **New Resource:** `gravitino_policy`
- **New Resource:** `gravitino_job`
- Provider supports OAuth2 and HTTP Basic authentication
- All resources support import
- Enum validators for constrained string attributes
