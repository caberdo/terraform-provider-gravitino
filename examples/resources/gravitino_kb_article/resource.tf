resource "gravitino_kb_article" "revenue_guide" {
  metalake = gravitino_metalake.example.name
  name     = "revenue-guide"
  title    = "Revenue guide"
  status   = "PUBLISHED"

  body = {
    format  = "MARKDOWN"
    content = <<-EOT
      # Revenue guide

      Revenue excludes refunds. See the [finance handbook](https://example.com/finance).
    EOT
  }

  # The knowledge base selects the governing domain; an empty set means General.
  domains  = ["Finance"]
  terms    = ["net-revenue"]
  synonyms = ["turnover", "sales"]

  objects = [{
    type      = "TABLE"
    namespace = ["iceberg", "sales"]
    name      = "orders"
  }]

  comment          = "How revenue is calculated"
  source_reference = "https://example.com/finance/revenue"
  properties = {
    team = "finance"
  }
}
