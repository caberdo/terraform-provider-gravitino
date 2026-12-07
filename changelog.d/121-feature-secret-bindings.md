`gravitino_catalog`, `gravitino_schema` and `gravitino_fileset` gain optional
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
