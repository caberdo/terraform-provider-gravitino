resource "gravitino_tag" "pii" {
  metalake = gravitino_metalake.example.name
  name     = "PII"
  comment  = "Personally Identifiable Information"
}

resource "gravitino_tag" "confidential" {
  metalake   = gravitino_metalake.example.name
  name       = "confidential"
  comment    = "Confidential data requiring special access"
  properties = {
    "classification" = "internal"
    "retention"      = "90d"
  }
}

# Gravitino >= 2.0.0: constrain the values the tag may be assigned with.
# Omit allowed_values to allow any value; set it to [] to allow only a
# value-less association. allowed_values is create-only: changing it on an
# existing tag fails with an explicit diagnostic.
resource "gravitino_tag" "environment" {
  metalake       = gravitino_metalake.example.name
  name           = "environment"
  comment        = "Deployment environment"
  allowed_values = ["dev", "staging", "prod"]
}
