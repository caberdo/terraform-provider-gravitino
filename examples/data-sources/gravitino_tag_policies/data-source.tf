# List the policies a tag selects, with the selector of each association.
data "gravitino_tag_policies" "pii" {
  metalake = "example_metalake"
  tag      = "PII"
}
