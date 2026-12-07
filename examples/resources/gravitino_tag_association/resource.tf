# Attach existing tags directly to a metadata object. The object is identified
# by its type and its full name relative to the metalake (without the metalake
# prefix). Adding or removing entries updates the association in place; destroy
# detaches every tag this resource manages.
resource "gravitino_tag_association" "orders_pii" {
  metalake         = gravitino_metalake.example.name
  object_type      = "TABLE"
  object_full_name = "sales.orders"
  tags             = [gravitino_tag.pii.name, gravitino_tag.confidential.name]
}

# A column carries tags with its own full name, including the table name.
resource "gravitino_tag_association" "orders_email_column" {
  metalake         = gravitino_metalake.example.name
  object_type      = "COLUMN"
  object_full_name = "sales.orders.email"
  tags             = [gravitino_tag.pii.name]
}

# Gravitino >= 2.0.0: attach a tag with an assignment value. A name belongs in
# tags (no value) or in assignments (with a value), never in both. The value
# must be one of the tag's allowed_values. Whenever at least one value is set,
# the provider sends the v2 associateTags request.
resource "gravitino_tag_association" "orders_environment" {
  metalake         = gravitino_metalake.example.name
  object_type      = "TABLE"
  object_full_name = "sales.orders"
  tags             = []
  assignments = [
    {
      name  = gravitino_tag.environment.name
      value = "prod"
    },
  ]
}
