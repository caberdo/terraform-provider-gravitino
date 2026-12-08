# List the tags that select a policy, with the selector of each association.
data "gravitino_policy_tags" "masking" {
  metalake = "example_metalake"
  policy   = "masking"
}
