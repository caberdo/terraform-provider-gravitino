# A domain groups data assets, glossary terms and knowledge base articles.
# Objects join it through the backing tag, and membership flows down the
# metadata tree. Requires Gravitino >= 2.0.0.
resource "gravitino_domain" "finance" {
  metalake = gravitino_metalake.example.name
  name     = "Finance"
  comment  = "Finance business area"
  status   = "published"

  properties = {
    team = "finance"
  }

  # create = false binds an existing tag that accepts an assignment without a
  # value; create = true makes the server create a new valueless tag with the
  # domain.
  backing_tag = {
    name   = "finance"
    create = false
  }
}

# A domain nests one level deep under a top-level domain.
resource "gravitino_domain" "finance_eu" {
  metalake = gravitino_metalake.example.name
  name     = "Finance_EU"
  parent   = gravitino_domain.finance.name
  status   = "published"

  backing_tag = {
    name   = "finance_eu"
    create = true
  }
}
