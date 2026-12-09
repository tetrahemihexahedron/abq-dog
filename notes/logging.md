# Logging

## Current implementation

- Go uses `log/slog` JSON output to stderr, with an INFO minimum level and `service: "server"`. Startup and server failures are logged; `http.Server.ErrorLog` uses the same output but has no request context.
- Caddy owns the public request ID: it replaces client-supplied IDs, records `request_id` in its native JSON access logs, forwards the ID to Go, and sets the response header. Go also returns the ID for direct development requests; Caddy removes that upstream response copy to avoid duplication.
- Go's middleware attaches `request_id`, `method`, and `path` to a request-scoped logger. A missing, invalid, or ambiguous ID gets a fresh UUID. Application request failures use this logger; routine access logging belongs to Caddy.
- `/healthz` remains quiet in both services. Compose probes Go directly. Go tests cover request metadata, fallback IDs, logger isolation, and healthcheck behavior, but not correlation through Caddy.

See `cmd/server/`, `caddy/Caddyfile`, and `caddy/Caddyfile.prod` for implementation and tests.

## Request correlation: remaining work and options

### End-to-end correlation test

Add a test through a real Caddy instance and Go handler that emits a controlled request-scoped event. Check that:

- The public response contains exactly one `X-Request-ID`, matching `request_id` in both Caddy's access record and the Go event.
- A client-supplied valid UUID is replaced, not used as the authoritative ID.
- Separate requests receive distinct IDs and do not share logging context.

This should exercise the proxy configuration, not just Go's middleware. Use a test event rather than introducing a permanent Go access log. Static/media requests and failures before Go receives a request need not have corresponding Go events.

Caddy uses native `ts` (Unix seconds) and `duration` (seconds); Go uses `time` (RFC 3339) and any future `duration_ms` in milliseconds. Use `request_id` as the correlation key. It is a diagnostic label, not authentication or a distributed trace.

### Optional required-proxy-ID policy

The current fallback policy is acceptable for this site's scope. An optional stricter policy could detect a broken forwarding configuration instead of silently generating an ID that cannot be joined to Caddy's logs.

- Add a server setting such as `REQUIRE_PROXY_REQUEST_ID`, defaulting to false. Set it through the app's runtime environment in Compose when strict behavior is wanted, rather than inferring it from a general production mode.
- Parse it once in `main`, reject invalid configuration at startup, and pass the boolean explicitly into handler construction and middleware. No configuration package is needed for a single setting.
- When enabled, application requests with missing, invalid, or multiple ID values should produce a clear error log and HTTP 500, not a process exit or a replacement ID. With the setting disabled, retain today's fallback behavior.
- Keep direct healthchecks independent of this requirement. Returning the chosen ID in Go's response is a separate behavior and can remain enabled in either mode.
- Test both policies and the healthcheck exception. Keep Go's production port private: requiring a well-formed ID does not prove the caller is Caddy, and cannot detect forwarding a different but valid UUID.

## Application events and error handling

Use the request-scoped logger for handler events; passing a context to `slog` does not automatically select that logger or extract its fields:

```go
requestLogger(r.Context()).ErrorContext(r.Context(), "save submission failed",
    "operation", "save_submission",
    "error", err,
)
```

Log failures once where they are handled. Lower layers should wrap and return errors rather than log the same failure again. Keep messages stable and put variable details in fields. Continue using `slog` directly, without a custom logger interface.

| Level | Intended use |
| --- | --- |
| DEBUG | Diagnostic details useful during development or investigation. |
| INFO | Lifecycle and significant normal application events. |
| WARN | Unexpected but recoverable conditions worth attention. |
| ERROR | Failed operations requiring investigation, not ordinary validation failures. |

### Request-aware panic recovery

Add recovery middleware inside the request-logger middleware so it can log the same request ID, sanitized panic details, and a stack from `runtime/debug.Stack`. The existing HTTP error-log bridge does not supply that context. Recovery cannot replace an already committed response; avoid duplicate panic reports from application recovery and `net/http`.

