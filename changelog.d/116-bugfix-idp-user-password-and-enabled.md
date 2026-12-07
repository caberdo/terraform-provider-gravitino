`gravitino_idp_user` updates a password on Gravitino `2.0.0` again, using
`PUT /idp/users/{user}/password` with `newPassword` (and, for a self-service change, the new optional
sensitive `old_password`); servers before `2.0.0` keep the old `PUT /idp/users/{user}` request with
`password`. The resource and its data source now expose `enabled`, which Gravitino `2.0.0` added and
updates through `PUT /idp/users/{user}/enabled`; on older servers a non-default `enabled` value or
`old_password` fails with an explicit `Requires Gravitino >= 2.0.0` diagnostic instead of being
ignored. Existing state needs no migration: `enabled` defaults to `true`, the value older servers
always report.
