# Infrastructure

The container definitions live in [`Dockerfile`](../Dockerfile), [`compose.yaml`](../compose.yaml), and [`compose.prod.yaml`](../compose.prod.yaml); host-side commands live in [`justfile`](../justfile).

## Development containers

`dev` is the workspace for Pi, shells, and code checks. Go runs separately under Air in `app`, with Caddy providing the frontend. The development `worker` is still an idle placeholder. Run Docker, Compose, and Just on the host; do not start a second Go server in `dev`.

### Git worktrees

To develop in parallel Git worktrees, use a shared parent directory containing the main checkout and its worktrees, for example:

```text
abq-dog-workspace/
  abq-dog/
  abq-dog-experimental/
```

In each checkout, copy `.env.example` to `.env` for local settings.

Set `DEV_WORKSPACE_ROOT` to that parent's absolute physical host path. Compose mounts it at that same path inside `dev`, `app`, and `worker`, so Git's worktree pointers resolve and Go can retain VCS stamping, which Air needs for automatic code rebuilding. Use a dedicated parent directory: each development container can access everything beneath it.

Each running checkout needs a unique Compose project name and host port:

```dotenv
DEV_WORKSPACE_ROOT=/absolute/path/to/abq-dog-workspace
COMPOSE_PROJECT_NAME=abq-dog-experimental
DEV_HTTP_PORT=8889
```

If `COMPOSE_PROJECT_NAME` is unset, Compose uses the checkout directory's name. Networks and Go cache volumes are project-scoped; `data/` stays checkout-local.

Pi state lives outside the checkout, by default shared under `$HOME/pi-data/abq-dog`; set a different `PI_DATA_DIR` in the checkout if separate state is wanted.

Prepare the directory before first use:

```sh
mkdir -p "${PI_DATA_DIR:-$HOME/pi-data/abq-dog}"
```

Run `just` and development Compose commands from the active checkout's directory. Compose uses the host's `PWD` as the container working directory and preserves the checkout's absolute host path.

Run `just up` in each checkout to start its stack. Use `docker compose exec dev git worktree list` to check Git access, and `just status` or `just test` to inspect or test the stack. Git commands inside `dev` operate on that checkout while sharing the repository's history and refs.

Use `just --list` for the available host workflows.

The frontend is at `http://localhost:${DEV_HTTP_PORT}` on the host. Inside each stack, the frontend can be reached from `dev` at `http://caddy`. Go is accessible from `dev` at `http://app:8081/`. Playwright CLI is available in `dev` for headless browser inspection.

Air rebuilds Go after relevant edits; a build failure stops the old server but leaves Air watching for corrections. Browser refresh is manual. Caddy can continue serving static assets while Go is unavailable; missing assets return 404 rather than falling through to Go.

To create a new worktree on the host:

```sh
# From the main checkout.
git worktree add -b about ../abq-dog-about
cd ../abq-dog-about
cp .env.example .env
```

## Production containers

Production uses `compose.prod.yaml` alone, not as an override of the development configuration. The initial deployment needs only Go and Caddy. Code, templates, and fixed assets come from images; writable runtime state stays outside them.

The Go server mounts the host's `PROD_DATA_DIR` at `/app/data` read-write, with `DATA_DIR=/app/data`, while its root filesystem remains read-only. The SQLite database and its sidecars live in `/app/data/database/`; private upload staging uses `/app/data/tmp/`. Caddy does not receive this mount.

Caddy's `/data` and `/config` named volumes survive container replacement, preserving certificates and other state across releases. Keep the Compose project name `abq-dog-prod` stable, because it determines the volume names. Do not remove volumes during deployment or rollback, for example with `just prod down --volumes`. Persistence does not protect against loss of the host.

Keep packaged assets root-owned and grant read/traverse access during the image build, rather than assigning ownership to Caddy.

### Droplet setup

The initial DO droplet is a basic droplet with 1vCPU, 1GB RAM, 25 GB SSD, and 1000 GB Transfer running Ubuntu 26.04 LTS x64, with Docker engine (Docker version 29.10.1, Docker Compose version v5.8.1) and Just installed. Resources will be scaled up as needed, with at least **2 GB RAM** when the submission form is deployed. The DNS records and firewall have been configured to serve albuquerque.dog.

A user with sudo rights and membership in the `docker` group will deploy, using Just recipes to pull and run the released images.

Create an SSH key on the droplet and add it to the abq-dog repo on GitHub as a read-only deploy key. Then use Git's sparse checkout to retrieve only the files needed to deploy:

```sh
git clone \
  --filter=blob:none \
  --no-checkout \
  --branch main \
  git@github.com:tetrahemihexahedron/abq-dog.git \
  "$HOME/abq-dog"

cd "$HOME/abq-dog"

git sparse-checkout set --no-cone \
  '/compose.prod.yaml' '/justfile' '/.env.example' '/.gitignore'

git checkout main
```

For private GHCR images, authenticate as the deployment user with a GitHub personal access token (classic) with `read:packages` and access to both packages. Temporarily export `GITHUB_USERNAME` and `GITHUB_TOKEN`, then run `just ghcr-login`; Docker retains the login for subsequent pulls. The SSH deploy key does not authenticate GHCR, and `just deploy` does not perform a login.

Copy [`.env.example`](../.env.example) to the Git-ignored `.env.prod` beside `justfile` for production settings. Host paths should remain absolute and independent of release directories.

