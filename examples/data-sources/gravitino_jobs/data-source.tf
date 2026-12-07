data "gravitino_jobs" "example" {
  metalake = "example_metalake"
}

# The time filters and the sort order require Gravitino >= 2.0.0. Every supplied
# time filter must match, and jobs without a value for sort_by sort last.
data "gravitino_jobs" "started_since" {
  metalake      = "example_metalake"
  job_template  = "daily_etl"
  started_after = "2026-08-18T00:00:00Z"
  sort_by       = "startedAt"
  sort_order    = "desc"
}
