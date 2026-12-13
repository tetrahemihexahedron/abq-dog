# SQLite and Go

Use one SQLite database file shared by the web server and worker on the same host. SQLite runs inside each Go process; it does not need a separate database service. Keep the integration small: standard Go SQL APIs, handwritten SQL, and a simple migration runner.

## Dependencies

- Use Go's **`database/sql`** package with **`modernc.org/sqlite`**, registered under the driver name `sqlite`. This driver includes a CGo-free SQLite implementation, so database access does not require a C compiler, SQLite headers, or a system SQLite shared library.
- Add the latest stable compatible driver release when implementing database access, and pin it through `go.mod` and `go.sum`. Use the same dependency versions in development and production; the application uses the driver's bundled SQLite, not whichever SQLite library happens to be installed on the host.
- The `sqlite3` CLI is useful for inspection and maintenance, but is not an application runtime dependency. Its SQLite version may differ from the application's; application behavior and tests must use the pinned Go driver.

No ORM, SQL generator, or general repository framework is needed initially.

## Location and access

Use **`data/abqdog.sqlite`** in development, outside the public asset roots and ignored by Git. Accept a database path in runtime configuration; use an explicit absolute path in production and resolve relative development paths once at startup.

In production, use **`/app/data/abqdog.sqlite`** in both Go containers, with the host's persistent data directory mounted at `/app/data`. See [infrastructure.md](infrastructure.md) for the planned `PROD_DATA_DIR` mount and shared production identity.

- Mount the **directory**, not just the database file: SQLite must be able to create adjacent `-wal` and `-shm` files. Both processes need compatible ownership and read/write permissions on the directory and files.
- Keep the database private and inaccessible through Caddy. Use a local filesystem with reliable SQLite locking, not a network filesystem shared between hosts.
- Open an existing database with URI `mode=rw` during ordinary application startup. Only the explicit migration command uses `mode=rwc` to create a missing database. A missing mount or mistaken path should fail, not silently create a fresh database.

## Connections and SQLite configuration

Open one long-lived **`*sql.DB` per process** and share it across goroutines. It is a connection pool, not a single connection. Start with `SetMaxOpenConns(1)` and `SetMaxIdleConns(1)` in each process, with no connection lifetime limit. This serializes database access within a process without introducing separate read/write pools; SQLite still coordinates access between processes.

Use these settings:

| Setting | Value | Application |
| --- | --- | --- |
| `journal_mode` | `WAL` | Set when initializing the database; verify at startup. It persists with the database. |
| `foreign_keys` | `ON` | Enable on every connection. |
| `busy_timeout` | **5000 ms** | Set on every connection to allow short waits for another writer. |
| `synchronous` | `FULL` | Set on every connection; favor committed-write durability over a small performance gain. |
| Transaction locking | `immediate` | Use the driver's `_txlock` option for explicit transactions. |

WAL allows readers alongside a writer, but SQLite still permits only **one writer at a time**. `FULL` in WAL mode synchronizes commits; do not disable journaling or synchronization to improve benchmarks. Keep SQLite's default automatic WAL checkpointing initially.

Configure connection-scoped settings through the driver's DSN options so replacement connections receive them too. Running a PRAGMA once through a pooled `*sql.DB` is not sufficient. An illustrative runtime URI is:

```text
file:///app/data/abqdog.sqlite?mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_txlock=immediate
```

Build the file URI and query parameters with `net/url`, using an absolute path and application-controlled options rather than concatenating arbitrary path text or accepting a raw DSN from a request.

`sql.Open` does not establish a connection. Follow it with a bounded `PingContext`, verify the effective PRAGMAs and migration version, and fail startup on errors or unexpected settings. Close the handle if initialization fails. During normal shutdown, stop database users before closing it.

## Go API and query practices

Keep SQLite infrastructure in **`internal/database`**: opening and configuring `*sql.DB`, validating connection settings, embedding and running migrations, and checking migration versions. This package does not depend on `storage`.

Keep application-specific SQL operations, transaction boundaries, and filesystem persistence in **`internal/storage`**. Entrypoints obtain a `*sql.DB` from `database`, pass it to `storage`, and own its shutdown after database users have stopped. Callers use focused storage operations rather than a generic query API.

Use the standard `*sql.DB` as the boundary between infrastructure and storage; no custom database interface or query wrappers are needed.

Use `database/sql` directly:

