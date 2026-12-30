# Image file storage

File locations, retention, temporary work, and safe filesystem operations. See [images.md](images.md) for validation and processing, [database.md](database.md#application-records) for stored records, and [site.md](../site.md#code-organization) for package responsibilities.

## Locations and filenames

Image files live beneath the Git-ignored `data/` directory in development and the persistent `/app/data` mount in production. Caddy receives only `data/media/`, read-only, served under `/media/`. Host paths and container setup are covered in [infrastructure.md](infrastructure.md).

```text
data/
  uploads/
    <photo-id>.jpg                       # Exact accepted original
  generated/
    <balloon-id>/
      reference.jpg                     # Exact prepared JPEG sent to Gemini
      original.png                      # Exact validated generated PNG
  media/
    dogs/
      <photo-id>/
        w<width>.<extension>             # Gallery variants
    balloons/
      <balloon-id>/
        w<width>.<extension>             # Balloon variants
  tmp/                                  # Private upload and processing scratch work
```

Reuse the photo ID for the private upload and all its gallery variants. Reuse each balloon ID for that generation's private files and public variants; local reprocessing does not change it. Never use the submission's return-link identifier in public file paths. Private files are protected by their location and mounts, not secret filenames.

Original uploads are flat files because each has only one original. Balloon directories group the prepared input and generated output. Keeping a reference copy per balloon duplicates a little data but avoids separate reference IDs and version directories. An unsuccessful attempt may leave only `reference.jpg`, or no directory if preparation failed.

The shown width-based filenames follow the balloon [scene contract](scene.md): widths are actual intrinsic canvas widths, not requested targets. Gallery filenames may instead use names such as `small.jpg`. A variant filename is relative to its photo/balloon media directory; media-relative paths such as `balloons/<balloon-id>/w640.webp` become URLs under `/media/`.

## Retained images

- **Uploaded original:** retain one private, unmodified original at `uploads/<photo-id>.jpg`, preserving the exact accepted bytes and metadata. This is the only image file persisted upon upload; reference and presentation derivatives are prepared later in the worker. Gallery variants derive from this, not the smaller Gemini reference. Do not publish the original.
- **Prepared reference:** retain `generated/<balloon-id>/reference.jpg` before the paid call, so the exact input remains available without a preparation-history system.
- **Generated original:** validate and save the returned PNG at `generated/<balloon-id>/original.png` promptly, before normalization. Later failures must not discard this paid output; local preparation can be repeated from it.
- **Published variants:** keep only completed, validated delivery files under `media/dogs/` and `media/balloons/`. Formats, resizing, color handling, metadata removal, and cutout geometry follow `images.md`.

Normalized working PNGs are temporary. A retained `master.png` in the balloon directory is an optional future convenience for producing additional variants, not an initial requirement.

## Temporary files

Use `data/tmp/` for incoming uploads, unfinished variants, and tool scratch work. Allocate exclusive random filenames with `os.CreateTemp`, or an `os.MkdirTemp` directory when an operation needs several files. These names are disposable, not additional photo/balloon identifiers.

- Enforce the upload's encoded-byte limit while staging, and calculate its whole-file byte count and hash. Validate and finalize the same staged bytes. Invalid input leaves no permanent upload.
- Give tools explicit scratch/output paths and a per-operation `TMPDIR` where supported. Production root filesystems are read-only; do not assume `/tmp` or the current directory is writable.
- Bound temporary disk use and concurrent processing under the submission/image policies. Free-space checks cannot guarantee that later writes will succeed; handle disk-full and other write errors.
- Close handles and stop/wait for subprocesses before cleanup. Remove scratch work on success, failure, or cancellation, without deleting retained references or generated originals.

Never stage files in `media/`, even with a dot-prefix or `.part` suffix. A filename convention is not access control.

## Safe writes and publication

Construct paths from validated application-generated IDs and controlled filenames, never client filenames or owner details. Prefer `os.OpenRoot`/`os.Root` for confined Go operations. Reject traversal, symlinks, and special files where regular images are expected. External tools must receive trusted managed paths, using argument lists rather than shell interpolation.

Provision and validate the data root explicitly rather than silently creating a fresh installation at a mistaken path. Fixed assets in `public/` and source material in `assets/` are not runtime-image destinations.

Use restrictive private permissions, for example **0700/0600** for directories/files, and deliberate Caddy-readable media permissions such as **0755/0644**. No world-writable storage or write access through Caddy's mount.

Keep staging and permanent destinations on the same filesystem. For initial finalization:

1. Complete and validate the private staged file, set final permissions, sync it, and check close errors.
2. Hard-link it to the permanent name without replacing an existing destination, then remove the temporary name. Keep writable handles closed and never modify the finalized file through another hard-link name.
3. Sync affected directories, including newly created parents as needed, before relying on durability. Atomic visibility alone is not crash durability.

Ordinary `os.Rename` can overwrite an existing file; an existence check followed by a write also races. Neither provides no-replace semantics. Do not fall back to writing a partially visible public destination if finalization fails.

**Anything under `media/` is directly public through Caddy, even if the application does not yet list it.** Only approved submissions may be published. Finish and validate delivery variants privately before exposing them. Per-file finalization is sufficient initially; it does not make an entire multi-file set appear atomically.

Initially publish each variant once. A retry can reuse verified completed files rather than accidentally overwrite them. Intentional replacement of published bytes and its caching policy remain to be decided; see [browser_caching.md](browser_caching.md) for the current policy and options. A processing retry does not need a new photo/balloon ID. File/record commit ordering and recovery are covered in [database.md](database.md#filedatabase-coordination).

## Retention, cleanup, and backups

Keep accepted originals, per-balloon references/generated originals, and published variants for the life of the site, subject to manual removal requests. Review rejection does not remove an accepted original.

Inspect/clean abandoned temporary files with the Go processes stopped. A small operator-run check for missing files or unexpected leftovers is sufficient; no automatic age-based sweeper is needed. Do not discard an unregistered generated output merely because recording its completion failed.

Removal must include the related public variants and private files: deleting an original does not revoke its media URLs. Already downloaded/cached images cannot be recalled.

Back up retained files together with the matching application data and an off-host copy; follow [database.md](database.md#backups-maintenance-and-tests) for coordinated backup/restore. Scratch work need not be backed up.

## Remaining filesystem choices

- Gallery filename conventions; variant sizes/formats are presentation choices covered in `images.md`.
- Whether retaining a normalized PNG master becomes useful, and whether to retain bounded invalid provider payloads privately for diagnosis.
- How intentional replacement/re-encoding of published variants should interact with caching, without introducing revision directories preemptively.
- Practical scratch limits and handling removed files when restoring older backups. Finalize these while implementing.
- Consider keeping `StagedFile`'s writable handle private and exposing only read/seek operations, to protect the hashed bytes and cleanup target from accidental changes.
- Consider explicit discarded/finalized state so repeated cleanup cannot remove a reused temporary pathname. Failed removal should remain retryable.
- Consider tying staging to a validated storage root with confined `os.Root` operations, rather than relying on a caller-supplied directory being private and trusted.

## Filesystem tests

Use real directories under `t.TempDir()`. Cover original-byte preservation, paths derived from photo/balloon IDs, scratch cleanup, path confinement, no-replace finalization, and exposing only completed files. Keep tests alongside the filesystem code.
