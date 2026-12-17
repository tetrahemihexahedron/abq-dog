# SQLite and Go

Use one SQLite database file shared by the web server and worker on the same host. SQLite runs inside each Go process; it does not need a separate database service. Keep the integration small: standard Go SQL APIs, handwritten SQL, and a simple migration runner.

## Dependencies

- Use Go's **`database/sql`** package with **`modernc.org/sqlite`**, registered under the driver name `sqlite`. This driver includes a CGo-free SQLite implementation, so database access does not require a C compiler, SQLite headers, or a system SQLite shared library.
- Add the latest stable compatible driver release when implementing database access, and pin it through `go.mod` and `go.sum`. Use the same dependency versions in development and production; the application uses the driver's bundled SQLite, not whichever SQLite library happens to be installed on the host.
- The `sqlite3` CLI is useful for inspection and maintenance, but is not an application runtime dependency. Its SQLite version may differ from the application's; application behavior and tests must use the pinned Go driver.

No ORM, SQL generator, or general repository framework is needed initially.

## Location and access

Configure the database file with **`DATABASE_PATH`**; the executable rejects an unset or empty value. Development Compose supplies **`data/database/abqdog.sqlite`** by default, outside the public asset roots and ignored by Git. Resolve relative paths once at startup; production Compose sets an explicit absolute path.

In production, use **`/app/data/database/abqdog.sqlite`** in both Go containers, with the host's persistent data directory mounted at `/app/data`. See [infrastructure.md](infrastructure.md) for the `PROD_DATA_DIR` mount and shared production identity.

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
file:///app/data/database/abqdog.sqlite?mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_txlock=immediate
```

Build the file URI and query parameters with `net/url`, using an absolute path and application-controlled options rather than concatenating arbitrary path text or accepting a raw DSN from a request.

`sql.Open` does not establish a connection. Follow it with `PingContext`, verify the effective PRAGMAs and migration version under one five-second startup deadline, and fail startup on errors or unexpected settings. Close the handle if initialization fails. During normal shutdown, stop database users before closing it.

## Application records

Use two main application record types, with application SQL in `internal/storage`:

- **Submissions:** submitted information, photo ID, return-link identifier, review/publication state, and current gallery variants. See [submission.md](submission.md) for the form and workflow.
- **Generations:** one row per intended API call, linked to its submission by a foreign key. One submission can have multiple generations. Allocate its balloon ID and create the row before dispatch, then update the outcome, including failed or interrupted attempts. The same balloon ID identifies the potential image; no additional externally assigned attempt ID or separate balloon table is needed.

Generate random photo and balloon IDs with exactly 10 lowercase alphanumeric characters (`a–z`, `0–9`), sampled uniformly using Go's `crypto/rand`, and enforce database uniqueness. The photo ID and submission return-link identifier are distinct from the submission's primary key and from each other; the return-link identifier is also independent of balloon IDs. Repeating local image processing does not create a new generation row or balloon ID.

Store current variants as a small JSON list on the owning submission/generation row, not separate variant records or filesystem sidecars. Lists may differ between submissions. For example:

```json
[
  { "file": "w640.jpg", "width": 640, "height": 480 },
  { "file": "w1280.avif", "width": 1280, "height": 960 }
]
```

Filenames are relative to the photo/balloon's media directory. Use a defined Go type and validate filenames/dimensions when writing or loading the list. Balloon variants also retain the canvas/visible-bounds information required by [scene.md](scene.md). Fixed original/reference paths are derived from IDs; no separate file keys or absolute paths need to be stored. Original dimensions or a hash are optional if useful; validation does not require retaining every measurement.

Select generation metadata from the result described in [imagegen.md](imagegen.md): start/finish times, requested/reported models, exact prompt/settings, API outcome, sanitized failure details, provider IDs/status, usage, and billing uncertainty. Track output/publication state separately so a local failure does not erase a successful API outcome. Exact fields can be finalized during implementation; do not store credentials, full HTTP bodies, or duplicate base64 image payloads. Store the balloon's alt text on the generation row.

Use ordinary columns for values likely to be filtered or joined and JSON text for provider-specific settings and usage. The application validates JSON before saving; this schema does not require SQLite JSON functions.

Enable foreign keys on every connection. Store timestamps consistently as UTC RFC 3339 text and duration as integer milliseconds. Empty/unavailable optional values become SQL `NULL`, not fabricated values or empty JSON objects.

No general asset graph, event log, or local processing-history records are needed. Durable worker jobs are separate coordination state, not a processing-history system.

### File/database coordination

Finalize durable files before committing references to them, and update variant lists/publication state only after required files exist durably. File finalization and SQL commit are not one atomic operation; crashes can leave orphaned files. On definite acceptance failure, remove newly finalized uploads known to be unreferenced. After an uncertain commit, check committed references before deleting anything. Preserve available paid output if recording its completion fails, rather than automatically generating again. See [file_storage.md](file_storage.md) for filesystem operations and [imagegen.md](imagegen.md) for ambiguous API outcomes.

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

- Use filenames such as **`001_short_description.sql`**: a zero-padded three-digit number followed by a concise snake_case description. Start at `001` and number files consecutively.
- Keep one forward migration per file. From the first production deployment onward, do not edit or renumber applied migrations or reuse their numbers; add another migration for later changes. Automatic down migrations are unnecessary for this project.
- Use a small SQLite-specific runner over `database/sql`, with **`PRAGMA user_version`** tracking the last applied migration number. A separate migration framework is not needed initially.
- Apply pending files in numeric order. Run each file and its version update in the **same transaction**, rolling both back on failure. Migration files must not contain their own `BEGIN`/`COMMIT`; keep configuration and maintenance operations that cannot run transactionally outside this sequence.

Run **`server migrate`** to initialize the database if needed and apply embedded migrations without starting HTTP. It uses `DATABASE_PATH`; the parent directory must already exist. The command has a one-minute deadline.

In development, run on the host:

```sh
docker compose stop app worker &&
docker compose exec dev go run ./cmd/server migrate &&
docker compose up -d app worker
```

For deployment, stop both Go processes, take a backup, run migrations once from the new release, then start the processes. Brief downtime is acceptable; do not have the web server and worker independently migrate on ordinary startup.

Normal startup requires a migration version matching the executable's embedded migrations before starting HTTP, rejecting both pending migrations and a database newer than the executable. Keep this check separate from connection opening so the migration command can open an older database. An application-image rollback does not undo migrations: restore a compatible backup if needed. Keep migration error reporting clear and leave a failed step unapplied.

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
