# syntax=docker/dockerfile:1

arg GO_VERSION=1.27.4
arg NODE_VERSION=26.13.0

# Use the same Debian release for Node and the development image.
from node:${NODE_VERSION}-trixie-slim as node
from golang:${GO_VERSION}-trixie as dev

# Compilers and SQLite headers support Go packages that use CGO.
# libvips headers support Go bindings.
# libvips-tools provides vipsthumbnail; libheif-plugin-aomenc is needed for
# AVIF output because --no-install-recommends skips libheif's recommended
# encoder plugins.
run apt-get update \
    && apt-get install -y --no-install-recommends \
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

arg PI_VERSION=1.5.0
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
        /workspaces/abq-dog \
    && chown -R dev:dev /home/dev /workspaces/abq-dog

# Pi uses $HOME/.pi/agent by default; no directory override is needed.
env HOME=/home/dev \
    GOPATH=/home/dev/go \
    GOCACHE=/home/dev/.cache/go-build \
    PATH="/home/dev/go/bin:${PATH}" \
    EDITOR=vi

workdir /workspaces/abq-dog
user dev

# Reap child processes and forward signals when running tools in the container.
entrypoint ["/usr/bin/tini", "--"]
cmd ["bash"]
