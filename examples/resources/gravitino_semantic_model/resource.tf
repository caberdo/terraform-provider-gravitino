# A Semantic Model is the vendor-neutral definition of the metrics and
# dimensions of the tables in a schema. Requires Gravitino >= 2.0.0.
resource "gravitino_semantic_model" "sales" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
  name     = "sales_model"
  comment  = "Governed sales definitions"

  definition = {
    ai_context = {
      instructions = "Use certified sales metrics for revenue questions"
      synonyms     = ["sales semantics"]
    }

    datasets = [{
      name = "orders"
      source = {
        namespace = [gravitino_catalog.hive.name, gravitino_schema.example.name]
        name      = "orders"
      }
      primary_key = ["order_id"]
      description = "Governed order facts"

      fields = [
        {
          name        = "order_id"
          expression  = { dialects = [{ dialect = "ANSI_SQL", expression = "order_id" }] }
          description = "The order identifier"
        },
        {
          name        = "order_amount"
          expression  = { dialects = [{ dialect = "ANSI_SQL", expression = "order_amount" }] }
          datatype    = "Decimal"
          description = "Order amount before refunds"
        },
        {
          name       = "order_time"
          expression = { dialects = [{ dialect = "ANSI_SQL", expression = "order_time" }] }
          dimension  = { is_time = true }
          datatype   = "DateTimeTz"
        },
      ]
    }]

    metrics = [{
      name        = "total_revenue"
      expression  = { dialects = [{ dialect = "ANSI_SQL", expression = "SUM(orders.order_amount)" }] }
      datatype    = "Decimal"
      description = "Total revenue across all orders"
      ai_context  = { examples = ["What was revenue last month?"] }
    }]
  }

  properties = {
    domain = "sales"
  }
}
