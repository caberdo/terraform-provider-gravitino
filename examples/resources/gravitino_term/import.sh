# Import an existing term by metalake and term name. Only the first dot separates
# the metalake from the name, so a dotted term name round-trips unchanged.
terraform import gravitino_term.example my_metalake.session.events
