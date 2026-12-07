# Architecture

High-level design of the Terraform provider for Apache Gravitino. Repository conventions live in
[`AGENTS.md`](./AGENTS.md), the security argument in [`.github/SECURITY.md`](./.github/SECURITY.md)
and the direction of travel in [`ROADMAP.md`](./ROADMAP.md).

Numbers in this file are measured in this repository; the commands that produce them are next to
each figure.

## What the program is

A Terraform provider plugin implementing plugin protocol **6.0**
(`terraform-registry-manifest.json`), built on `terraform-plugin-framework` v1.19.0 and published
as `registry.terraform.io/caberdo/gravitino`. Terraform launches the compiled binary as a child
process and talks to it over the plugin protocol; the provider never runs inside the Terraform
process, and it holds no state of its own beyond the client it is configured with.

```mermaid
graph LR
  TF["Terraform CLI"] -->|plugin protocol 6.0| P["terraform-provider-gravitino"]
  P --> R["internal/resources<br/>25 resources"]
  P --> D["internal/datasources<br/>55 data sources"]
  R --> C["internal/client.Client"]
  D --> C
  C --> AUTH["internal/client/auth"]
  C --> MODELS["internal/models<br/>JSON request/response types"]
  AUTH -->|Authorization header| API["Gravitino REST API<br/>/api/..."]
  C --> API
  AUTH -->|SPNEGO| KDC["Kerberos KDC<br/>keytab or ticket cache"]
  AUTH -->|client credentials| TOKEN["OAuth2 token endpoint"]
```

## Entry point and wiring

| Stage | Code | What happens |
|---|---|---|
| Process start | `main.go` | `providerserver.Serve` with `Address = registry.terraform.io/caberdo/gravitino`; `-debug` attaches a debugger. `version` is injected by GoReleaser (`-X main.version=…`) and is `dev` in a local build. |
| Provider identity | `internal/provider/provider.go` `Metadata` | `TypeName = "gravitino"`, version from the binary. |
| Schema | `internal/provider/provider.go` `Schema` | Fourteen optional attributes: `uri`, `auth`, `username`, `password`, `oauth_token`, `oauth_client_id`, `oauth_client_secret`, `oauth_server_uri`, `oauth_token_path`, `oauth_scope`, `kerberos_principal`, `kerberos_keytab`, `kerberos_use_ticket_cache`, `active_roles`. `auth` is validated with `stringvalidator.OneOf("simple", "basic", "oauth", "kerberos", "none")`; four attributes are `Sensitive`. |
| Configure | `internal/provider/provider.go` `Configure` | Each attribute falls back to its `GRAVITINO_*` environment variable; an empty `uri` fails with an explicit diagnostic on `path.Root("uri")`; `buildAuthProvider` maps `auth` to an `auth.AuthProvider`; `client.New` builds the client and, when `active_roles` is set, receives the `X-Gravitino-Active-Roles` header it sends on every request; `DetectServerVersion` is called once, best effort; `active_roles` then resolves the version again and fails closed below 2.0.0; the same `*client.Client` is handed to `resp.ResourceData` and `resp.DataSourceData`. The URI is never logged. |
| Registration | `internal/provider/provider.go` `DataSources()` / `Resources()` | 55 and 25 constructors, one per line in those two lists (`ls docs/data-sources \| wc -l`, `ls docs/resources \| wc -l`). Each lives in its own package under `internal/`, so a resource's schema, state mapping and tests travel together. |

## The client (`internal/client`, 35 Go files)

`client.Client` is the only runtime state a resource or data source gets:

```go
type Client struct {
    baseURL      string
    httpClient   *http.Client
    authProvider auth.AuthProvider
    headers      http.Header
    timeout      time.Duration
    userAgent    string
    retry        retryPolicy
    versionMu    sync.RWMutex
    version      string
}
```

