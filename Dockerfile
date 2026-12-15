# syntax=docker/dockerfile:1

arg DEBIAN_RELEASE=trixie
arg GO_VERSION=1.27.5
arg NODE_VERSION=26.13.0
arg CADDY_VERSION=2.11.9

# Share Go and Debian versions without inheriting the development toolbox.
from golang:${GO_VERSION}-${DEBIAN_RELEASE} as go-base
from node:${NODE_VERSION}-${DEBIAN_RELEASE}-slim as node
from go-base as dev

# Compilers and SQLite headers support Go packages that use CGO.
# libvips headers support Go bindings.
# libvips-tools provides vipsthumbnail; libheif-plugin-aomenc is needed for
# AVIF output because --no-install-recommends skips libheif's recommended
# encoder plugins.
run apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        curl \
        file \
        git \
        iproute2 \
        jq \
        less \
        libheif-plugin-aomenc \
        libimage-exiftool-perl \
        libsqlite3-dev \
        libvips-dev \
        libvips-tools \
        openssh-client \
        pkg-config \
        procps \
        python3 \
        ripgrep \
        sqlite3 \
        tini \
        unzip \
        vim-tiny \
    && rm -rf /var/lib/apt/lists/*

arg GOVULNCHECK_VERSION=v1.10.0
arg STATICCHECK_VERSION=v0.8.2
arg AIR_VERSION=v1.67.4
run GOBIN=/usr/local/bin go install "golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION}" \
    && GOBIN=/usr/local/bin go install "honnef.co/go/tools/cmd/staticcheck@${STATICCHECK_VERSION}" \
    && GOBIN=/usr/local/bin go install "github.com/air-verse/air@${AIR_VERSION}" \
    && go clean -cache -modcache

copy --from=node /usr/local/bin/node /usr/local/bin/node
copy --from=node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm

arg PI_VERSION=1.7.0
arg PLAYWRIGHT_CLI_VERSION=0.1.23
run ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
    && npm install --global --ignore-scripts --no-audit --no-fund \
        "@earendil-works/pi-coding-agent@${PI_VERSION}" \
        "@playwright/cli@${PLAYWRIGHT_CLI_VERSION}" \
    && npm cache clean --force

# Share the browser with dev rather than installing it in root's home.
# Select Playwright's Chromium instead of the CLI's default system Chrome.
env PLAYWRIGHT_BROWSERS_PATH=/opt/playwright \
    PLAYWRIGHT_MCP_BROWSER=chromium
run DEBIAN_FRONTEND=noninteractive NO_UPDATE_NOTIFIER=1 \
        playwright-cli install-browser chromium --with-deps \
    && chmod -R a+rX "${PLAYWRIGHT_BROWSERS_PATH}" \
    && rm -rf /var/lib/apt/lists/*

# Override to match host ownership if needed.
arg DEV_UID=1001
arg DEV_GID=1001
run groupadd --gid "${DEV_GID}" dev \
    && useradd --uid "${DEV_UID}" --gid dev --create-home --shell /bin/bash dev \
    && mkdir -p \
        /home/dev/go/pkg/mod \
        /home/dev/.cache/go-build \
        /home/dev/.pi/agent \
    && chown -R dev:dev /home/dev

# Pi uses $HOME/.pi/agent by default; no directory override is needed.
env HOME=/home/dev \
    GOPATH=/home/dev/go \
    GOCACHE=/home/dev/.cache/go-build \
    PATH="/home/dev/go/bin:${PATH}" \
    EDITOR=vi

# Compose sets the working directory to the active checkout's absolute host path.
workdir /home/dev
user dev

# Reap child processes and forward signals when running tools in the container.
entrypoint ["/usr/bin/tini", "--"]
cmd ["bash"]

# Set --platform when building; AMD64 builds use emulation on our ARM64 host.
from go-base as server-build
workdir /src

copy go.* ./
run --mount=type=cache,target=/go/pkg/mod \
    go mod download

copy cmd/server/ ./cmd/server/
copy internal/ ./internal/
run --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/server ./cmd/server

# Shared Go runtime: Debian libraries, TLS trust, and a fixed non-root identity.
from debian:${DEBIAN_RELEASE}-slim as runtime
run apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 app \
    && useradd --uid 10001 --gid app --no-create-home \
        --home-dir /nonexistent --shell /usr/sbin/nologin app

workdir /app
user app:app

from runtime as server
# Install curl for the HTTP healthcheck probe.
user root
run apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/*
user app:app

copy --from=server-build /out/server /usr/local/bin/server
copy templates/ ./templates/
expose 8081
entrypoint ["/usr/local/bin/server"]

# Keep release assets separate from Go and from published runtime media.
from caddy:${CADDY_VERSION}-alpine as caddy
# Compose permits low ports via a namespaced sysctl, without binary capabilities.
run addgroup -S -g 10001 caddy \
    && adduser -S -D -H -u 10001 -G caddy \
        -h /nonexistent -s /sbin/nologin caddy \
    && mkdir -p /data/caddy /config/caddy /var/log/caddy \
    && chown -R caddy:caddy /data /config /var/log/caddy \
    && chmod 0700 /data /data/caddy /config /config/caddy /var/log/caddy \
    && setcap -r /usr/bin/caddy

copy public/ /srv/
# Keep assets root-owned while allowing non-root Caddy to read them.
run chmod -R a+rX /srv
copy caddy/Caddyfile.prod /etc/caddy/Caddyfile
user caddy:caddy
