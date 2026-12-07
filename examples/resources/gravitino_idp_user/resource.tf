# Built-in IDP user for local authentication
resource "gravitino_idp_user" "alice" {
  name     = "alice"
  password = "Passw0rd-Alice12"

  # `enabled` requires Gravitino >= 2.0.0. Omit it to keep the server's value.
  enabled = true
}

resource "gravitino_idp_user" "bob" {
  name     = "bob"
  password = "Passw0rd-Bob1234"
}

# A non-admin user changing their own password on Gravitino >= 2.0.0 also sets
# `old_password` to the password it replaces. A service admin resetting another
# user's password omits it.
