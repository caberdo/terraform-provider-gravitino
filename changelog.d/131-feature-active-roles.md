The provider gains an optional `active_roles` set that sends Gravitino's
`X-Gravitino-Active-Roles` header on every request, narrowing each call to the union of just the
listed roles instead of every role the caller holds. Names are sorted and percent-encoded as the
Gravitino documentation requires, so non-ASCII names, commas and a literal `%` are supported; an
unset or empty set sends no header. `active_roles` requires Gravitino `2.0.0` or newer and fails the
provider configuration with an explicit diagnostic on an older or unidentifiable server. It is a
per-provider setting, so use a second provider block with an `alias` to vary the active roles per
resource. Can also be set through the comma-separated `GRAVITINO_ACTIVE_ROLES` environment variable.