* `New(uri, authProvider, opts...)` validates the URI (scheme must be `http` or `https`, host must
  not be empty) and builds one `http.Client`. `WithTimeout` sets the per-attempt ceiling (the
  provider passes its `timeout` attribute, 30 s by default) and `WithUserAgent` sets
  `terraform-provider-gravitino/<version>`. When the auth provider also implements
  `auth.TransportProvider` (Kerberos), `WrapTransport` is wrapped around
  `http.DefaultTransport`.
* `doRequest` is the single mediated path to the server: it prefixes `baseURL + "/api"`, sends
  `Accept: application/vnd.gravitino.v1+json`, `User-Agent` and
  `Content-Type: application/json`, copies the fixed Gravitino headers the client was built with
  (`X-Gravitino-Active-Roles`, see `WithActiveRoles`), and asks the auth provider for the header
  pair to set. The
  marshalled body is re-read for every attempt, so a retry is a complete request rather than a
  replay of a consumed reader.
* `Get`, `Put`, `Patch`, `Delete` and `PostIdempotent` are retryable; `Post` is not, so a create is
  never repeated. `PostIdempotent` is used only by the two read-only `testConnection` probes. A
  retryable request is attempted at most four times (three retries) on `429`, `500`, `502`, `503`,
  `504` or a reset connection, with exponential backoff and equal jitter, and the server's
  `Retry-After` (delta-seconds or HTTP-date) wins up to a 2 s cap. Every retry is logged with
  `tflog.Warn` (attempt, status, delay).
* `do` maps every non-2xx response to `*HTTPError` and otherwise decodes the JSON envelope; an
  empty body (several `DELETE` endpoints) is not an error. A request that exceeds `timeout` fails
  with the configured duration in the message, and a cancelled caller context is reported as
  aborted rather than retried.
* `internal/client/paths.go` builds the URL paths and escapes every user-supplied segment with
  `url.PathEscape`, so callers pass raw names.
* One file per API area (`catalog.go`, `table.go`, `policy.go`, …) holds that area's REST methods;
  the wire types live in `internal/models` (41 files), written against the Gravitino
  **v1.3.0** OpenAPI specification, extended with the v1.3.1 additions and gated for the
  1.1.1/1.2.x releases.
* `FromProviderData` converts the framework's `any` provider data back into `*Client` and returns
  no diagnostics while the provider is not configured yet.
* No exported `*Client` method may be left without a call site: `scripts/dead-client-methods.sh`
  fails CI on one. The check is grep-based because `deadcode -test ./...` treats every exported
  method of a type that escapes through `any` as reachable and therefore reports none of them.
