# Containers and deployment

The container definitions live in [`Dockerfile`](../Dockerfile), [`compose.yaml`](../compose.yaml), and [`compose.prod.yaml`](../compose.prod.yaml); host-side commands live in [`justfile`](../justfile). Development and production images, Compose configuration, and release build/push recipes are implemented. Deployment automation and the first live deployment remain.

## Development

`dev` is the workspace for Pi, shells, and code checks. Go runs separately under Air in `app`, with Caddy providing the frontend. The development `worker` is still an idle placeholder. Run Docker, Compose, and Just on the host; do not start a second Go server in `dev`.

On Linux, set `DEV_UID` and `DEV_GID` to match host ownership. Pi state lives outside the checkout, by default under `$HOME/pi-data/abq-dog`; use an absolute `PI_DATA_DIR` to override it. Prepare the bind-mounted directories before first use:

```sh
mkdir -p "${PI_DATA_DIR:-$HOME/pi-data/abq-dog}" data/media
just up
just shell
```

Use `just --list` for the available host workflows. Restarting `app` does not interrupt the workspace or its tools.

The frontend is at `http://localhost:8888` on the host and `http://caddy` from `dev`. Go is directly accessible at `http://app:8081/` from `dev`. Playwright CLI is available there for headless browser inspection.

Source and fixed assets are bind-mounted for live development. Air rebuilds Go after relevant edits; a build failure stops the old server but leaves Air watching for corrections. Browser refresh is manual. Caddy can continue serving static assets while Go is unavailable; missing assets return 404 rather than falling through to Go.

## Production and persistent state

Production uses `compose.prod.yaml` alone, not as an override of the development configuration. Its separate project name, `abq-dog-prod`, also identifies its named volumes. The initial deployment needs only Go and Caddy. Code, templates, and fixed assets come from images; writable runtime state stays outside them.

Caddy's `/data` and `/config` named volumes survive container replacement, preserving certificates and other state across releases. Replacing an image does not reinitialize existing volumes. Keep the project name stable and avoid `docker compose down -v` during deployment. Volume persistence does not protect against loss of the host.

Use [`.env.example`](../.env.example) as the template for production settings outside the checkout, for example `/etc/abq-dog/prod.env`. Host state paths should also be absolute and independent of release directories. The access-log directory must exist before starting Caddy and be private to the production identity, UID/GID `10001:10001`, matching the planned host account `abqdog`. Future application-data mounts will use the same identity.

## Releases

Build production images on the development Docker host and push them to GHCR; the droplet only pulls them. Production targets `linux/amd64`, using Buildx emulation on the current ARM64 development machine.

Publish from a clean checkout. Both images receive the same date-based tag (`YYYY-MM-DD.N`) and Git-based tag (`git-<12-character-commit>`). These are aliases for the same build, not separate builds. Treat published tags as immutable and publish at most once per commit; deployment and rollback select a shared tag for all components.

On the build host, copy `.env.example` to `.env`. Keep `RELEASE_TAG` there rather than exporting it, because host environment variables take precedence. GHCR authentication uses the exported host `GITHUB_USERNAME` and `GITHUB_TOKEN`; publishing requires a suitable PAT, normally a classic PAT with `write:packages`.

After committing the release's source changes:

```sh
just set-next-release-tag
just build-release  # Optional build-only check.
just push-release   # Authenticates, builds using the cache, and pushes both images.
```

Select the tag in a separate Just invocation because `.env` is loaded at startup. Retry failed builds or pushes without advancing it again. Tag sequencing is local to `.env`; the recipes do not check GHCR for existing releases or prevent overwrites.

## Logs and healthchecks

Operational logs go to stderr with bounded Docker retention; Caddy rotates access logs in the persistent host directory. Docker's operational logs disappear when a container is removed. See [logging.md](logging.md) for privacy, request correlation, and application-logging work.

Compose probes Go's HTTP responsiveness and Caddy's admin API independently. These checks do not establish public DNS/TLS reachability, send alerts, or automatically restart unhealthy-but-running containers.

## Remaining work and future adjustments

- **Deployment:** add host-side pull/start and rollback recipes using production Compose alone, preserving existing volumes. Verify the first deployment's DNS, HTTPS, healthchecks, and persistence. Consider checking for published tags before pushing to guard against accidental overwrites.
- **Application storage:** when persistence or runtime media is implemented, introduce `PROD_DATA_DIR`, for example `/srv/abq-dog/data`. Mount it read-write at `/app/data` in Go and eventually the worker. Mount only its published `media/` subdirectory read-only at `/media` in Caddy; keep private uploads and intermediate files outside it. Set ownership and readable media permissions, and establish coordinated database/file backups and restoration before accepting uploads.
- **Worker and native dependencies:** add a production worker target and service when its executable exists, rather than deploying the placeholder. SQLite and image-processing packages may require CGO and shared libraries in the AMD64 build and runtime images. Keep shared versions aligned across environments and heavier processing dependencies confined to the worker when possible.
- **Server limits:** revisit request read/write limits and shutdown budgets when adding uploads or longer requests. Go's write deadline also includes reading the request body. Keep Go's idle timeout longer than Caddy's upstream keepalive timeout, and Docker's stop grace period longer than Go's shutdown timeout. The current limits are in `cmd/server/app.go` and `cmd/server/main.go`.
- **Monitoring and recovery:** add external uptime/TLS-expiry checks and host CPU, memory, and free-disk alerts, then worker backlog/failure alerts when applicable. Define off-host backups and restoration for persistent state. Hosted error tracking or off-host log shipping can be added if local logs are insufficient.
