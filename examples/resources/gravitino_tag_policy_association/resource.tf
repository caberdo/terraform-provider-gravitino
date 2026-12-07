# Attach a policy to a tag, the governance model Gravitino 2.0.0 uses instead
# of direct policy associations. This association applies the data-retention
# policy to every PII tag assigned the value "finance".
resource "gravitino_tag_policy_association" "pii_data_retention" {
  metalake       = gravitino_metalake.example.name
  tag            = gravitino_tag.pii.name
  policy         = gravitino_policy.data_retention.name
  selector_type  = "TAG_VALUE"
  selector_value = "finance"
}
