# List the available host-side commands.
default:
    @just --list

# Build the development images as needed and start all services.
up:
    mkdir -p data/media
    docker compose up --build -d

# Stop and remove the containers, leaving bind-mounted files intact.
down:
    docker compose down

# Show running and stopped containers.
status:
    docker compose ps --all

# Follow logs from all services (Ctrl-C stops following).
logs:
    docker compose logs --follow

# Follow Go server startup, requests, and build errors.
app-logs:
    docker compose logs --follow app

# Restart Air (for configuration changes or recovery) without interrupting dev or worker.
restart-app:
    docker compose restart app

# Open Bash in the running development container.
shell:
    docker compose exec dev bash

# Start Pi in the running development container.
pi:
    docker compose exec dev pi

# Load changes to caddy/Caddyfile without restarting Caddy.
reload-caddy:
    docker compose exec caddy caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile

# Check Chromium in a separate session; keep outputs outside the source tree.
browser-check:
    docker compose exec --workdir /tmp dev bash -c 'trap "playwright-cli -s=browser-check close" EXIT; playwright-cli -s=browser-check open about:blank && playwright-cli -s=browser-check screenshot --filename=/tmp/browser-check.png'
