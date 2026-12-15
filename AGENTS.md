# AGENTS.md

This repository contains code for a website featuring dogs in Albuquerque, New Mexico. Currently, the site serves a single static page, meant to be temporary, announcing that the site is 'coming soon'. See [site.md](site.md) for a description of the planned website.

## Goals

Continue with the development of the planned site's code, using the specs in the notes directory as guides.

## Development environment

Pi runs as the non-root `dev` user inside the Compose `dev` container, not on the Docker host. The checkout retains its absolute host path inside the container, and Compose sets it as the working directory. There is no sudo access.

The development image provides:

- Go, `govulncheck`, `staticcheck`, Node.js/npm, Python 3, and a C/C++ toolchain for CGO.
- Bash, Git, SSH, curl, ripgrep, jq, and iproute2 (`ip`, `ss`).
- SQLite CLI and headers.
- libvips tools and headers and ExifTool.
- `playwright-cli` with headless Chromium for browser inspection.
- Air for server reloads.

If, in the process of development, a useful tool is identified, stop and ask for it to be installed.

If software is used both in production and in development, the same version should be used in both environments.

Run code checks directly in `dev`. The web server runs separately in `app`, where Air rebuilds and restarts it after relevant edits; do not start a second server in `dev`. Use `http://caddy` for frontend inspection and `http://app:8081/` to check Go directly. Browser refresh is manual.

The developer runs `just`, Docker, and Docker Compose on the host. When host actions such as image builds or container restarts are needed, give the developer the commands to run rather than attempting them inside `dev`.

## Coding standards and conventions

The developer wants to work in small, incremental steps and to read and understand the code.

Plan types, interfaces, data contracts, and function signatures carefully, aiming for consistent, intuitive code that is easy to read, maintain, and extend.

Look for structural improvements as the codebase grows. Before adding features or changing behavior, consider refactoring the existing code to improve readability or maintainability. When introducing a new pattern, consider its future use. Prioritize design and making small well-structured modifications, not simply minimizing the number of changed lines or files. Avoid throwaway shortcuts.

### Docker

When installing software in an image, prefer the latest stable release.

Pin the versions of software with build arguments or use Debian stable packages.

Use lowercase Dockerfile instructions.

### Go

Use "-ing" verbs for operation context in returned error messages, for example `loading configuration: %w`. When logging an error, state what failed, like "Go server failed".

Keep tests alongside the code they exercise.

Full test coverage is **not** a goal. Do not test internal implementation details or unlikely edge cases, and strive to make the tests robust to superficial changes. Temporary placeholder code does not need tests.

Include `go test -race ./...` in regular Go checks.

## Repository as Source of Truth

Rather than relying on chat history, read the relevant notes before starting work and record important conclusions, decisions and findings that aren't evident from the code there.

Keep documentation concise and update existing documents when practical instead of creating unnecessary files.

Not everything needs to be recorded: Only record rejected choices or directions if the rejection is unexpected, and don't document code behavior that is clear from reading the code. Don't record temporary state.

When making requested edits to a document, don't add unnecessary instructions merely to be more explicit.
