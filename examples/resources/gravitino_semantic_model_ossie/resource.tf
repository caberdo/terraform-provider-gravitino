# Import a Semantic Model from a standalone Apache Ossie document. The document
# is sent to the server verbatim and keeps its full fidelity.
resource "gravitino_semantic_model_ossie" "sales" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name

  format = "yaml"
  document = <<-EOT
    version: "0.2.0.dev0"
    name: sales_model
    description: Governed sales definitions
    ai_context:
      instructions: Use certified sales metrics for revenue questions
    datasets:
      - name: orders
        source: hive_catalog.example_schema.orders
        primary_key: ["order_id"]
        fields:
          - name: order_id
            expression:
              dialects:
                - dialect: ANSI_SQL
                  expression: order_id
          - name: order_amount
            expression:
              dialects:
                - dialect: ANSI_SQL
                  expression: order_amount
            datatype: Decimal
    metrics:
      - name: total_revenue
        expression:
          dialects:
            - dialect: ANSI_SQL
              expression: SUM(orders.order_amount)
        datatype: Decimal
  EOT
}
