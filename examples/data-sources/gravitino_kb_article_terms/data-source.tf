data "gravitino_kb_article_terms" "first_page" {
  metalake = "example_metalake"
  name     = "revenue-guide"
  limit    = 20
  offset   = 0
}

# has_more reports whether another readable binding follows the page.
output "more_terms" {
  value = data.gravitino_kb_article_terms.first_page.has_more
}
