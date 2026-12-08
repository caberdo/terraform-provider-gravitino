`gravitino_policy` with `policy_type = "system_access_control"` now applies on Gravitino `2.0.0`. The
server returns the access-control privilege enum in lowercase (`select_table`) while the schema
plans the canonical uppercase form, which made every create fail with "Provider produced
inconsistent result after apply"; the read path now maps the privileges back to uppercase. The
live test creates a real `gravitino_role` for `applicable_roles` instead of naming a role that a
fresh metalake does not have.
