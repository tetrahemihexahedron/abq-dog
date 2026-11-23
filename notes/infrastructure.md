# infrastructure.md

## Development image

`Dockerfile` defines a Debian 13 (Trixie) development image with tools appropriate for developing the site, along with Pi and Air. The user is `dev`, a non-root user with no sudo access.

The project and Pi data are mounted into containers rather than copied into the image.

## Development Compose setup

`compose.yaml` defines four services:

- `dev` stays running for the agent, shell, and tests, with extra shared memory for Chromium. Only this service mounts Pi data.
- `app` runs Air with `.air.toml` to build and supervise `./cmd/server`. An HTTP healthcheck probes Go at `/healthz`, which returns an empty 200 response without request logging. This checks HTTP responsiveness, not dependencies.
- `worker` is an idle placeholder until a worker executable is implemented.
- `caddy` uses `caddy/Caddyfile`. Its host mounts are limited to `caddy/`, `public/`, and `data/media/`, all read-only.

`dev`, `app`, and `worker` use the same Dockerfile and bind-mount the project at `/workspaces/abq-dog`, including shared runtime files under `data/`. They share named volumes for Go's module and build caches. Restarting `app` does not interrupt `dev` or `worker`.

Pi data is mounted at `/home/dev/.pi/agent` in `dev`, from `${HOME}/pi-data/abq-dog` on the host. Export `PI_DATA_DIR` to an absolute path to use another host directory.

## Host commands

Run `just` commands on the Docker host, from the project directory. Run code checks in `dev`; Air runs the web server separately in `app`, so do not start another server in `dev`.

On Linux, export `DEV_UID` and `DEV_GID` to match host ownership for bind mounts, for example `export DEV_UID="$(id -u)" DEV_GID="$(id -g)"`. Both default to `1001`; ensure the Pi data directory is writable by the container's UID/GID.

Before starting Compose for the first time, create the Pi data and media directories:

```sh
mkdir -p "${PI_DATA_DIR:-$HOME/pi-data/abq-dog}" data/media
just up
just shell
```

`just up` builds and starts the services; `just shell` opens Bash in `dev`.

Other host commands:

- `just pi` starts Pi in `dev`.
- `just logs` follows all service logs; `just app-logs` follows Go server and Air output.
- `just restart-app` restarts Air after `.air.toml` changes or for recovery.
- `just reload-caddy` loads Caddyfile changes without restarting Caddy.
- `just browser-check` verifies that Chromium launches and captures a screenshot.
- `just down` stops and removes the containers; project files, Pi data, and Go cache volumes remain.

## Requests and frontend inspection

Caddy publishes plain HTTP only at `http://localhost:8888` on the host. From `dev`, use `http://caddy` for the frontend and `curl --fail http://app:8081/` to check Go directly.

Caddy waits for `app` to become healthy at startup. Once running, it continues serving `/static/*` and `/media/*` if `app` stops, while application requests return 502. Missing static or media files return a Caddy 404 rather than falling through to Go.

Static file changes appear immediately through the bind mounts. Air rebuilds and restarts Go after relevant edits; a build failure stops the old server but leaves Air watching, so fixing and saving the code allows automatic recovery. Browser refresh is manual.

Playwright CLI uses headless Chromium to inspect pages, interact with elements, and take screenshots; no display server or separately configured MCP server is needed. Open `http://caddy` from `dev` for frontend work. `playwright-cli --help` lists the inspection commands.
