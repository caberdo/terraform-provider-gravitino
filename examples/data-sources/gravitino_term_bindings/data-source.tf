data "gravitino_term_bindings" "session_events" {
  metalake = "example_metalake"
  term     = "session.events"
  kind     = "IMPLEMENTED_BY"
}