* `bulk.yaml` is deliberately not wrapped. Gravitino 2.0.0's six best-effort
  `POST /bulk/metalakes/{metalake}/{users,groups,roles}/{add,remove}` endpoints compress many
  writes into one request (at most `gravitino.server.bulk.maxItems`, default 100), while Terraform
  plans, applies and reports one object at a time. There is therefore no `bulk.go`, no
  `BulkError`/`BulkSummary` model and no version gate for them; a `/bulk` client added in 0.4.0 was
  removed again in 0.7.0 as dead code. The decision and its reasoning are in issue #132 and in the
  [ROADMAP's non-goals](./ROADMAP.md#explicit-non-goals); a provider-internal import or refresh
  speed-up would be a separate proposal with its own partial-failure contract.

## Authentication (`internal/client/auth`, 12 files)

```go
type AuthProvider interface {
    Header(ctx context.Context) (string, string, error)
}

type TransportProvider interface {
    AuthProvider
    WrapTransport(base http.RoundTripper) http.RoundTripper
}
```

| `auth` value | Provider | Notes |
|---|---|---|
| `none` / empty | none | No `Authorization` header. |
| `simple` | `simple.go` | HTTP Basic carrying the resolved OS user (`GRAVITINO_USER`, else the current OS user, else `anonymous`) with an empty password. |
| `basic` | `basic.go` | HTTP Basic; `username` is required. |
| `oauth` with `oauth_token` | `oauth_static.go` | Static bearer token. |
| `oauth` with client credentials | `oauth_credentials.go` | `POST` to the token endpoint on its own 30 s client, token cached in memory with a margin before expiry, refreshes serialised so concurrent requests share one token. |
| `kerberos` | `kerberos.go` | SPNEGO through `WrapTransport`; reads a keytab or the OS ticket cache, and retries once on a `Negotiate` challenge (scheme compared case-insensitively). |

## Request flow

```
resource.tf ─► Terraform core ─► framework request (Config/Plan/State)
                                      │
                       req.Plan.Get(ctx, &model)      ← tfsdk-tagged model struct
                                      │
                       client.Client.Get/Post/…       →  /api/... on the Gravitino server
                                      │
                       resp.State.Set(ctx, &model)   → Terraform state
```

Conventions that make the CRUD paths uniform (counted in the working tree):

* Every API failure goes through `client.NewResourceError` (over 170 call sites) and every 404
  through `client.IsNotFoundError` (over 80 call sites) followed by
  `resp.State.RemoveResource(ctx)`.
* `tflog.Debug` at every CRUD boundary (over 230 call sites).
* IDs are the dot-separated hierarchy (`metalake.catalog.schema`), parsed on import and rebuilt on
  rename.
* An attribute the API cannot update in place carries `RequiresReplace()` (over 80 uses); computed
  attributes either carry `UseStateForUnknown()` (over 40 uses) or are written on every code path.
* Enum attributes carry `stringvalidator.OneOf` with the values from the OpenAPI specification
  (over 30 uses); shared enums are constants in `internal/models/privilege_names.go`.
* Server-owned properties (`in-use`, `gravitino.identifier`, `gravitino.bypass.*`,
  `default-location-name`) are filtered out of state instead of becoming drift.

## Error model

* `client.HTTPError` carries the **real** HTTP status plus the decoded Gravitino envelope. The
  status is captured before decoding because the envelope's `code` field is an application code in
  the 1000–1100 range and can never be used to detect a 404 (`internal/client/errors.go`).
* `client.IsNotFoundError(err)` is the only sanctioned way to detect a 404; delete treats it as
  success, read removes the resource from state.
* `client.NewResourceError(operation, resource, err)` produces the diagnostics a user sees: a
  summary naming the operation and object, the server status and type, the server stack when
  present, and a hint for the common transport failures (connection refused, DNS, TLS, 401,
  timeout, non-API response body).
* Non-JSON error bodies are truncated to 2 KiB (`maxErrorBodyBytes`) before they reach the
  Terraform output.

## Server-version detection and the version gates

One provider build supports Gravitino **1.1.1 through 2.0.0**
(`.github/gravitino-versions.txt`; CI acceptance-tests `1.1.1`, `1.2.1`, `1.3.0`, `1.3.1` and
`2.0.0`, while `1.2.0` is still accepted by the gates but falls outside the tested window).
`provider.Configure` calls `client.DetectServerVersion` once (`GET /api/version`, best effort) and
keeps the result on the client. `client.ResolveServerVersion` returns that value and only probes
again when no version is known, so a gate normally costs no request of its own. Every comparison
goes through `models.ServerVersionAtLeast`, which treats an unparseable version as *too old*.

Six gate shapes are in use, and the difference between them is deliberate:

| Shape | Entry points | Unknown server version | Behaviour |
|---|---|---|---|
| Permissive existence | `CheckMinimumVersion` | treated as current | Used by a resource or endpoint a later release introduced (functions at 1.2.0; views, IdP, health, the principal endpoint, group owners, role privilege override and function authorization at 1.3.0). Compares with `AtLeast`; a blocked version endpoint does not remove a resource the server may serve. |
| Permissive removal | `CheckRemovedIn` | allowed | The upper bound that complements `CheckMinimumVersion`: refuses the surfaces 2.0.0 removed (`gravitino_policy_association`, `gravitino_policy_objects`) and names the replacement. Resolves the version with `ResolveServerVersion`; an unknown version is allowed, so a blocked probe never denies a surface the server may still serve. Its destroy path drops the state entry instead of failing on the removed endpoint. |
| Fail closed, short-circuiting | `CheckMetadataObjectTypeSupported`, `CheckPolicyObjectTypesSupported`, `CheckIndexesSupported` | rejected | Return without a version lookup unless the value is version-restricted (`models.ObjectTypeRequiresGravitino131`, `models.IndexTypeRequiresGravitino131`, `models.IndexTypeRequiresGravitino200`), then reject when the version cannot be resolved. The index gate reports the strongest requirement (2.0.0 over 1.3.1). |
| Permissive | `AtLeast`, `SupportsExternalType`, `SupportsGravitino200DataTypes` (used by `CheckExternalTypesSupported` / `CheckFunctionExternalTypesSupported` / `CheckDataTypesSupported`) | treated as current | A data type is the only signal the provider has; a blocked version endpoint must not remove the ability to manage such a column. An explicit diagnostic is still produced when the detected version predates 1.3.1 (external) or 2.0.0 (variant, null, geometry, geography). |
| Fail open on the endpoint's own answer | `gravitino_iceberg_rest_service` | calls the 1.3.1-only endpoint, maps its 404 to the version diagnostic | Used only where the endpoint response is itself authoritative. |
| Resolve then fail closed | `gravitino_catalog_connection_test`, the provider `active_roles` argument | rejected for the existing-catalog variant only; rejected for `active_roles` | The proposed-configuration variant works on 1.3.0. `active_roles` must not be silently dropped on an older server, because the operator asked for a narrowing that would not happen. |

A restricted value always fails with a diagnostic naming the required version, never with the
server's opaque `400`, and the restriction is repeated in the schema description of every affected
attribute and data source.

## Repository layout

```
main.go, terraform-registry-manifest.json    entry point, protocol manifest
internal/
  acceptance/       live pre-check (real server), proto v6 factories, unique-name helper
  client/           HTTP client, per-area REST methods, path builders, version gates
    auth/           AuthProvider implementations (simple, basic, oauth ×2, kerberos)
  datasources/      one package per data source area (27 packages, 55 data sources)
  models/           JSON wire types, Terraform value conversion, shared enums
  provider/         provider schema, Configure, resource/data source registration
  resources/        one package per resource area (22 packages hosting 25 resources:
                    tag and policy host an association each), plus
    resourceutil/   shared import-ID parsing and association helpers
    resourcetest/   shared test harness for schema/metadata tests)
  tfutil/           pure framework-value ↔ Go-type conversions
docs/               generated by tfplugindocs — never hand-edit
templates/          the tfplugindocs templates the generated pages come from
examples/           documentation source: provider/, resources/, data-sources/, complete/
scripts/            validate-examples.{sh,py} (provider-specific), dead-client-methods.sh, testacc-live.sh
.github/            workflows, golangci/goreleaser/dependabot configs, policies
```

`docs/` is generated: `main.go` carries
`//go:generate go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs`, `make generate`
runs it, and the `Test` workflow fails when the regenerated tree differs from the committed one.
Change `templates/` or `examples/`, never `docs/` directly.

## Test layers

| Layer | Count | Location | Needs a server | What it proves |
|---|---|---|---|---|
| Unit | over 900 `Test*` functions | `internal/**/*_test.go` | no — `httptest.NewServer` in more than 90 files | request shape, payload decoding, schema, plan modifiers, error mapping |
| Acceptance (`TestAcc*`) | roughly 75 | `*_test.go` | no — an `httptest` server, driven by `TF_ACC=1` through Terraform Core (`providerserver.NewProtocol6WithError`) | that the provider produces consistent state end to end, which direct framework calls miss |
| Live acceptance (`TestLiveAcc*`) | 26 | `*_test.go` + `internal/acceptance` | yes — real Gravitino via podman | that real server behaviour matches the spec; `LivePreCheck` refuses to run against a mock (`contributing/live-acceptance-tests.md`) |
| Version matrix | 5 server versions | `.github/gravitino-versions.txt` | yes — Docker | the same suite passes on 1.1.1, 1.2.1, 1.3.0, 1.3.1 and 2.0.0 (`make testacc-matrix`) |

Coverage (59 of the 60 packages under `./internal/...` have tests; the counts move as packages
change). `make coverage` writes the unit profile, `make coverage-merge` merges it with the profile
the acceptance container writes (`-coverpkg=./internal/...`), and both print the per-function table
(`go tool cover -func`) that the `test`, `Coverage` and `acceptance` jobs publish in their job
summaries. `make coverage-gate` fails when a scope of the merged profile is below a floor in
`.github/coverage-baseline.txt`, the same file `make coverage-readme` renders README.md's badge and
block from. The `Coverage` job runs it on
every pull request; on `main` the acceptance job repeats it in the newest (`2.0.0`)
acceptance-matrix cell only, because the older cells skip the version-gated tests.

| Command | Total |
|---|---|
| `make coverage` (unit only, per package) | printed by the command |
| `make coverage-merge` (unit + acceptance; the profile the gate enforces) | printed by the command |
| `make coverage-gate` floors | `.github/coverage-baseline.txt` (84.5 total, plus a floor per scope such as `internal/provider` 95.0, `internal/datasources/schema` 96.5, `internal/datasources/partition` 93.5, `internal/client` 90.5) |

The merged profile is the number to quote, and the gate is the number that blocks a pull request; a
bare `-coverprofile` measures each package against its own statements only. Statement counts depend
on the Go patch release that produced the profile, and a merged profile takes them from the profile
`tfkit coverage merge` reads last, so compare within one toolchain; `go.mod` and the acceptance
container both use Go 1.27.3.

## Release pipeline

```
release.yml (a pushed signed v* tag; workflow_dispatch with inputs.tag
             republishes an existing tag)
        └─► provider-release.yml@v0.13.0 (the reusable workflow in
            terraform-provider-kit)
              └─ goreleaser job
                        ├─ goreleaser "~> v2", config .github/goreleaser.yml
                        ├─ CGO_ENABLED=0, -trimpath, -s -w, mod_timestamp = commit time
                        ├─ linux/darwin/windows × amd64/arm64, zip archives
                        ├─ <name>_<version>_SHA256SUMS (+ terraform-registry-manifest.json)
                        ├─ SHA256SUMS detach-signed with the release GPG key
                        ├─ actions/attest-build-provenance (OIDC) over the checksum file
                        │    └─ bundle attached as <name>_<version>_provenance.intoto.jsonl
                        ├─ SPDX-JSON SBOM (anchore/sbom-action)
                        └─ GitHub release with the registry install snippet (caberdo/gravitino)
```

The newest `CHANGELOG.md` section names the version; the repository has no `VERSION` file, and
the release pull request assembles the changelog from the `changelog.d/` fragments instead of
bumping one. A maintainer cuts and pushes the signed tag after that pull request merges, so the
reusable workflow's tag-creation job is skipped on every path here and nothing derives a version
from a file. The GPG private key and passphrase live in the repository's Actions secrets
(`GPG_PRIVATE_KEY`, `PASSPHRASE`) and are imported only by that workflow; the public half is
committed as `.github/release-signing-key.asc`, and `README.md#verifying-a-release` documents the
`gpg --verify` and `gh attestation verify` steps. Because GoReleaser runs with
`release.mode: replace`, dispatching `release.yml` with an existing tag republishes it
idempotently instead of calculating a new version.
