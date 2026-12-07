# AGENTS.md

## Project: terraform-provider-gravitino

A Terraform provider for [Apache Gravitino](https://gravitino.apache.org/), built with the Plugin Framework (v1.19.0).

## Documentation map

Read these before changing behaviour; each states a constraint this file only summarises:

| Document | Contents |
|---|---|
| `ARCHITECTURE.md` | Package layout, request flow, auth, version gating, test layers |
| `GOVERNANCE.md` | Roles, review and merge requirements, release authority |
| `ROADMAP.md` | Supported Gravitino versions, planned surface, open work |
| `.github/OPENSSF-BEST-PRACTICES.md` | OpenSSF Best Practices criteria and the evidence for each |
| `.github/CONTRIBUTING.md` | Development setup, conventions, pull request process |
| `.github/SECURITY.md` | Supported versions, vulnerability reporting, security model |
| `CHANGELOG.md` | Release history; the release pull request writes it from the `changelog.d/` fragments |
| `NOTICE` | Upstream works and their licences |

`docs/` is **generated** by tfplugindocs from `templates/` plus `examples/`
(`make generate`, i.e. `go generate ./...`). Never hand-edit `docs/`; edit the template
or the example and regenerate, or CI's docs-drift gate (`git diff --exit-code -- docs/`)
fails. Resource and data source schema descriptions are the source of the reference docs.

## Provider surface

25 resources, 55 data sources, 12 schema attributes marked `Sensitive` (credentials,
tokens and keytab material). Registration lives in `internal/provider/provider.go`;
schemas are the source of `docs/`.

## Resources Implemented (all complete with CRUD + Import + tests)

| Resource              | TF Name                   | Hierarchy                    |
|-----------------------|---------------------------|------------------------------|
| Metalake              | `gravitino_metalake`      | `metalake`                   |
| Catalog               | `gravitino_catalog`       | `metalake.catalog`           |
| Schema                | `gravitino_schema`        | `metalake.catalog.schema`    |
| Fileset               | `gravitino_fileset`       | `metalake.catalog.schema.fs` |
| Topic                 | `gravitino_topic`         | `metalake.catalog.schema.t`  |
| Table                 | `gravitino_table`         | `metalake.catalog.schema.tb` |
| View                  | `gravitino_view`          | (implemented)                |
| Model                 | `gravitino_model`         | (implemented)                |
| Model Version         | `gravitino_model_version` | (implemented)                |
| Function              | `gravitino_function`      | (implemented)                |
| Partition             | `gravitino_partition`     | `metalake.catalog.schema.tb.pt` |
| Statistics            | `gravitino_statistics`    | `metalake.{obj}.statistics`    |
| Partition Statistics  | `gravitino_partition_statistics` | `metalake.catalog.schema.tb.statistics` |
| Tag                   | `gravitino_tag`           | `metalake.tag`                 |
| Tag Association       | `gravitino_tag_association` | `metalake.{obj}.tags`        |
| Policy                | `gravitino_policy`        | `metalake.{obj}.policy`        |
| Policy Association    | `gravitino_policy_association` | `metalake.{obj}.policies`  |
| Job                   | `gravitino_job`           | `metalake.job_id` (job run)    |
| Job Template          | `gravitino_job_template`  | `metalake.job_template`        |
| User                  | `gravitino_user`          | `metalake.user`                |
| Group                 | `gravitino_group`         | `metalake.group`               |
| Role                  | `gravitino_role`          | `metalake.role`                |
| Owner                 | `gravitino_owner`         | `metalake.{obj}`               |
| IdP User              | `gravitino_idp_user`      | `metalake.idp_user`            |
| IdP Group             | `gravitino_idp_group`     | `metalake.idp_group`           |

All resources also have corresponding data sources (list + get) and documentation under `docs/`.

## Architecture

```
main.go                        # Entry point; serves protocol 6
internal/
├── client/                    # 35 files: HTTP client + per-resource REST methods
│   ├── client.go              # Core client: doRequest, Get, Post, Put, Delete
│   ├── auth/                  # 12 files: auth providers (AuthProvider interface)
│   │   ├── provider.go        # AuthProvider + TransportProvider interfaces
│   │   ├── simple.go          # Simple (OS user) auth
│   │   ├── basic.go           # HTTP Basic auth
│   │   ├── oauth_static.go    # OAuth2 static bearer token
│   │   ├── oauth_credentials.go # OAuth2 client credentials flow (auto-refresh)
│   │   └── kerberos.go        # Kerberos SPNEGO auth
│   ├── authentication.go      # Principal endpoint
│   ├── server_version.go      # DetectServerVersion, ResolveServerVersion, AtLeast
│   ├── version.go             # GetVersion + the fail-closed Check* version gates
│   ├── metalake.go, catalog.go, schema.go, fileset.go, topic.go, ...
├── models/                    # 41 files: JSON-annotated structs (requests & responses)
│   ├── common.go              # ErrorResponse, Audit, NameIdentifier
│   ├── metalake.go, catalog.go, schema.go, fileset.go, topic.go, ...
├── provider/
│   └── provider.go            # Provider schema + resource/data source registration
├── resources/                 # one package per resource + shared helpers
│   ├── metalake/resource.go   # Schema + CRUD + Import
│   ├── catalog/resource.go
│   ├── schema/resource.go
│   ├── resourceutil/          # Shared import-ID parsing helpers
│   ├── resourcetest/          # Shared test harness for resource packages
│   └── ...
├── datasources/               # 27 dirs: data source implementations
│   └── ...
├── acceptance/                # Live pre-check + protocol v6 server factories
├── tfutil/                    # Plan/state and types helpers shared by both layers
```

Tests live beside the code: over 300 Go files, more than 140 of them `*_test.go`, in 60 packages
under `./internal/...` (59 with tests). Counts move with every test: treat them as approximate
and rerun the `grep`/`go list` when the exact number matters.

## API compatibility target

Resources are aligned against the Apache Gravitino **v1.3.0** OpenAPI specification
(`docs/open-api/` in the Gravitino repository, e.g.
`https://raw.githubusercontent.com/apache/gravitino/v1.3.0/docs/open-api/tables.yaml`).
Always check that spec before adding or changing a field: field names, enum values and
update request types are not guessable.

### Gravitino 1.1.1–2.0.0

A single provider build supports **v1.1.1 through v2.0.0** servers. The schemas are the union of
those releases and the runtime gates a value or an endpoint on the detected server version. The
v1.3.0 OpenAPI document remains the reference for the shape of every resource that exists there;
the older releases are checked against their own specs and 2.0.0 against `branch-2.0`. CI
acceptance-tests `1.1.1`, `1.2.1`, `1.3.0`, `1.3.1` and `2.0.0`; `1.2.0` is still accepted by the
gates but falls outside the tested window.

| Capability (Gravitino API) | Provider surface | 1.1.1 | 1.2.0 | 1.2.1 | 1.3.0 | 1.3.1 | 2.0.0 |
|---|---|---|---|---|---|---|---|
| Functions API (`functions.yaml`) | `gravitino_function`, `gravitino_function(s)` data sources | rejected: explicit diagnostic | supported | supported | supported | supported | supported |
| Views API (`views.yaml`) | `gravitino_view`, `gravitino_view(s)` data sources | rejected | rejected | rejected | supported | supported | supported |
| Built-in IdP API (`idp/`) | `gravitino_idp_user`, `gravitino_idp_group` and their data sources | rejected | rejected | rejected | supported when the extension is enabled | supported when the extension is enabled | supported when the extension is enabled |
| `GET /authn/me` (`authn.yaml`) | `gravitino_principal` | rejected | rejected | rejected | supported | supported (`serviceAdmin`) | supported (`serviceAdmin`) |
| Health endpoints (`health.yaml`) | `gravitino_health`, `gravitino_liveness`, `gravitino_readiness` | rejected | rejected | rejected | supported | supported | supported |
| `PUT /permissions/roles/{role}` (`permissions.yaml`) | `gravitino_role` update of `securable_objects` | rejected; create/read/delete still work | supported | supported | supported | supported | supported |
| Group owners (`owners.yaml` server behaviour) | `gravitino_owner.owner_type = GROUP` | rejected | rejected | rejected | supported | supported | supported |
| Function authorization (`roles.yaml`) | `gravitino_role` `type = FUNCTION`, `REGISTER_FUNCTION`/`EXECUTE_FUNCTION`/`MODIFY_FUNCTION` | rejected | rejected | rejected | supported | supported | supported |
| Active-role assumption (`X-Gravitino-Active-Roles`, `docs/security/access-control.md`) | provider `active_roles` | rejected at Configure: explicit diagnostic | rejected | rejected | rejected | rejected | supported |

### Gravitino 1.3.0 vs 1.3.1

Within that window, the 1.3.1 additions are the last distinct value gate. Schema validators accept
the union of every supported version; the runtime then gates 1.3.1-only values on the detected
server version. Compare a spec such as
`https://github.com/apache/gravitino/compare/v1.3.0...v1.3.1` before adding a
version-restricted field.

| Capability (Gravitino API) | Provider surface | 1.3.0 | 1.3.1 | 2.0.0 |
|---|---|---|---|---|
| `PolicyContentBase.supportedObjectTypes` gains `VIEW`/`FUNCTION` (`policies.yaml`) | `gravitino_policy.supported_object_types`, `gravitino_policies` | rejected at create/update with an explicit diagnostic | accepted | accepted, but it no longer filters which objects the policy applies to |
| `metadataObjectType` gains `VIEW`/`FUNCTION` (`openapi.yaml`) | `gravitino_statistics.resource_type`, `gravitino_credentials.resource_type`, `gravitino_tag_association.object_type`, `gravitino_policy_association.object_type`, `gravitino_object_tags.object_type`, `gravitino_object_policies.object_type` | rejected with an explicit diagnostic | accepted | accepted for the tag, statistics and credentials surfaces; the policy-association surfaces are removed (see below) |
| `IndexSpec.properties` and the `data_skipping_*` `indexType` values (`indexes.yaml`) | `gravitino_table.index[].properties`, `index[].index_type` | rejected at create with an explicit diagnostic (an index change forces a replacement) | accepted | accepted |
| `ExternalType` restored to `DataType.oneOf` (`datatype.yaml`) | column `type` of `gravitino_table`/`gravitino_view` as `{"type":"external","catalogString":"..."}` | rejected at create/update with an explicit diagnostic | accepted | accepted |
| `AuthMeResponse.serviceAdmin` (`authn.yaml`) | `gravitino_principal.service_admin` | absent: always `false` | reported | reported |
| `GET /system/iceberg-rest` (`getIcebergRestServiceUri`, `system.yaml`) | `gravitino_iceberg_rest_service` | endpoint does not exist: explicit diagnostic | `uri` set, or `null` when the service is unavailable | `uri` set, or `null` when the service is unavailable |
| `POST /catalogs/{catalog}/testConnection` (`testExistingCatalogConnection`, `catalogs.yaml`) | existing-catalog variant of `gravitino_catalog_connection_test` | endpoint does not exist: explicit diagnostic | supported | supported |
| `POST /catalogs/testConnection` (`testConnection`, `catalogs.yaml`) | proposed-configuration variant of `gravitino_catalog_connection_test` | supported | supported | supported |

### Gravitino 2.0.0 additions

Gravitino 2.0.0 added six data-skipping index types and the Iceberg V3 primitive types. The
schema validators accept them; the runtime gates them on the detected server version:

| Capability (Gravitino API) | Provider surface | 1.3.1 | 2.0.0 |
|---|---|---|---|
| `data_skipping_ngrambfv1`, `data_skipping_tokenbfv1`, `data_skipping_text`, `data_skipping_vector_similarity`, `data_skipping_annoy` and `data_skipping_usearch` (`indexes.yaml`) | `gravitino_table.index[].index_type` | rejected at create with an explicit diagnostic (an index change forces a replacement) | accepted |
| `variant`, `null`, `geometry`, `geography` and the parameterised `geometry(srid)` / `geography(crs,algorithm)` (`datatype.yaml`) | column `type` of `gravitino_table`/`gravitino_view` | rejected at create/update with an explicit diagnostic | accepted; the server validates the parameters of the parameterised forms |

### Gravitino 2.0.0 removals

Gravitino 2.0.0 selects policies through tags, so the direct-association surfaces are gone. The
provider refuses them with an explicit diagnostic naming the replacement:

| Capability (Gravitino API) | Provider surface | 2.0.0 |
|---|---|---|
| `POST /metalakes/{metalake}/objects/{type}/{fullName}/policies` (`policies.yaml`) | `gravitino_policy_association` | removed (405): rejected with an explicit diagnostic, `gravitino_tag_association` is the replacement; destroy drops the state entry without a request |
| `GET /metalakes/{metalake}/policies/{policy}/objects` (`policies.yaml`) | `gravitino_policy_objects` data source | removed (404): rejected with an explicit diagnostic, `gravitino_tag_objects` is the replacement |

The secrets API (`secrets.yaml`) shipped in 2.0.0 (the 1.4 line never released), so
`gravitino_secrets` is supported from 2.0.0 and its schema says so.

**Version detection.** The provider detects the server version once in
`provider.Configure` (`client.DetectServerVersion`, best effort) and keeps it on the client.
`client.ResolveServerVersion` returns that version and only probes `GET /api/version` when the
probe failed, so a gate normally costs no request of its own; every comparison goes through
`models.ServerVersionAtLeast` (an unparseable version counts as "too old"). A restricted value
MUST fail with a diagnostic naming the required version, never with the server's opaque `400`.
Six shapes are in use:

- `client.CheckMinimumVersion` is the permissive existence gate used by a resource or endpoint a
  later release introduced (functions at 1.2.0; views, IdP, health, the principal endpoint, group
  owners, role privilege override and function authorization at 1.3.0). It compares with
  `client.AtLeast`, so an unknown version is treated as current and a blocked version endpoint
  does not remove a resource the server may serve.

- `client.CheckRemovedIn` is the upper bound that complements `CheckMinimumVersion`: it rejects
  the surfaces Gravitino 2.0.0 removed (`gravitino_policy_association`, the
  `gravitino_policy_objects` data source) and names the replacement. It resolves the version with
  `ResolveServerVersion` and stays permissive when the version is unknown, matching
  `CheckMinimumVersion`.
- `client.CheckMetadataObjectTypeSupported`, `client.CheckPolicyObjectTypesSupported` and
  `client.CheckIndexesSupported` fail closed: they short-circuit on the version-restricted values
  (`models.ObjectTypeRequiresGravitino131`, `models.IndexTypeRequiresGravitino131`,
  `models.IndexTypeRequiresGravitino200`), so a value that exists since 1.3.0 costs no version
  comparison, and they return the version-lookup error when the version cannot be read, so a
  restricted value is never sent to a server of unknown version. `CheckIndexesSupported` reports
  the strongest requirement: a 2.0.0-only index type produces the 2.0.0 diagnostic even when the
  same table also uses 1.3.1-only values.
- `client.CheckExternalTypesSupported` and `client.CheckDataTypesSupported` short-circuit the same
  way (only columns whose type actually uses `external` or a 2.0.0-only primitive are gated) but
  stay permissive when the version is unknown (`client.SupportsExternalType` is
  `client.AtLeast(1, 3, 1)` and `client.SupportsGravitino200DataTypes` is `client.AtLeast(2, 0, 0)`,
  which treat an unknown version as current). This is deliberate: a column type is the only signal
  the provider has, and a server whose version endpoint is blocked must not lose the ability to
  manage such a column.
- `gravitino_iceberg_rest_service` fails open on an unknown version: it logs a failed version
  lookup with `tflog.Warn`, calls the 1.3.1-only endpoint and maps that endpoint's 404 to the
  version diagnostic. When the detected version is already known to predate 1.3.1 it reports the
  same diagnostic without calling the endpoint. Use this shape only when the endpoint response
  is itself the authoritative signal.
- `gravitino_catalog_connection_test` resolves the version with `client.ResolveServerVersion` and
  fails closed when the existing-catalog variant is used against a server older than 1.3.1; the
  proposed-configuration variant works on 1.3.0 as well. The provider `active_roles` argument uses
  the same resolve-then-fail-closed shape for 2.0.0: silently dropping the header would make a
  narrowing configuration look effective on a server that ignores it.

Version-restricted API surface therefore follows a **union schema + runtime version gate**: the
schema validator accepts the union of every supported server version and a `client.Check*` method
refuses a value or endpoint an older server does not have with an explicit "requires Gravitino >=
x.y.z" diagnostic instead of the endpoint's opaque 400.

**Marking restricted fields.** Every attribute, data source or endpoint that needs a newer
server MUST carry the restriction in its schema description — `Requires Gravitino >= 1.2.0` for the
functions API, `Requires Gravitino >= 1.3.0` for views, IdP, health, the principal endpoint and
group owners, `Requires Gravitino >= 1.3.1` for rejected values/endpoints, `Requires Gravitino >=
2.0.0` for rejected values/endpoints and for active roles, and `Always false on
Gravitino versions before 1.3.1` for fields the older server simply omits — and MUST fail with a
diagnostic naming the required version, never an opaque server `400`. A surface a newer release
removed carries the removal in its schema description instead (for example `Not available on
Gravitino >= 2.0.0, which removed direct policy associations`) and fails with
`client.CheckRemovedIn`, naming the release and the replacement.

## Conventions

### Quick Reference

**Error handling (mandatory):**

```go
resp.Diagnostics.Append(client.NewResourceError("creating catalog", name, err)...)
```

**404 check (mandatory):**

```go
if client.IsNotFoundError(err) {
    resp.State.RemoveResource(ctx)
    return
}
```

`IsNotFoundError` inspects the real HTTP status of the response (`client.HTTPError`); it does
not look at the Gravitino error payload, whose `code` field is an application code in the
1000-1100 range and therefore never 404. Delete must treat a 404 as success (the object is
already gone).

**Client calls (mandatory):** every client method takes the request context first:

```go
result, err := r.client.GetCatalog(ctx, metalake, name)
```

**Logging (mandatory):**

```go
tflog.Debug(ctx, "Creating catalog", map[string]interface{}{"metalake": m, "name": n})
tflog.Debug(ctx, "Created catalog", map[string]interface{}{"metalake": m, "name": n})
```

**Never:**
- `resp.Diagnostics.AddError("msg", err.Error())` directly
- `strings.Contains(err.Error(), "404")` — use `client.IsNotFoundError(err)`
- `fmt.Println` / `println` / `log.Printf` in resources

### Patterns
- **ID format**: dot-separated hierarchy (`metalake`, `metalake.catalog`, etc.)
- **"id" attribute**: Always `Computed: true` with `stringplanmodifier.UseStateForUnknown()`
- **Audit**: `types.Object` with `AuditAttrTypes` (creator, create_time, last_modifier, last_modified_time)
- **Properties**: `types.Map` with `ElementType: types.StringType`
- **Update pattern**: Compare plan vs state and send the update requests the API supports. An attribute that cannot be updated in place MUST carry `RequiresReplace()`; never accept a change and silently drop it (that yields a perpetual diff).
- **Computed attributes**: must be set on *every* code path, or carry `UseStateForUnknown()`. Leaving an unknown value in state fails the apply with "Provider produced inconsistent result after apply".
- **404 handling**: `client.IsNotFoundError(err)` → `resp.State.RemoveResource(ctx)` (all resources)
- **Configure**: Embed `providerbase.Resource` (resources) or `providerbase.DataSource` (data sources) and read the client from its `Client` field. The embedded `Configure` is the only implementation: a package MUST NOT define its own `Configure` or `SetClient`; tests inject through the promoted `SetClient`. For auth, the provider builds an `AuthProvider` via `buildAuthProvider()` and passes it to `client.New(uri, authProvider)`
- **Nested blocks**: A nested block is `types.List`/`types.Object` at the plan/state boundary, with a separate TFSDK model (`models/table_tfsdk.go`, `models/view.go`) when the schema is nested; never a plain `[]struct` in the TFSDK model.
- **Unknown values**: One strategy, two helpers in `internal/tfutil`. Before diffing a block, `tfutil.FullyKnown(block, skip...)` decides whether it is fully known — an unknown member means the block is resolved during apply, so nothing is diffed (skip a catalog-assigned name with its `tfsdk` tag). When writing state after apply, `tfutil.StringOrPrevious`, `tfutil.MapOrPrevious` and `tfutil.ObjectOrPrevious` replace an unresolved value with the prior value or null, because a provider-produced state MUST NOT contain unknown values. Never add a per-resource unknown predicate or a `resolveUnknowns` copy.
- **Model/schema drift**: Every resource and data source test asserts its model against its schema with `modeltest.AssertSchemaMatches(t, Model{}, resp.Schema.Attributes, resp.Schema.Blocks)`, and its nested models with `modeltest.AssertAttributesMatch`. This is the mechanical check for "computed attribute never populated in state".
- **Auth**: Uses `internal/client/auth/` package. The `AuthProvider` interface has `Header(ctx) (string, string, error)`. The `TransportProvider` (optional) has `WrapTransport(base) http.RoundTripper` for Kerberos SPNEGO.
- **Tests**: Use `httptest.NewServer` with custom handlers; test schema, create, update, delete, import. Mock payloads MUST be copied from the `examples:` section of the matching OpenAPI spec — hand-written payloads invented from the same Go structs only prove that the struct marshals, not that the API agrees.
- **End-to-end tests**: for CRUD correctness add a `TF_ACC=1` test using `resource.Test` with `providerserver.NewProtocol6WithError(provider.New("test")())`; that path goes through Terraform Core and catches unknown/inconsistent values that direct framework calls miss.
- **Enum validators**: Always check the Gravitino API docs for possible values and add `stringvalidator.OneOf(...)` to enum fields. Store shared enums as constants in `internal/models/privilege_names.go`.

### Checklist for New Resources

- [ ] Error handling via `client.NewResourceError`
- [ ] 404 via `client.IsNotFoundError`
- [ ] tflog.Debug at start/end of Create/Read/Update/Delete
- [ ] Import with dot-separated ID parsing (valid + invalid test)
- [ ] Unit tests: schema, create, update, delete, import (spec-faithful payloads)
- [ ] Resource registered in `internal/provider/provider.go`
- [ ] Enum fields have `stringvalidator.OneOf` with all possible values from API docs
- [ ] `modeltest.AssertSchemaMatches` covers the model and every nested model
- [ ] The type embeds `providerbase.Resource` (or `providerbase.DataSource`); no local `Configure`/`SetClient`
- [ ] A `TestAcc*` plans a value only known after apply for every nested block (`TestAccViewResource_PlansUnknownNestedAttributes` is the pattern)
- [ ] Docs generated via `make generate` (`go generate ./...`) from `templates/` + `examples/`; never edit `docs/` by hand

### Commands
- **Build**: `make build` (`go build ./...` for a compile check)
- **Test (unit)**: `make test` (`go test -v -cover ./internal/...`)
- **Test (acceptance)**: `make testacc` (`TF_ACC=1`), `make testacc-docker` (Gravitino 1.3.0 in Docker; `GRAVITINO_VERSION=<version>` for any supported release), `make testacc-matrix` (every version in `.github/gravitino-versions.txt`: 1.1.1, 1.2.1, 1.3.0, 1.3.1, 2.0.0)
- **Live acceptance (real server via podman)**: `make testacc-live` / `make testacc-live-filter F=<TestLiveAcc...>`
- **Coverage**: `make coverage`, `make coverage-merge`, `make coverage-gate` (fails when the merged profile is below `.github/coverage-baseline.txt`); see [Coverage](#coverage)
- **Lint**: `golangci-lint run --config .github/golangci.yml ./...`
- **Lint fix**: `make lint-fix`
- **Vet / fmt**: `make vet`, `make fmt`
- **Docs**: `make generate` (`go generate ./...`, uses `github.com/hashicorp/terraform-plugin-docs`) — never hand-edit `docs/`
- **Examples**: `make validate-examples` (CI runs it with `REQUIRE_TERRAFORM=1`)

### Testing

**Unit tests** (`httptest.NewServer`):
```bash
go test -v -cover ./internal/...
```
Each resource package has `resource_test.go` with: schema, create, delete, import (valid + invalid).

**Acceptance tests** (real Gravitino via Docker):
```bash
docker compose run --rm test
# Or filter by pattern:
TEST_PATTERN=TestAccCatalog docker compose run --rm -e TEST_PATTERN=TestAccCatalog test
```

**Live acceptance tests (real server, not mocks):** `TestLiveAcc*` tests (see
`internal/resources/*/live_test.go`, `internal/datasources/*/live_test.go`) only run against a
real Gravitino via `make testacc-live` (podman) — the `acceptance.LivePreCheck` gate skips them
unless `GRAVITINO_URI` answers `/api/version`. They never start their own HTTP mock.

Write `Test*` for mocks, `TestAcc*` when the path must go through Terraform Core
(`providerserver.NewProtocol6WithError`), and `TestLiveAcc*` only for behaviour that a mock
cannot prove. Over 900 `Test*` functions today, roughly 75 of them `TestAcc*` and 26
`TestLiveAcc*`; the counts are approximate, so take the current numbers from `grep '^func Test'`.

#### Coverage

`make coverage` runs the unit suite alone (`TestAcc*` and `TestLiveAcc*` skip themselves, so the
profile cannot depend on the environment), writes `coverage.out` and prints the per-function table
(`go tool cover -func`); `make coverage-html` opens the same profile as HTML.
Because packages such as `internal/resources/*` assert most of their behaviour end-to-end, the
acceptance container also writes `coverage-acceptance.out` (`-covermode=atomic
-coverpkg=./internal/...`), and `make coverage-merge` merges both profiles into `coverage-union.out`
and prints the same table. `tfkit coverage merge` keys blocks by position, so the union has one line
per block however the inputs were instrumented.

**The floor.** `make coverage-gate` compares `coverage-union.out`
against [`.github/coverage-baseline.txt`](.github/coverage-baseline.txt) — the same file
`tfkit coverage readme` renders README.md's badge and block from — and exits non-zero for
every scope below its `floor_*`. The `Coverage` job runs it on every pull request, after running
the acceptance container on the newest supported server (`GRAVITINO_VERSION` from
`.github/gravitino-versions.txt`), so the gate never sees a unit-only number or a 1.3.0 run, and it
also runs `tfkit coverage readme --check` so the published block cannot drift. A scope named in the
baseline that drops out of the profile, a missing, misspelled or stray `floor_*`, and an absent
profile are configuration errors (exit 2), never a pass. On `main` the same gate runs again
inside the newest (`2.0.0`) acceptance-matrix cell — `latest`, read from
`.github/gravitino-versions.txt` — and the older cells are deliberately not gated because they skip
the version-gated tests. Raise a floor in the same pull request that adds the tests and run
`make coverage-readme`. The `test` job publishes the unit table in its job summary, the
`acceptance` job the merged one.

Numbers come from the profile you just produced: `.github/coverage-baseline.txt` records the
last measurement (`measured_*`) and the enforced minimum (`floor_*`), and `make coverage-readme`
renders README from the same file. Always use a distinct profile per run; `-coverpkg=./...`
instruments every package, a bare `-coverprofile` reports the owning package only. CI's `test` job
installs the `go.mod` toolchain and prints a different denominator in its own summary — the gated
number is always the merged one.

| Command | Coverage |
|---|---|
| `make coverage` (unit only, per package) | printed by the command (roughly two thirds of `./internal/...` today) |
| `make coverage-merge` (unit + acceptance, the profile `make coverage-gate` enforces) | printed by the command; the gated total is `measured_total` in `.github/coverage-baseline.txt` |

Scopes the gate enforces, with the floors currently committed: `internal/client` 90.5,
`internal/models` 86.0, `internal/provider` 95.0, `internal/client/auth` 76.0,
`internal/datasources/schema` 96.5, `internal/datasources/policy` 86.5,
`internal/datasources/role` 86.5, `internal/datasources/fileset` 86.5,
`internal/datasources/partition` 93.5, `internal/resources/partition` 91.5, `total` 84.5.
`internal/datasources/secrets` is deliberately not a scope: it wraps the Gravitino 1.4 secrets API,
which no supported server (1.1.1–1.3.1) can serve.

Statement counts come straight from the cover profile, so they depend on the Go patch release that
produced it: the same block set sums differently under the `go.mod` toolchain (which CI installs)
and a newer patch release. Compare numbers only within one toolchain, and note that a merged
profile takes its statement counts from the profile `tfkit coverage merge` reads last (the acceptance
container's, in CI); both currently use Go 1.27.3.

### Logging

Use `tflog` from `github.com/hashicorp/terraform-plugin-log/tflog`:
- `tflog.Debug(ctx, msg, fields...)` — CRUD boundaries, before API calls
- `tflog.Warn(ctx, msg, fields...)` — non-fatal issues
- `tflog.Error(ctx, msg, fields...)` — errors returned as diagnostics

Fields use `map[string]interface{}` format. Logs respect `TF_LOG`, `TF_LOG_PATH`, `TF_LOG_PROVIDER` env vars.

### Dependencies
- Go 1.27.3
- `terraform-plugin-framework` v1.19.0
- `terraform-plugin-framework-validators` v0.19.0
- `terraform-plugin-testing` v1.16.0
- `github.com/jcmturner/gokrb5/v8` v8.4.4 (Kerberos auth)
