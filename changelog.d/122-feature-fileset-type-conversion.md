`gravitino_fileset` changes its `type` in place on Gravitino `2.0.0` or newer,
through the `updateType` request: converting `managed` to `external` and back
keeps the fileset identity, its storage location and its files. Converting to
`external` retains the data when the fileset is destroyed; converting to
`managed` hands the data to Gravitino, which then deletes it on destroy. An
older server cannot change the type, so the same change still plans a
replacement there, warns in the plan that it requires Gravitino `>= 2.0.0`, and
drops the existing fileset (and a managed fileset's data) first.
