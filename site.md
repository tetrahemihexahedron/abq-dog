# albuquerque.dog

## Site plan

**albuquerque.dog** will feature dogs in Albuquerque, New Mexico. Visitors can submit a dog photo through an HTML form; an AI model generates an image of that dog in a hot-air balloon. The original and generated images are retained, and balloon cutouts are prepared. The landing page combines a sky-and-mountain background with a changing selection of these balloons. The site will also have a gallery page, displaying images of the dogs in a grid.

The planned stack is Go, SQLite, and plain HTML/CSS/JavaScript, served by Caddy in Docker on a DigitalOcean droplet.

## Code organization

There will be two application entry points: the HTTP server and a background worker.

Possible structure, adding packages as they become useful:

```text
cmd/
  server/             # HTTP server
  worker/             # Background job runner
internal/
  imagegen/           # Image-generation API integration
  images/             # Site-specific preparation and metadata
  jobs/               # Durable job state and coordination
  storage/            # SQLite and file storage
  scene/              # Balloon-scene layout and placement geometry
templates/            # Server-rendered HTML
  base.html
  pages/              # page templates, grouped by logical page or route
public/               # Fixed public assets: CSS, JavaScript, backgrounds
  images/             # Browser-ready site images, grouped by purpose or feature
  css/                # Shared and page- or feature-specific stylesheets
  js/
  fonts/
testdata/             # Sample inputs for automated tests
assets/               # Unprocessed source files
  images/             # Source material, grouped by purpose or feature
caddy/                # Caddy configuration files
notes/                # Specs, design documents, and implementation plans
data/                 # Local runtime data for development; not committed to Git
  abqdog.sqlite
  uploads/            # Original uploaded photos
  generated/          # Per-generation reference photos and original model outputs
  media/              # Browser-ready images intended for publication
    balloons/
    dogs/
  tmp/                # Private disposable upload/processing scratch files
```

(Package names may change.)

## Runtime structure

There will be three containers:

- **Caddy:** serves fixed assets and published media, and proxies application requests to Go.
- **Web server:** accepts submissions, saves original photos, records jobs, and serves pages using published assets.
- **Worker:** calls the generation API, saves model output, prepares images, measures metadata, and publishes completed assets.

Web and worker containers share the database and required files through persistent local storage on the droplet.

Generation and preparation run in the worker rather than during the original HTTP request.

## Balloon image generation

The application coordinates three internal packages related to generating the hot-air balloon images:

- **`imagegen`:** read a prepared reference photo, make a Gemini request, validate the response structure, decode the bounded base64 image payload, and return encoded image bytes plus API metadata. It does not establish that the returned bytes form a valid image file, transform images, or write output files or database records.
- **`images`:** inspect and validate actual image encoding under caller-supplied policies, enforce byte/dimension/decoded-pixel limits, and calculate dimensions and content hashes. Reuse this code for uploaded photos and generated images with appropriate policies for each. Explicit transformations prepare reference photos, remove backgrounds, and normalize cutouts. This package knows image formats and processing tools, not Gemini's response schema or permanent storage policy.
- **`storage`:** assign photo/balloon IDs and permanent paths, safely persist accepted images, save submission/generation records and current variant lists in SQLite, and manage retention, cleanup, and file/database reconciliation. It does not make generation calls or implement image transformations.

The caller passes bytes or local paths between stages and maps returned metadata into application records. `imagegen` and `images` do not import each other or `storage`. Application HTTP handlers and job queues sit outside all three packages.

`images` may create working files at caller-specified paths; this is distinct from choosing permanent locations or updating application records. Transformations must not overwrite inputs, silently retry, or write mandatory manifests. Neither generation nor processing persists its own database records. The caller saves generation-attempt information, prepared references, and generated originals so later failures do not cause another paid call. Local processing intermediates can be discarded; no processing history is required.

## Jobs and persistence

Jobs will be recorded in a durable SQLite table.

Generation and preparation will be separate stages. Successful model output should be retained so preparation retries can reuse it without another generation call. Make job claiming and recovery safe across worker restarts.

Each submission has a photo ID and current gallery variants. Each generation attempt has a balloon ID and current balloon variants; one photo can have multiple attempts. Variant lists belong on these records, without separate asset/variant tables or local processing-history records.

Keep runtime data outside the source/static-asset tree:

- `data/abqdog.sqlite`: application metadata and jobs.
- `data/uploads/`: private original submissions.
- `data/generated/`: private per-attempt reference photos and original model outputs.
- `data/media/`: files deliberately published under `/media/`.
- `data/tmp/`: disposable private staging and processing files.

SQLite stores image metadata; image bytes remain in files. Mount only `public/` and `data/media/` into Caddy, read-only. Persistent data must survive container replacement and be backed up together.

Publish only completed files, without replacing an existing destination even under concurrent writes; the normalization prototype used a same-filesystem hard link for this no-replace step.

See [file storage notes](notes/file_storage.md) for the proposed directory layout, temporary-file handling, and filesystem policies.
