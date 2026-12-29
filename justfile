# Load local development and release settings without overriding the host environment.
set dotenv-load

# List the available host-side commands.
default:
    @just --list

# Build the development images as needed and start all services.
[group('dev')]
up:
    mkdir -p data/media
    mkdir -p -m 0700 data/database data/tmp
    docker compose up --build -d

# Stop and remove the containers, leaving bind-mounted files intact.
[group('dev')]
down:
    docker compose down

# Show running and stopped containers.
[group('dev')]
status:
    docker compose ps --all

# Follow logs from all services (Ctrl-C stops following).
[group('dev')]
logs:
    docker compose logs --follow

# Follow Go server startup, requests, and build errors.
[group('dev')]
app-logs:
    docker compose logs --follow app

# Restart Air (for configuration changes or recovery) without interrupting dev or worker.
[group('dev')]
restart-app:
    docker compose restart app

# Initialize and migrate the development database, restarting app and worker only on success.
[group('dev')]
migrate:
    docker compose stop app worker
    docker compose exec dev go run ./cmd/server migrate
    docker compose up -d app worker

# Open Bash in the running development container.
[group('dev')]
shell:
    docker compose exec dev bash

# Start Pi in the running development container.
[group('dev')]
pi:
    docker compose exec dev pi

# Run Go tests with the race detector in the development container.
[group('dev')]
test:
    docker compose exec dev go test -race ./...

# Run Go vet, Staticcheck, and govulncheck in the development container.
[group('dev')]
lint:
    docker compose exec dev go vet ./...
    docker compose exec dev staticcheck ./...
    docker compose exec dev govulncheck ./...

# Load changes to caddy/Caddyfile without restarting Caddy.
[group('dev')]
reload-caddy:
    docker compose exec caddy caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile

# Check Chromium in a separate session; keep outputs outside the source tree.
[group('dev')]
browser-check:
    docker compose exec --workdir /tmp dev bash -c 'trap "playwright-cli -s=browser-check close" EXIT; playwright-cli -s=browser-check open about:blank && playwright-cli -s=browser-check screenshot --filename=/tmp/browser-check.png'

# Advance the date-based release tag in .env using the host's local date.
[group('prod')]
set-next-release-tag:
    #!/usr/bin/env bash
    set -euo pipefail
    if [[ ! -f .env ]]; then
        echo 'Copy .env.example to .env before setting a release tag.' >&2
        exit 1
    fi
    today="$(date +%Y-%m-%d)"
    next_tag="$today.1"
    current_tag="${RELEASE_TAG:-}"
    if [[ -n "$current_tag" ]]; then
        if [[ ! "$current_tag" =~ ^([0-9]{4}-[0-9]{2}-[0-9]{2})\.([1-9][0-9]*)$ ]]; then
            echo 'RELEASE_TAG must be empty or a date-based release tag: YYYY-MM-DD.N.' >&2
            exit 1
        fi
        tag_date="${BASH_REMATCH[1]}"
        suffix="${BASH_REMATCH[2]}"
        if [[ "$tag_date" > "$today" ]]; then
            echo 'RELEASE_TAG is dated in the future; check the tag and host clock.' >&2
            exit 1
        elif [[ "$tag_date" == "$today" ]]; then
            next_tag="$today.$((suffix + 1))"
        fi
    fi
    temporary="$(mktemp .env.XXXXXX)"
    trap 'rm -f "$temporary"' EXIT
    awk -v tag="$next_tag" '
        /^[[:space:]]*(export[[:space:]]+)?RELEASE_TAG[[:space:]]*=/ {
            print "RELEASE_TAG=" tag
            found = 1
            next
        }
        { print }
        END { if (!found) print "RELEASE_TAG=" tag }
    ' .env > "$temporary"
    mv "$temporary" .env
    printf 'RELEASE_TAG=%s\n' "$next_tag"

# Log in to GHCR using the GitHub credentials exported on the host.
[group('prod')]
ghcr-login:
    #!/usr/bin/env bash
    set -euo pipefail
    : "${GITHUB_USERNAME:?Export GITHUB_USERNAME on the host}"
    : "${GITHUB_TOKEN:?Export GITHUB_TOKEN on the host}"
    printf '%s' "$GITHUB_TOKEN" | docker login ghcr.io --username "$GITHUB_USERNAME" --password-stdin

# Build both production images locally, each with date-based and Git-based tags.
[group('prod')]
build-release:
    #!/usr/bin/env bash
    set -euo pipefail
    : "${RELEASE_TAG:?Set RELEASE_TAG in .env or the host environment}"
    if [[ ! "$RELEASE_TAG" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}\.[1-9][0-9]*$ ]]; then
        echo 'RELEASE_TAG must be a date-based release tag: YYYY-MM-DD.N (N starts at 1).' >&2
        exit 1
    fi
    if [[ -n "$(git status --porcelain)" ]]; then
        echo 'Commit or remove uncommitted changes before building a release.' >&2
        exit 1
    fi
    git_tag="git-$(git rev-parse --short=12 HEAD)"
    for target in server caddy; do
        image="ghcr.io/tetrahemihexahedron/abq-dog-$target"
        docker buildx build --platform linux/amd64 --target "$target" \
            --tag "$image:$RELEASE_TAG" --tag "$image:$git_tag" --load .
    done

# Authenticate, build using the cache, and push both tags for each production image.
[group('prod')]
push-release: ghcr-login build-release
    #!/usr/bin/env bash
    set -euo pipefail
    git_tag="git-$(git rev-parse --short=12 HEAD)"
    for target in server caddy; do
        image="ghcr.io/tetrahemihexahedron/abq-dog-$target"
        docker push "$image:$RELEASE_TAG"
        docker push "$image:$git_tag"
    done

# Run production Compose on the droplet, using settings from .env.prod.
[group('prod')]
[positional-arguments]
prod +args:
    @env -u RELEASE_TAG -u PROD_DATA_DIR -u PROD_LOG_DIR docker compose --project-name abq-dog-prod \
        --file compose.prod.yaml --env-file .env.prod "$@"

# Follow the droplet's access log, hiding 404 responses to .env probes.
[group('prod')]
access-logs:
    #!/usr/bin/env bash
    set -euo pipefail
    unset PROD_LOG_DIR
    source ./.env.prod
    : "${PROD_LOG_DIR:?Set PROD_LOG_DIR in .env.prod}"
    sudo tail -n 100 -F -- "$PROD_LOG_DIR/access.log" |
        jq -c --unbuffered '
            select(
                (
                    (.status == 404) and
                    ((.request.uri // "") | test("(^|/)\\.env([./]|$)"; "i"))
                ) | not
            )
        '

# Pull the selected release, then start it and wait for healthy services.
[group('prod')]
deploy:
    @just prod pull
    @just prod up --detach --no-build --pull never --wait --wait-timeout 120
