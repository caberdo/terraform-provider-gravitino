data "gravitino_terms" "approved" {
  metalake      = "example_metalake"
  status        = "APPROVED"
  name_contains = "session"
  match         = ["session", "event"]
}
