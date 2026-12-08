`gravitino_catalog`, `gravitino_schema` and `gravitino_fileset` keep a configured
property value in state when Gravitino `2.0.0` omits or masks it in the API
response. The server omits reserved and hidden properties and returns other
hidden values (credentials, for example) as `******`; storing that mask failed
the apply with "inconsistent values for sensitive attribute" on a catalog and
caused a perpetual diff on a schema or fileset. The configured value now stays
in state, and one warning names the keys the server did not return, because a
change made outside Terraform to those keys cannot be detected.
