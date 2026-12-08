# Infrastructure

The container definitions live in [`Dockerfile`](../Dockerfile), [`compose.yaml`](../compose.yaml), and [`compose.prod.yaml`](../compose.prod.yaml); host-side commands live in [`justfile`](../justfile).

## Development containers

`dev` is the workspace for Pi, shells, and code checks. Go runs separately under Air in `app`, with Caddy providing the frontend. The development `worker` is still an idle placeholder. Run Docker, Compose, and Just on the host; do not start a second Go server in `dev`.

### First use

On Linux, set `DEV_UID` and `DEV_GID` to match host ownership.

Pi state lives outside the checkout, by default under `$HOME/pi-data/abq-dog`; set an absolute `PI_DATA_DIR` to override it. Prepare the directory before first use:

```sh
mkdir -p "${PI_DATA_DIR:-$HOME/pi-data/abq-dog}"
```

### Development

Use `just --list` for the available host workflows.

The frontend is at `http://localhost:8888` on the host and `http://caddy` from `dev`. Go is directly accessible at `http://app:8081/` from `dev`. Playwright CLI is available there for headless browser inspection.

Source and fixed assets are bind-mounted for live development. Air rebuilds Go after relevant edits; a build failure stops the old server but leaves Air watching for corrections. Browser refresh is manual. Caddy can continue serving static assets while Go is unavailable; missing assets return 404 rather than falling through to Go.

## Production containers

Production uses `compose.prod.yaml` alone, not as an override of the development configuration. The initial deployment needs only Go and Caddy. Code, templates, and fixed assets come from images; writable runtime state stays outside them.

Caddy's `/data` and `/config` named volumes survive container replacement, preserving certificates and other state across releases. Keep the Compose project name `abq-dog-prod` stable, because it determines the volume names. Do not remove volumes during deployment or rollback, for example with `just prod down --volumes`. Persistence does not protect against loss of the host.

Keep packaged assets root-owned and grant read/traverse access during the image build, rather than assigning ownership to Caddy.

### Droplet setup

The initial DO droplet is a basic droplet with 1vCPU, 1GB RAM, 25 GB SSD, and 1000 GB Transfer running Ubuntu 26.04 LTS x64, with Docker engine (Docker version 29.10.1, Docker Compose version v5.8.1) and Just installed. Resources will be scaled up as needed. The DNS records and firewall have been configured to serve albuquerque.dog.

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

The non-login host account `abqdog`, UID/GID `10001:10001`, owns the host bind-mounted runtime directories and is separate from the deployment user. For the initial deployment, the only such directory is Caddy's access-log directory, `/var/log/abq-dog/caddy`, which must exist before starting Caddy. Docker manages Caddy's named volumes separately. To create the account and log directory, assuming the name and UID/GID are unused:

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
```

### Releases

Build production images on the development Docker host and push them to GHCR; the droplet only pulls them. Production targets `linux/amd64`, using Buildx emulation on the current ARM64 development machine.

Publish from a clean checkout, at most once per source commit. Both images receive the same date-based tag (`YYYY-MM-DD.N`) and Git-based tag (`git-<12-character-commit>`). These are aliases for the same build, not separate builds. Treat published tags as immutable; deployment and rollback select a shared tag for all components.

On first use of the build host, copy `.env.example` to `.env`. Keep `RELEASE_TAG` there rather than exporting it, because host environment variables take precedence. GHCR authentication uses the exported host `GITHUB_USERNAME` and `GITHUB_TOKEN`; publishing requires a GitHub personal access token (classic) with `write:packages`.

Before publishing, run `just test` and `just lint` on the development host, and `govulncheck ./...` in `dev`; the release recipes do not run these checks. Commit the release's source changes. The clean-checkout check also includes untracked files.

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

```sh
just deploy
```

This pulls both images, then starts production Compose alone and waits up to 120 seconds for healthy services. It does not build images or automatically roll back on failure; a failed healthcheck wait can leave some containers already updated.

Inspect the running images, health, and operational logs with:

```sh
just prod images
just prod ps --all
just prod logs --tail 100
```

From outside the droplet, verify that `https://albuquerque.dog/` returns HTTP 200 with `COMING SOON!` and a valid certificate, and that HTTP redirects to HTTPS. Open the public page in a browser to check CSS, the font, and portrait/landscape artwork. Also check that Caddy writes its access log. On the first deployment, verify that container replacement preserves certificate state and access logs.

### Rolling back

Set `RELEASE_TAG` in `.env.prod` to the previous known-good shared image tag, run `just deploy`, and repeat the public checks. If deployment definitions have changed incompatibly, restore the corresponding `compose.prod.yaml` and `justfile` from that release's source commit as well. No image rebuild or volume removal is needed.

## Logs and healthchecks

Operational logs go to stderr with bounded Docker retention; Caddy rotates access logs in the persistent host directory. Docker's operational logs disappear when a container is removed. See [logging.md](logging.md) for privacy, request correlation, and application-logging work.

Compose probes Go's HTTP responsiveness and Caddy's admin API independently. These checks do not verify the public site's DNS/TLS or page content, send alerts, or automatically restart unhealthy-but-running containers.

## Remaining work and future adjustments

- **Release process**: add a check for published tags before pushing to guard against accidental overwrites.
- **Application storage:** when persistence or runtime media is implemented, introduce `PROD_DATA_DIR`, for example `/srv/abq-dog/data`. Mount it read-write at `/app/data` in Go and eventually the worker. Mount only its published `media/` subdirectory read-only at `/media` in Caddy; keep private uploads and intermediate files outside it. Set ownership and readable media permissions, and establish coordinated database/file backups and restoration before accepting uploads.
- **Worker and native dependencies:** add a production worker target and service when its executable exists, rather than deploying the placeholder. SQLite and image-processing packages may require CGO and shared libraries in the AMD64 build and runtime images. Keep shared versions aligned across environments and heavier processing dependencies confined to the worker when possible.
- **Server limits:** revisit request read/write limits and shutdown budgets when adding uploads or longer requests. Go's write deadline also includes reading the request body. Keep Go's idle timeout longer than Caddy's upstream keepalive timeout, and Docker's stop grace period longer than Go's shutdown timeout. The current limits are in `cmd/server/app.go` and `cmd/server/main.go`.
- **Monitoring and recovery:** define off-host backups and restoration for persistent state. The consequences of the site being unavailable are minor to non-existent, so manual monitoring is sufficient for initial deployments. Eventually, add external uptime/TLS-expiry checks, host CPU, memory, and free-disk alerts, and worker backlog/failure alerts.
