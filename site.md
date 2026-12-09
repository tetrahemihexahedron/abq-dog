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
  balloon/            # Image-generation API integration
  imageprep/          # Site-specific preparation and metadata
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
  generated/          # Model outputs and intermediate image processing
  media/              # Browser-ready images intended for publication
    balloons/
    dogs/
```

(Package names may change.)

## Runtime structure

There will be three containers:

- **Caddy:** serves fixed assets and published media, and proxies application requests to Go.
- **Web server:** accepts submissions, saves original photos, records jobs, and serves pages using published assets.
- **Worker:** calls the generation API, saves model output, prepares images, measures metadata, and publishes completed assets.

Web and worker containers share the database and required files through persistent local storage on the droplet.

Generation and preparation run in the worker rather than during the original HTTP request.

## Jobs and persistence

Jobs will be recorded in a durable SQLite table.

Generation and preparation will be separate stages. Successful model output should be retained so preparation retries can reuse it without another generation call. Make job claiming and recovery safe across worker restarts.

Keep runtime data outside the source/static-asset tree:

- `data/site.sqlite`: application metadata and jobs.
- `data/uploads/`: private original submissions.
- `data/generated/`: private model outputs and working files.
- `data/media/`: files deliberately published under `/media/`.

SQLite stores image metadata; image bytes remain in files. Mount only `public/` and `data/media/` into Caddy, read-only. Persistent data must survive container replacement and be backed up together.
