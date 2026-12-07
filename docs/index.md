---
page_title: "Gravitino Provider"
subcategory: ""
description: |-
  Terraform provider for Apache Gravitino, the unified metadata lakehouse: metalakes, catalogs, schemas, tables, views, filesets, topics, functions, models, tags, policies, roles, users, groups, ownership and jobs - 26 resources and 57 data sources.
---

# Gravitino Provider

Terraform provider for [Apache Gravitino](https://gravitino.apache.org/), the unified metadata
lakehouse. It speaks the Gravitino REST API directly, so metadata and access control live in the
same Terraform state as the rest of your infrastructure.

**26 resources and 57 data sources**, covering:

- **Metadata** - metalakes, catalogs (relational, fileset, messaging, model), schemas, tables with
  columns, partitioning and indexes, partitions, views, filesets, topics and functions
- **ML assets** - models and model versions
- **Governance** - tags, policies and their object associations (including 2.0.0 tag-based policy
  selection), roles and privileges, ownership,
  users and groups
- **Jobs** - job templates and job runs
- **Identity provider** - IDP users and groups
- **Server state** - the authenticated principal, health, liveness, readiness, the Iceberg REST
  endpoint, statistics and credentials

## Quick start

```terraform
terraform {
  required_providers {
    gravitino = {
      source  = "caberdo/gravitino"
      version = "~> 0.13"
    }
  }
}

provider "gravitino" {
  uri      = "http://localhost:8090"
  auth     = "basic"
  username = "admin"
  password = "admin"
}

resource "gravitino_metalake" "lake" {
  name    = "analytics"
  comment = "Metadata for the analytics platform"
}

resource "gravitino_catalog" "hive" {
  metalake         = gravitino_metalake.lake.name
  name             = "warehouse"
  type             = "relational"
  catalog_provider = "hive"
  properties = {
    "metastore.uris" = "thrift://localhost:9083"
  }
}

resource "gravitino_schema" "bronze" {
  metalake = gravitino_metalake.lake.name
  catalog  = gravitino_catalog.hive.name
  name     = "bronze"
}

resource "gravitino_table" "events" {
  metalake = gravitino_metalake.lake.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.bronze.name
  name     = "events"

  column {
    name = "id"
    type = "integer"
  }
  column {
    name = "payload"
    type = "string"
  }
}
```

The [README](https://github.com/caberdo/terraform-provider-gravitino#readme) documents every
resource, the complete resource and data source tables, release verification and a troubleshooting
FAQ.

## Requirements and compatibility

- Terraform 1.0 or later is required (plugin protocol 6.0).
- One provider build serves Apache Gravitino **v1.1.1** through **v2.0.0**. The provider asks the
  server for its version once, when it is configured (`GET /api/version`); CI runs the acceptance
  suite against `1.1.1`, `1.2.1`, `1.3.0`, `1.3.1` and `2.0.0`, from
  [`.github/gravitino-versions.txt`](https://github.com/caberdo/terraform-provider-gravitino/blob/main/.github/gravitino-versions.txt).
  `1.2.0` is still accepted by the gates but falls outside the tested window.
- The schema accepts the union of the supported versions and a runtime gate refuses a value or an
  endpoint an older server does not have with a diagnostic naming the required version
  (`Gravitino >= 1.2.0`, `>= 1.3.0`, `>= 1.3.1` or `>= 2.0.0`) instead of the server's opaque
  `400`/`404`.
  A surface that 2.0.0 removed fails the same way and names what replaced it. Restricted
  attributes say so in their schema description.
- Some resources need server-side configuration: `gravitino_role`, `gravitino_owner`,
  `gravitino_user` and `gravitino_group` require `gravitino.authorization.enable=true`;
  `gravitino_idp_user` and `gravitino_idp_group` require the built-in IDP plugin with the `basic`
  authenticator; jobs require a configured job executor; tables, views, functions, partitions and
  statistics require a lakehouse catalog (Hive or Iceberg).

### Gravitino 1.1.1 to 2.0.0

| Capability | 1.1.1 | 1.2.0 | 1.2.1 | 1.3.0 | 1.3.1 | 2.0.0 |
|---|---|---|---|---|---|---|
| `gravitino_function`, `gravitino_function`/`gravitino_functions` data sources | rejected | supported | supported | supported | supported | supported |
| `gravitino_view`, `gravitino_view`/`gravitino_views` data sources | rejected | rejected | rejected | supported | supported | supported |
| `gravitino_idp_user`, `gravitino_idp_group` and their data sources | rejected | rejected | rejected | supported when the IDP plugin is enabled | supported when the IDP plugin is enabled | supported when the IDP plugin is enabled |
| `gravitino_principal` data source | rejected | rejected | rejected | supported | supported (`service_admin`) | supported (`service_admin`) |
| `gravitino_health`, `gravitino_liveness`, `gravitino_readiness` data sources | rejected | rejected | rejected | supported | supported | supported |
| `gravitino_role` update of `securable_objects` | rejected (create/read/delete still work) | supported | supported | supported | supported | supported |
| `gravitino_owner.owner_type = GROUP` | rejected | rejected | rejected | supported | supported | supported |
| `gravitino_role` `FUNCTION` object type and the function privileges | rejected | rejected | rejected | supported | supported | supported |

### Gravitino 1.3.1 additions

| Capability | 1.3.0 | 1.3.1 | 2.0.0 |
|---|---|---|---|
| `gravitino_policy.supported_object_types` (`VIEW`, `FUNCTION`) | rejected at create/update | accepted | accepted, but no longer filters which objects the policy applies to |
| `gravitino_statistics` / `gravitino_credentials` `resource_type`, and `gravitino_tag_association` / `gravitino_policy_association` / `gravitino_object_tags` / `gravitino_object_policies` `object_type` (`VIEW`, and `FUNCTION` for policies) | rejected with an explicit diagnostic | accepted | accepted for the tag, statistics and credentials surfaces; the policy-association surfaces are not available (see below) |
| `gravitino_table` index `index_type` (`data_skipping_minmax`, `data_skipping_bloom_filter`, `data_skipping_set`) and index `properties` | rejected at create/update | accepted | accepted |
| `gravitino_table` / `gravitino_view` column type `external` (`{"type":"external","catalogString":"..."}`) | rejected at create/update | accepted | accepted |
| `gravitino_principal.service_admin` | always `false` | reported | reported |
| `gravitino_iceberg_rest_service` data source | endpoint does not exist | returns `uri`, or `null` when the service is unavailable | returns `uri`, or `null` when the service is unavailable |
| `gravitino_catalog_connection_test` existing-catalog variant | endpoint does not exist | supported | supported |
| `gravitino_catalog_connection_test` proposed-configuration variant | supported | supported | supported |

### Gravitino 2.0.0 additions

| Capability | 1.3.1 | 2.0.0 |
|---|---|---|
| `gravitino_table` index `index_type` (`data_skipping_ngrambfv1`, `data_skipping_tokenbfv1`, `data_skipping_text`, `data_skipping_vector_similarity`, `data_skipping_annoy`, `data_skipping_usearch`) | rejected at create with an explicit diagnostic | accepted |
| `gravitino_table` / `gravitino_view` column type `variant`, `null`, `geometry`, `geography`, `geometry(<srid>)` and `geography(<crs>,<algorithm>)` | rejected at create/update with an explicit diagnostic | accepted; Gravitino validates the parameters of the parameterised forms |
| `gravitino_tag_policy_association`, `gravitino_tag_policies` and `gravitino_policy_tags` data sources | endpoint does not exist: rejected with an explicit diagnostic | supported |

### Gravitino 2.0.0 removals

Gravitino 2.0.0 selects policies through tags, so the direct-association surfaces are removed:

| Capability | 2.0.0 |
|---|---|
| `gravitino_policy_association` | rejected with an explicit diagnostic: use `gravitino_tag_policy_association` to attach a policy to a tag, with `gravitino_tag_association` to attach the tag to objects |
| `gravitino_policy_objects` data source | rejected with an explicit diagnostic: use `gravitino_tag_objects` |

The `gravitino_secrets` data source is supported from 2.0.0, which shipped the secrets API (the
1.4 line never released).

## Verifying a release

Releases are built from GPG-signed tags and ship checksums signed with the
[release signing key](https://github.com/caberdo/terraform-provider-gravitino/blob/main/.github/release-signing-key.asc)
(fingerprint `B6E21D8E7BE46C88492A7516BAD489AD0A93C1F6`), SLSA build provenance, an SPDX SBOM and
the Terraform registry manifest:

```bash
gpg --verify terraform-provider-gravitino_<version>_SHA256SUMS.sig \
             terraform-provider-gravitino_<version>_SHA256SUMS
gh attestation verify terraform-provider-gravitino_<version>_linux_amd64.zip \
  --repo caberdo/terraform-provider-gravitino
```

## Timeouts and retries

Each HTTP attempt is bounded by `timeout` (default `30s`; also settable through `GRAVITINO_TIMEOUT`).
Raise it for a slow backend, for example a remote metastore behind
`gravitino_catalog_connection_test`:

```hcl
provider "gravitino" {
  uri     = "http://localhost:8090"
  timeout = "2m"
}
```

Transient failures — `429`, `500`, `502`, `503`, `504` and a reset connection — are retried up to
three times with exponential backoff and jitter, honouring `Retry-After` up to a 2 s cap. Only
requests that are safe to repeat are retried: `GET`, `PUT`, `PATCH`, `DELETE` and the read-only
catalog connection probes. A create (`POST`) is never retried, so a `503` that arrives after the
server committed the write cannot create a second object. Every request carries
`User-Agent: terraform-provider-gravitino/<version>`.

## Authentication

The provider supports five authentication methods: `none` (default), `simple`, `basic`, `oauth`, and `kerberos`. Set the `auth` attribute to choose a method.

### None (no authentication)

```hcl
provider "gravitino" {
  uri  = "http://localhost:8090"
  auth = "none"
}
```

### Simple (OS user)

Uses the current OS user or the `GRAVITINO_USER` environment variable.

```hcl
provider "gravitino" {
  uri  = "http://localhost:8090"
  auth = "simple"
}
```

### Basic (username/password)

```hcl
provider "gravitino" {
  uri      = "http://localhost:8090"
  auth     = "basic"
  username = "admin"
  password = var.gravitino_password
}
```

### OAuth2 static bearer token

```hcl
provider "gravitino" {
  uri         = "http://localhost:8090"
  auth        = "oauth"
  oauth_token = var.gravitino_token
}
```

### OAuth2 client credentials flow (auto-refresh)

```hcl
provider "gravitino" {
  uri                = "http://localhost:8090"
  auth               = "oauth"
  oauth_client_id     = var.oauth_client_id
  oauth_client_secret = var.oauth_client_secret
  oauth_server_uri    = "http://localhost:8177"
  oauth_token_path    = "/oauth2/token"
  oauth_scope         = "test"
}
```

### Kerberos (keytab)

```hcl
provider "gravitino" {
  uri                 = "http://gravitino.example.com"
  auth                = "kerberos"
  kerberos_principal  = "HTTP/gravitino.example.com@EXAMPLE.COM"
  kerberos_keytab     = "/etc/security/gravitino.keytab"
}
```

### Kerberos (ticket cache)

```hcl
provider "gravitino" {
  uri                      = "http://gravitino.example.com"
  auth                     = "kerberos"
  kerberos_principal        = "HTTP/gravitino.example.com@EXAMPLE.COM"
  kerberos_use_ticket_cache = true
}
```

## Active roles (Gravitino 2.0.0)

By default Gravitino evaluates every request against every role the caller holds.
`active_roles` narrows that set by sending `X-Gravitino-Active-Roles` on every request, so a
workload runs with only the roles it needs. Narrowing never widens access: the server checks the
names against the caller's grants, and a `DENY` held by any role still applies.

```hcl
provider "gravitino" {
  uri          = "http://localhost:8090"
  auth         = "basic"
  username     = "admin"
  password     = var.gravitino_password
  active_roles = ["analyst", "reader"]
}
```

Role names are sent in a deterministic (sorted) order and percent-encoded as the
[Gravitino documentation](https://github.com/apache/gravitino/blob/branch-2.0/docs/security/access-control.md#narrowing-access-with-active-roles)
requires, so a non-ASCII name such as `vrf_角色` travels as `vrf_%E8%A7%92%E8%89%B2`. The keywords
`ALL` and `NONE` are sent verbatim. An unset or empty set sends no header, which the server reads as
`ALL`. Configuring `active_roles` against a server older than 2.0.0 fails the provider
configuration with a diagnostic instead of silently sending a header the server ignores.

`active_roles` is a **per-provider** setting: Terraform has no per-resource argument for it. To
apply a different set of roles to one resource, declare a second provider block with an alias and
select it from that resource:

```hcl
provider "gravitino" {
  alias = "narrowed"
  # uri, auth and the other settings are not inherited by an aliased block
  uri          = "http://localhost:8090"
  auth         = "basic"
  username     = "admin"
  password     = var.gravitino_password
  active_roles = ["reader"]
}

resource "gravitino_catalog" "read_only_view" {
  provider = gravitino.narrowed
  # ...
}
```

## Community

- [Issues and feature requests](https://github.com/caberdo/terraform-provider-gravitino/issues)
- [Changelog](https://github.com/caberdo/terraform-provider-gravitino/blob/main/CHANGELOG.md)
- [Security policy](https://github.com/caberdo/terraform-provider-gravitino/blob/main/.github/SECURITY.md)
- [Contributing](https://github.com/caberdo/terraform-provider-gravitino/blob/main/.github/CONTRIBUTING.md)
- [Support](https://github.com/caberdo/terraform-provider-gravitino/blob/main/SUPPORT.md)

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `active_roles` (Set of String) Roles to activate on every Gravitino API request, sent as the `X-Gravitino-Active-Roles` header. The server evaluates each request against the union of just these roles instead of every role the caller holds, which narrows but never widens access; a `DENY` carried by any role still applies. Role names are matched exactly and percent-encoded as they are sent, so non-ASCII names, commas and a literal `%` are supported. The keyword `ALL` activates every role and `NONE` activates none; an unset or empty set sends no header, which the server reads as `ALL`. Requires Gravitino >= 2.0.0; configuring it against an older server is a configure-time error. This is a per-provider setting: Terraform has no per-resource argument for it, so declare a second `provider "gravitino"` block with `alias` and select it from a resource with `provider = gravitino.<alias>` to vary the active roles per resource. Can also be set via the comma-separated GRAVITINO_ACTIVE_ROLES environment variable.
- `auth` (String) Authentication method: 'none', 'simple', 'basic', 'oauth', or 'kerberos'. 'simple' authenticates as the OS user (honouring the GRAVITINO_USER environment variable). Can also be set via GRAVITINO_AUTH environment variable.
- `kerberos_keytab` (String, Sensitive) Path to Kerberos keytab file. Can also be set via GRAVITINO_KERBEROS_KEYTAB environment variable.
- `kerberos_principal` (String) Kerberos principal (e.g. HTTP/server@REALM). Can also be set via GRAVITINO_KERBEROS_PRINCIPAL environment variable.
- `kerberos_use_ticket_cache` (Boolean) Use Kerberos ticket cache instead of keytab. Can also be set via GRAVITINO_KERBEROS_USE_TICKET_CACHE environment variable.
- `oauth_client_id` (String) OAuth2 client ID for client credentials flow. Can also be set via GRAVITINO_OAUTH_CLIENT_ID environment variable.
- `oauth_client_secret` (String, Sensitive) OAuth2 client secret for client credentials flow. Can also be set via GRAVITINO_OAUTH_CLIENT_SECRET environment variable.
- `oauth_scope` (String) OAuth2 scope for client credentials flow. Can also be set via GRAVITINO_OAUTH_SCOPE environment variable.
- `oauth_server_uri` (String) OAuth2 server URI for client credentials flow. Can also be set via GRAVITINO_OAUTH_SERVER_URI environment variable.
- `oauth_token` (String, Sensitive) OAuth2 bearer token. Can also be set via GRAVITINO_OAUTH_TOKEN environment variable.
- `oauth_token_path` (String) OAuth2 token endpoint path (e.g. /oauth2/token). Can also be set via GRAVITINO_OAUTH_TOKEN_PATH environment variable.
- `password` (String, Sensitive) Password for basic authentication. Can also be set via GRAVITINO_PASSWORD environment variable.
- `timeout` (String) HTTP request timeout as a Go duration string, for example `30s` or `2m`. Defaults to `30s`. Can also be set via GRAVITINO_TIMEOUT environment variable.
- `uri` (String) The URI of the Gravitino server. Can also be set via GRAVITINO_URI environment variable.
- `username` (String) Username for simple/basic authentication (simple falls back to GRAVITINO_USER). Can also be set via GRAVITINO_USERNAME environment variable.
