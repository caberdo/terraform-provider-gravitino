# List the tags attached to a metadata object. The result includes tags
# inherited from the object's ancestors. `tags` holds the names; `assignments`
# adds the assignment value each tag carries (Gravitino >= 2.0.0) and whether
# the association is inherited.
data "gravitino_object_tags" "orders" {
  metalake         = "example_metalake"
  object_type      = "TABLE"
  object_full_name = "sales.orders"
}

output "orders_environment" {
  value = [
    for assignment in data.gravitino_object_tags.orders.assignments :
    assignment.value if assignment.name == "environment"
  ]
}