- `ExecContext` for statements without returned rows; inspect the result where the operation requires it.
- `QueryRowContext` followed by `Scan` for one row. Errors, including `sql.ErrNoRows`, are reported by `Scan`.
- `QueryContext` for multiple rows. Close `Rows` promptly and check `Rows.Err()` after iteration; an open cursor holds a connection and can delay WAL checkpointing.
- `BeginTx(ctx, nil)` for a short atomic unit, followed by operations on the returned `*sql.Tx`, `Commit`, and a deferred `Rollback` for error paths. Always check the commit error.

Use bound parameters (`?`) for query values, not string interpolation. SQL structure, including identifiers and PRAGMA settings that cannot be bound, must remain application-controlled. Propagate contexts and use finite operation deadlines. The busy timeout bounds lock waiting, not the total duration of an operation.

With `_txlock=immediate`, explicit transactions acquire the writer reservation at the start, avoiding a later read-to-write upgrade. This applies to every explicit transaction on the handle; ordinary single-query reads do not need one. Keep transactions short, with no network calls or lengthy processing inside them.

With a one-connection pool, do not issue another operation through `*sql.DB` while holding its transaction or an unclosed result set: it can wait for the connection it already holds. Use the transaction consistently and finish consuming/closing rows before further work.

Wrap and return errors; log them once at the application boundary. Use `errors.Is` for `sql.ErrNoRows` and `errors.As` to inspect the driver's numeric error codes when distinguishing SQLite failures, not error-message matching. Lock contention can still produce `SQLITE_BUSY`; do not add unbounded retries or blindly replay transactions after uncertain failures.

## Migrations: storage, naming, and execution

Store migrations alongside the infrastructure code in **`internal/database/migrations/`** and embed them through the `database` package with `go:embed`. Deployment must not depend on loose SQL files in a host checkout.

Before the database is first deployed to production, migrations may be rewritten, combined, or renumbered. Recreate affected development databases from scratch after rewriting; `user_version` tracks migration numbers, not changes to file contents.

- Use filenames such as **`001_short_description.sql`**: a zero-padded three-digit number followed by a concise snake_case description. Start at `001` and keep a single increasing sequence.
- Keep one forward migration per file. From the first production deployment onward, do not edit or renumber applied migrations or reuse their numbers; add another migration for later changes. Automatic down migrations are unnecessary for this project.
- Use a small SQLite-specific runner over `database/sql`, with **`PRAGMA user_version`** tracking the last applied migration number. A separate migration framework is not needed initially.
- Apply pending files in numeric order. Run each file and its version update in the **same transaction**, rolling both back on failure. Migration files must not contain their own `BEGIN`/`COMMIT`; keep configuration and maintenance operations that cannot run transactionally outside this sequence.

Provide an explicit migration mode/subcommand on the server executable. For deployment, stop both Go processes, take a backup, run migrations once from the new release, then start the processes. Brief downtime is acceptable; do not have the web server and worker independently migrate on ordinary startup.

Normal startup must require a migration version matching the executable's embedded migrations, rejecting both pending migrations and a database newer than the executable. An application-image rollback does not undo migrations: restore a compatible backup if needed. Keep migration error reporting clear and leave a failed step unapplied.

## Backups, maintenance, and tests

For this project's scale, a brief shutdown for backup is sufficient. Stop both processes and close other database connections before copying the database. Keep any remaining `-wal` with its matching database file. The WAL may contain committed changes absent from the main file: never copy only the main file while it is in use or delete sidecars as a repair technique. For a live backup, use SQLite's backup API or the CLI's `.backup` instead of a plain file copy.

Keep backups off-host and test restoration into a separate location, including `PRAGMA quick_check` and opening with a compatible application release. Coordinate backups with other persistent application files as described in [infrastructure.md](infrastructure.md).

Use real file-backed databases under `t.TempDir()` for focused database and storage tests, using the same driver, settings, and migrations as the application. This exercises WAL and locking without the per-connection lifetime surprises of `:memory:`. Cover fresh and upgraded databases, failed migration rollback, and configuration on reopened connections; add contention tests when concurrent operations are introduced. Include `go test -race ./...` in regular checks.

## References

- [Go `database/sql`](https://pkg.go.dev/database/sql)
- [`modernc.org/sqlite`, including DSN options](https://pkg.go.dev/modernc.org/sqlite)
- [SQLite WAL](https://sqlite.org/wal.html)
- [SQLite PRAGMAs](https://sqlite.org/pragma.html)
- [SQLite backup API](https://sqlite.org/backup.html)