For the minimal implementation, use a deferred function that calls `recover`. Pass an existing `http.ErrAbortHandler` through without logging. For other panics, log once with the request logger and `stack: string(debug.Stack())`, then panic with `http.ErrAbortHandler`. This lets `net/http` abort the response without a second panic report. Leave response tracking and custom 500 handling for later.

If a checked request-logger lookup replaces the current fail-fast assertion, treat a missing logger as a handler-wiring error rather than silently substituting another logger.

## Further extensions

### Level configuration

Allow a startup minimum-level setting, for example `LOG_LEVEL`, defaulting to INFO. INFO permits INFO, WARN, and ERROR; selecting DEBUG also enables diagnostic events without changing their severity. Keep the same JSON format in development and production. Test the default and explicitly enabled DEBUG behavior when configuration is added.

### Additional event fields

Add fields only when useful. Use mostly flat, snake_case names with stable types; omit inapplicable fields and avoid duplicate keys, including `slog`'s built-in names.

| Field | JSON type | Intended meaning |
| --- | --- | --- |
| `release` | string | Deployed Git revision or other release identifier, supplied by build or runtime metadata. |
| `source` | object | Enable with `AddSource` if useful: logging call's function, file, and line, not the error's origin or a stack trace. |
| `operation` | string | Stable application action, such as `save_submission` or `prepare_image`. |
| `status` | number | HTTP status, when known at the response-handling boundary. |
| `duration_ms` | number | Explicitly converted elapsed milliseconds, not an unconverted `time.Duration`. |
| `job_id` | string | Background job identifier. |
| `origin_request_id` | string | Optional originating submission's request ID on later job events. |
| `stack` | string | Stack trace for a recovered panic, not a routine error. |

For a future worker, use `service: "worker"` and job-scoped fields. Retain `origin_request_id` with the job if useful, but do not reuse a completed request's context as the worker's execution context.

## Privacy and retention

- Do not log request bodies, credentials, cookies, arbitrary headers, or raw query strings. Check error text and external-service responses for secrets and personal information too.
- The current Go `path` excludes the query string, but not private path components. Before adding URLs containing edit/preview tokens or personal information, omit the path or log a route-shaped value such as `/submissions/{edit_token}/edit` rather than the actual token.
- Keep DEBUG logging disabled in production. Local DEBUG logging may include additional request details when using synthetic/test data. Do not log real credentials or session cookies at any level; apply production privacy rules when debugging real visitor data.

### Production Caddy policy

`caddy/Caddyfile.prod` defines production logging.

- Retain full client IP addresses for troubleshooting and traffic/abuse analysis. Note that request counts and IP addresses are not reliable unique-visitor counts.
- Strip query strings from request URIs and referrers before logging; omit referrer fragments too. This affects logs only, not requests forwarded to Go. If logging particular query parameters becomes useful, explicitly allowlist those rather than retaining arbitrary query strings.
- Omit request/response header objects and authenticated user IDs. Preserve only user-agent and sanitized referrer values as separate fields, excluding cookies, credentials, and arbitrary headers. Apply the same JSON privacy filters to Caddy's operational logger so proxy errors do not bypass request filtering.
- Write JSON access logs to `/var/log/caddy/access.log`. Caddy handles log rotation, configured in `caddy/Caddyfile.prod`.
- `compose.prod.yaml` persists `/var/log/caddy` in a private host directory owned by the shared production UID/GID `10001:10001`. Operational logs remain on stderr and use Docker's bounded `local` logging driver; access-file rotation remains Caddy's responsibility.
- Run `just access-logs` from the checkout to tail Caddy's access logs, filtering out some noisy probing junk requests. Ctrl-C stops following.

## References

- [Go `log/slog`](https://pkg.go.dev/log/slog)
- [Caddy access logging and filtering](https://caddyserver.com/docs/caddyfile/directives/log)
- [Caddy `log_append`](https://caddyserver.com/docs/caddyfile/directives/log_append)
