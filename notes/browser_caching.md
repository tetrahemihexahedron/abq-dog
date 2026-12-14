# Browser caching

## Current decision

Use revalidation rather than URL versioning for HTML, CSS, and JavaScript while more of the application is developed. Defer the long-term asset pipeline and runtime-media caching policy.

No runtime media has been deployed yet, so its initial URL and caching scheme can be chosen without migrating existing published files or accommodating already-cached runtime media.

- **Production HTML, CSS, and JavaScript:** Caddy supplies `Cache-Control: no-cache` unless the response already has an explicit cache policy, such as `no-store` for private submission responses. Match response content types so extensionless Go page URLs are covered.
- **Other production assets, including runtime media:** leave cache headers unchanged for now. Browser caching is allowed, but no explicit freshness lifetime or `immutable` promise is introduced.
- **Development:** Caddy sets `Cache-Control: no-cache` for all responses.
- **Runtime publication:** keep the no-replace model in [file_storage.md](file_storage.md). Do not overwrite or modify published files. Intentional variant replacement, URL versioning, and retention of superseded files remain undecided.

Do not introduce fingerprinted filenames, an asset manifest, or a new build step yet. Reconsider tooling, including established asset tools such as webpack, when enough application code exists to assess the need.

## Cache headers and URL identity are separate choices

- `no-cache` allows storage but requires successful validation before reuse. With validators such as `ETag` or `Last-Modified`, an unchanged file can receive `304 Not Modified` instead of another download. Caddy supplies these validators for files; Go-rendered HTML does not currently have them.
- `no-store` disallows storage in HTTP caches and is appropriate for responses containing private submitted information; see [submission.md](submission.md).
- `max-age=N` permits reuse without contacting the server for N seconds. Adding `must-revalidate` prevents stale reuse after expiry. This accepts a bounded delay before an update is discovered.
- `immutable` declares that a response will not change while fresh. It is suitable for version-specific URLs, but is not a goal or requirement for this project.

Validators do not make a browser check a response it still considers fresh. New server headers also cannot immediately shorten freshness lifetimes previously granted to cached responses.

## Options for changed assets

| Option | Approach | Trade-offs |
| --- | --- | --- |
| A: Revalidate stable URLs | Keep `site.css` or `w640.webp`; send `no-cache`. | Simple, without a versioning pipeline. Reuse requires a request, but unchanged files need not be downloaded again. Chosen for HTML, CSS, and JavaScript for now. |
| B: Short freshness lifetime | Keep stable URLs; use a bounded `max-age`. | Fewer requests, but updates can remain unseen during the freshness window. |
| C: Query-string version | Use `site.css?v=<version>`. | Keeps physical filenames stable. A release-wide token changes every asset URL each release; a per-file content hash changes only URLs whose files changed. With direct Caddy file serving, old and new query values still resolve to the same current file. |
| D: Explicit filename/directory version | Use `site.v2.css`, `w640-v2.webp`, or a revision directory. | Allows old and new files to coexist, but requires version allocation and a retention policy. Revision directories are not necessary just to version individual files. |
| E: Content-hashed filename | Use `site.<hash>.css` or `w640.<hash>.webp`. | Automatically changes the URL when bytes change and fits no-replace publication. Requires URL lookup/reference updates and decisions about superseded files. |

Query-string versioning does not inherently require release-wide invalidation. The choice of version token determines whether unchanged assets retain their URLs.

For either hash-based scheme, hash the exact final encoded file bytes with SHA-256. A **10-hex-character prefix (40 bits)** is acceptable for this site's expected scale; no hash length or naming scheme has been adopted yet. Filename conflicts are scoped by the full path, including photo/balloon ID, size, and format. The relevant collision risk is mainly among revisions sharing that filename scope, not all images on the site. Verify existing files before reusing them rather than treating a matching short filename as proof of identical bytes.

## URL generation and asset tooling

A template helper such as `{{staticURL "css/site.css"}}` could hide whether the returned URL uses a query string or a hashed filename. Fixed-asset hashes should be precomputed rather than calculated on every request. A generated manifest is one option; the production Go image currently does not contain the fixed assets served by Caddy. Runtime-media URLs can instead be constructed from variant metadata recorded during processing.

An HTML template helper alone does not handle URLs inside CSS or JavaScript. For example, the font URL in `public/css/site.css` does not inherit the stylesheet's query string. CSS fonts/backgrounds/imports and JavaScript module imports would need reference rewriting or their own revalidation policy. This applies to both query-string and filename fingerprinting. Source filenames can remain stable even if a future build creates fingerprinted delivery filenames.

## Publication, freshness, and removal

No-replace finalization is a safe filesystem operation, not by itself a complete lifetime caching policy. With the current width-based filenames, publishing different bytes at an existing destination is rejected. New filenames could support intentional updates without changing the photo/balloon ID; query-string versioning at a stable path would require an intentional replacement mechanism.

If changed bytes get a new filename and old filenames are never reused for different bytes, cached old images remain correct for their URLs. Publish new files before committing their references and corresponding dimensions/visible bounds. Old HTML or an already-open page can still reference old images, so page freshness and superseded-file retention remain separate concerns.

Replacement and removal are also different problems. Caddy serves media without consulting SQLite: hiding an entry does not revoke its files. Deleting files prevents new successful origin fetches, but cannot recall already cached or saved images. Long media freshness lifetimes therefore need a deliberate removal-policy decision, even with versioned URLs. Restarting Caddy does not clear browser caches.
