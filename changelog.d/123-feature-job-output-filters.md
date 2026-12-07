`gravitino_job` and the `gravitino_job`/`gravitino_jobs` data sources expose the Gravitino
`2.0.0` job additions: `runtime_job_template` (the resolved template that was submitted, with the
placeholders replaced), and the captured `stdout`/`stderr` output, which is only fetched by an
opt-in `include_output = true` with optional `output_max_lines`/`output_max_bytes` caps. The
`gravitino_jobs` data source also accepts the `queued_after`, `started_after`, `finished_after`,
`sort_by` and `sort_order` filters, and sends `job_template` to the server as `jobTemplateName`.
Without `include_output` no output parameter is sent and `stdout`/`stderr` stay null, so a plan
never pulls large logs. The output is not marked sensitive: it is opt-in, and a job's logs are
part of the state the run produces. Every new field and argument requires Gravitino `>= 2.0.0`
and fails with an explicit diagnostic on an older server; `runtime_job_template` is null there.
