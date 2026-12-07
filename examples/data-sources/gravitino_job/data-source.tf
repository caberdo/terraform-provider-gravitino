data "gravitino_job" "example" {
  metalake = "example_metalake"
  job_id   = "job-1234567890"
}

# The captured output is only fetched when include_output is true (requires
# Gravitino >= 2.0.0); without it stdout and stderr stay null and no output
# parameter is sent to the server.
data "gravitino_job" "example_output" {
  metalake         = "example_metalake"
  job_id           = "job-1234567890"
  include_output   = true
  output_max_lines = 100
}

output "example_job_stdout" {
  description = "The captured standard output of the job run."
  value       = data.gravitino_job.example_output.stdout
}
