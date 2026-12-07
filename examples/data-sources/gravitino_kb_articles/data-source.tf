data "gravitino_kb_articles" "published" {
  metalake           = "example_metalake"
  status             = "PUBLISHED"
  include_deprecated = false
  limit              = 20
  offset             = 0
}

# Filter by a bound asset: type, namespace components and name.
data "gravitino_kb_articles" "orders" {
  metalake    = "example_metalake"
  object_type = "TABLE"
  namespace   = ["iceberg", "sales"]
  name        = "orders"
}
