# Database migrations

SQL files in this directory are embedded in the server executable. Number them consecutively, starting with `001_short_description.sql`.

The runner manages each file's transaction and migration-version update; do not include transaction control statements in the SQL.