The non-login host account `abqdog`, UID/GID `10001:10001`, owns the host bind-mounted runtime directories and is separate from the deployment user. Set `PROD_DATA_DIR` and `PROD_LOG_DIR` in `.env.prod`; these host directories must already exist because Compose will not create them. Docker manages Caddy's named volumes separately. To create the account and directories using the `.env.example` paths, assuming the name and UID/GID are unused:

```sh
sudo groupadd --gid 10001 abqdog

sudo useradd \
  --uid 10001 \
  --gid abqdog \
  --no-create-home \
  --home-dir /nonexistent \
  --shell /usr/sbin/nologin \
  abqdog

sudo install -d -o root -g abqdog -m 0750 /var/log/abq-dog

sudo install -d -o abqdog -g abqdog -m 0700 /var/log/abq-dog/caddy

sudo install -d -o root -g abqdog -m 0750 /srv/abq-dog

sudo install -d -o abqdog -g abqdog -m 0700 /srv/abq-dog/data

sudo install -d -o abqdog -g abqdog -m 0700 /srv/abq-dog/data/database

sudo install -d -o abqdog -g abqdog -m 0700 /srv/abq-dog/data/tmp
```

### Releases

Build production images on the development Docker host and push them to GHCR; the droplet only pulls them. Production targets `linux/amd64`, using Buildx emulation on the current ARM64 development machine.

Publish from a clean checkout, at most once per source commit. Both images receive the same date-based tag (`YYYY-MM-DD.N`) and Git-based tag (`git-<12-character-commit>`). These are aliases for the same build, not separate builds. Treat published tags as immutable; deployment and rollback select a shared tag for all components.

On first use of the build host, copy `.env.example` to `.env`. Keep `RELEASE_TAG` there rather than exporting it, because host environment variables take precedence. GHCR authentication uses the exported host `GITHUB_USERNAME` and `GITHUB_TOKEN`; publishing requires a GitHub personal access token (classic) with `write:packages`.

Before publishing, run `just test` and `just lint` on the development host; the release recipes do not run these checks. Commit the release's source changes. The clean-checkout check also includes untracked files.

Then, on the build host:

```sh
just set-next-release-tag
just build-release  # Optional build-only check.
just push-release   # Authenticates, builds using the cache, and pushes both images.
```

Select the tag in a separate Just invocation because `.env` is loaded at startup. Retry failed builds or pushes without advancing it again. Tag sequencing is local to `.env`; the recipes do not check GHCR for existing releases or prevent overwrites.

### Deploying

On the droplet, update the deployment definitions:

```sh
cd "$HOME/abq-dog"
git pull --ff-only
```

Set `RELEASE_TAG` in `.env.prod` to a tag successfully published for both images: either `YYYY-MM-DD.N` or `git-<12-character-commit>`. Pulling Git updates the deployment definitions, not the selected image release; keep those definitions compatible with the chosen release. Record the current working tag before replacing it.

Before the first database-enabled deployment, provision the data directory above and initialize the database using the selected release's image:

```sh
just prod pull &&
just prod stop app &&
just prod run --rm --no-deps --pull never app migrate &&
just deploy
```

For subsequent releases with no pending migrations:

```sh
just deploy
```

This pulls both images, then starts production Compose alone and waits up to 120 seconds for healthy services. It does not build images, run migrations, or automatically roll back on failure; a failed healthcheck wait can leave some containers already updated. Existing databases need a stopped-app backup before migrations; follow the [database migration procedure](database.md#migrations-storage-naming-and-execution) before deploying schema changes.

Inspect the running images, health, and operational logs with:

```sh
just prod images
just prod ps --all
just prod logs --tail 100
```

### Rolling back

Set `RELEASE_TAG` in `.env.prod` to the previous known-good shared image tag, run `just deploy`, and repeat the public checks. If deployment definitions have changed incompatibly, restore the corresponding `compose.prod.yaml` and `justfile` from that release's source commit as well. No image rebuild or volume removal is needed.

## Logs and healthchecks

Operational logs go to stderr with bounded Docker retention; Caddy rotates access logs in the persistent host directory. Docker's operational logs disappear when a container is removed. See [logging.md](logging.md) for privacy, request correlation, and application-logging work.

Compose probes Go's HTTP responsiveness and Caddy's admin API independently. These checks do not verify the public site's DNS/TLS or page content, send alerts, or automatically restart unhealthy-but-running containers.

## Remaining work and future adjustments

- **Release process**: add a check for published tags before pushing to guard against accidental overwrites.
- **Application storage:** mount the same `PROD_DATA_DIR` in the worker when it exists. When published runtime media is implemented, mount only its `media/` subdirectory read-only at `/media` in Caddy; keep private uploads and intermediate files outside it. Set ownership and readable media permissions, and establish coordinated database/file backups and restoration before accepting uploads.
- **Worker and native dependencies:** add a production worker target and service when its executable exists, rather than deploying the placeholder. SQLite and image-processing packages may require CGO and shared libraries in the AMD64 build and runtime images. Keep shared versions aligned across environments and heavier processing dependencies confined to the worker when possible.
- **Server limits:** revisit request read/write limits and shutdown budgets when adding uploads or longer requests. Go's write deadline also includes reading the request body. Keep Go's idle timeout longer than Caddy's upstream keepalive timeout, and Docker's stop grace period longer than Go's shutdown timeout. The current limits are in `cmd/server/app.go` and `cmd/server/main.go`.
- **Monitoring and recovery:** define off-host backups and restoration for persistent state. The consequences of the site being unavailable are minor to non-existent, so manual monitoring is sufficient for initial deployments. Eventually, add external uptime/TLS-expiry checks, host CPU, memory, and free-disk alerts, and worker backlog/failure alerts.
