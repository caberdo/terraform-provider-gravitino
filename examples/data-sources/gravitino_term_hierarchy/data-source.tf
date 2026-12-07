data "gravitino_term_hierarchy" "session_events_children" {
  metalake  = "example_metalake"
  term      = "session.events"
  direction = "NARROWER"
}
