# Import an existing tag-policy association by metalake, tag, policy and selector.
# A TAG_VALUE selector carries its assignment value as the final segment.
terraform import gravitino_tag_policy_association.example my_metalake.PII.masking.TAG_VALUE.finance

# An ALL_VALUES selector has no selector value.
terraform import gravitino_tag_policy_association.example my_metalake.PII.masking.ALL_VALUES
