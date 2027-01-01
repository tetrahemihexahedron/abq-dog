# Dog submission

This is a small, non-commercial site, expected to be used mostly by the operator's friends. Start with the simplest well-designed, secure submission flow: a form, private storage, manual review, and background processing. Avoid accounts, automated correspondence, and elaborate abuse-prevention or moderation systems unless they become useful.

These are suggestions; implementation details can be finalized when the code is written. See [site.md](../site.md), [images.md](images.md), and [database.md](database.md) for the surrounding responsibilities.

## Form and data

Collect one dog and one image per submission:

| Field | Required | Suggested initial validation |
| --- | --- | --- |
| Dog's name (`dog_name`) | Yes | Nonblank, single-line text; at most **80 Unicode code points**. |
| Short description (`description`) | No | Plain text, allowing line breaks; at most **500 Unicode code points**. |
| Owner's name (`owner_name`) | Yes | Nonblank, single-line text; at most **80 Unicode code points**. Do not require a full legal name. |
| Owner's email (`owner_email`) | Yes | One bare ASCII email address, without a display name or address list; at most **254 encoded bytes**. |
| Neighborhood (`neighborhood`) | No | Single-line free text; at most **100 Unicode code points**. Ask for an approximate neighborhood, not a street address. |
| Dog photo (`image`) | Yes | Exactly one nonempty JPEG, successfully validated. |

Use an ordinary server-rendered HTML form, usable without JavaScript or an account. Use explicit labels and explain optional fields. Ask for a photo featuring a single dog. Being in Albuquerque is the visitor's assertion; no location lookup or verification is needed. JavaScript may add convenience, but must not be required for acceptance.

### Display, email, and submission notice

- The dog's name, description, and neighborhood will be displayed. The gallery will show a prepared derivative of the original photo; the original file remains private.
- The owner's name is not displayed on the site.
- **The owner's email stays private.** It is only a hint for identifying duplicate submissions and dogs from the same household, not a verified identity or a unique household key. Do not verify ownership/existence or send any email, including receipts or results. A short explanation on the form should make this use clear. Nonexistent addresses or someone else's address may be entered; that risk is accepted.

A short description on the form is sufficient to explain public display and that the photo will be sent to Gemini to generate the balloon image. A small modal is an alternative, not an additional requirement. Submission includes agreement to this processing; no separate consent checkbox or consent-version record is needed. Gallery-only submission with a Gemini opt-out is a possible later change, not part of the initial flow.

Do not expose private fields through public queries, templates, JSON, or media metadata, or include owner/contact fields in generation requests.

## Text normalization and validation

Use a small, explicit set of rules rather than a restrictive name regex or a generic validation framework:

- Require valid UTF-8. Trim leading and trailing Unicode whitespace from all fields.
- Collapse internal runs of Unicode whitespace, including tabs and line breaks, to one ordinary space in dog names, owner names, and neighborhoods. Preserve internal description spacing and paragraphs, normalizing CRLF and CR line endings to LF. Only trim email addresses; do not collapse their internal whitespace.
- Store the normalized values; represent an omitted optional field as an empty string in form values and SQL `NULL` in storage.
- Required fields must remain nonblank after normalization. Reject NUL and any remaining control characters, except LF in the description.
- Preserve capitalization, accents, punctuation, and emoji. Do not restrict names to ASCII letters, require multiple words, or silently truncate long values. Avoid additional Unicode normalization initially.
- Count text limits with `utf8.RuneCountInString`, not `len`. These are code-point limits, not counts of visually perceived characters, so error messages should not mention numerical character limits.
- Bound each raw text field to **4 KiB** before normalization. This leaves headroom above a 500-code-point description's maximum 2,000 UTF-8 bytes for whitespace before normalization.
- Treat all visitor text as text, not HTML or Markdown. Render it through `html/template` without conversion to trusted HTML types. SQL values use bound parameters, as described in [database.md](database.md).

For email, perform basic syntax validation only. Use `net/mail.ParseAddress` with ASCII, bare-address, and length checks; parsing alone also permits forms such as `Owner <owner@example.com>`, which this form should reject. Reject embedded whitespace/control characters and require a mailbox with a domain. Internationalized email is not supported initially. Do not perform DNS/SMTP checks or send verification mail.

Preserve the local part's spelling and case; lowercasing the domain is reasonable. Do not remove `+tags` or apply provider-specific dot rules. Neither dog names nor email addresses must be unique: one owner may submit multiple dogs. Email and image hashes can assist manual duplicate review, not establish identity or automatically reject a submission.

Use browser attributes such as `required` and `type="email"` for early feedback, not as the acceptance rules. HTML `maxlength` counts UTF-16 code units, unlike Go's rune count; do not accidentally impose a stricter browser-only limit on names containing emoji.

## Photo validation

Accept **JPEG only** initially, with `accept="image/jpeg"` as a browser hint. Reuse `internal/images` with an upload-specific policy; do not duplicate image decoding in the form validator. A format supported by an installed tool is not automatically an accepted upload format.

Initial photo and request limits:

| Resource | Limit |
| --- | --- |
| Encoded photo | **15 MiB** |
| Entire multipart request | **16 MiB**, including fields and multipart overhead |
| Each encoded image dimension | **768–12,000 pixels** |
| Decoded pixels | **25,000,000 pixels (25 MP)**, in addition to the dimension limits |

Enforce the file's byte limit while staging it, before image validation. Use `image/jpeg.DecodeConfig` to establish JPEG encoding and check dimension and pixel limits before requiring a successful full decode with `image/jpeg.Decode`. Do not rely on the filename extension or browser's declaration. Return useful, sanitized errors for unsupported input, decoding failures, or exceeded limits. Successful decoding does not validate all embedded metadata or trailing bytes; metadata-related failures may be discovered during later worker preparation.

The uploaded file part's declared `Content-Type` does not determine acceptance:

- Accept a successfully validated JPEG within the resource limits regardless of its declared MIME type. Reject non-JPEG or invalid image data even if declared as `image/jpeg`.
- A missing or generic declaration, such as `application/octet-stream`, needs no MIME-related logging.
- If a specific declaration contradicts the actual format, such as JPEG bytes declared as `image/png`, log one **WARN** without rejecting an otherwise valid upload. Compare parsed media types, ignoring case and parameters. The handler uses the request-scoped logger with bounded, sanitized `declared_mime` and `actual_mime` values, not raw headers or filenames; `images` itself does not log.

Use the verified actual MIME type for stored image metadata and later processing, never the client declaration. This policy concerns the file part only; the HTTP request must still be valid `multipart/form-data`.

Bound concurrent uploads/decodes and temporary disk use. A 25-megapixel RGBA buffer alone is about 100 MB before decoder overhead; progressive JPEG coefficient buffers can substantially increase decoder memory use.

Proposed bounds:
- Allow **2 concurrent submissions**, including upload, validation, persistence and cleanup.
- Allow **2 additional requests** to wait up to 3 seconds for an available slot.
- Return HTTP `503 Service Unavailable` with `Retry-After: 5` if the queue is full or the wait expires.
- Stop waiting if the request context is cancelled.
- Make all limits configurable.
- A waiting limit of zero means reject immediately when all active slots are occupied.

To implement, use two buffered channels within middleware applied to the submission endpoint. Acquire the semaphore before reading or parsing the request body.

Load-test simultaneous maximum-sized, high-resolution JPEGs before setting final concurrency limits.

After deploying, monitor:
- Active and waiting submission counts.
- Number of 503 responses.
- JPEG validation duration.
- Peak container memory usage.

Account separately for worker memory use.

Persist one private original with the exact validated bytes. Storage records its byte count and hash while staging the complete uploaded file, including metadata and any trailing bytes; JPEG decoding may stop before the end of the file. Use the same immutable staged file for inspection, full validation, and persistence. Ignore the client filename for storage paths and avoid retaining or logging it.

Single-dog suitability is checked manually, not by another model or detector. Reject photos that do not feature a single dog; framing, sharpness, and sufficient identifying detail are also checked during review. Originals remain private. Prepare separate reference and gallery derivatives with orientation, sRGB conversion, and metadata removal under [images.md](images.md); do not send the unprepared original to Gemini.

## Routes and submission identifiers

| Route | Purpose |
| --- | --- |
| `GET /submit` | Show the submission form. |
| `POST /submit` | Accept a submission. |
| `GET /submissions/{id}` | Show the submission receipt; later, potentially progress and results. |

After acceptance, redirect with **303 See Other** to `/submissions/{id}`. Initially, every valid receipt URL shows the same generic thank-you message. The same URL can later show review/generation progress and the completed balloon without changing the route. No status display or automatic updates are required initially.

Here, `{id}` is a random, URL-safe submission identifier, stored separately from the database primary key, for example as `url_id`. Generate it with `crypto/rand`, enforce database uniqueness, and generate another on collision. It must not be sequential or derived from the primary key. **Its character count and alphabet remain undecided.**

Give each submission its own URL identifier, independent of the photo identifier, any balloon identifier, and the form's retry token. A submission exists before generation and may never produce a balloon. If the return page later exposes unpublished results, treat its URL as a read-only access link: do not expose its identifier through public balloon URLs, and avoid leaking it through logs or referrers. The page must not expose email addresses or private review notes. See [logging.md](logging.md).

## HTTP handling and feedback

Submit using `multipart/form-data`; no JSON API is needed initially.

1. Apply same-origin/CSRF protection before accepting POSTs. `POST /submit` uses Go's `http.CrossOriginProtection`. Chromium omits `Sec-Fetch-Site` at `http://caddy`, but the `Origin` fallback works because Caddy preserves the request's `Host`. This does not stop bots making direct requests.
2. Wrap the body with `http.MaxBytesReader` **before** parsing. Keep any Caddy body limit consistent. Revisit the current ten-second Go read/write deadlines for mobile uploads; Go's write deadline also includes body reading. See [infrastructure.md](infrastructure.md).
3. Iterate parts with `mime/multipart.Reader` so each field/file can be bounded while reading. Read through the closing multipart boundary and consume any trailing epilogue within the total request limit, ignoring its contents. Bound part count and reject duplicate fields, extra files, and unexpected parts apart from deliberate form-control fields. Read multipart values directly, not through helpers that merge query parameters. `ParseMultipartForm`'s memory threshold is not a total upload limit.
4. Normalize/validate text and validate the staged JPEG. Part order is not guaranteed; stage a file safely even if it arrives first. Avoid decoding when text errors already prevent acceptance, and accumulate useful field errors.
5. Save a valid submission as **pending review**, then redirect to its `/submissions/{id}` receipt URL. Confirm receipt and explain manual review without promising generation or publication. No emails or visitor edit/removal interface are needed.

Use **400** for malformed, duplicate, unexpected, or excessive multipart parts, **413** for exceeding request, file, or raw text-field byte limits, **415** for an unsupported request content type, and **422** for a well-formed form with field errors, including an unsupported image format. Failed cross-origin checks use **403**. Other failures default to a generic **500** response, logged once at the handler boundary; temporary capacity exhaustion may use **503** with retry guidance. Temporary-file cleanup failures are logged separately and do not replace the primary response.

Multipart-header parser failures are treated as bad requests, even if an underlying read failure caused them; size-limit errors still take precedence.

On a field-validation error, redisplay normalized text values without truncating them, escaped by `html/template`, and show accessible inline errors and an error summary. Discard the staged photo and explain that it must be selected again. Do not persist a partial submission or keep a photo across form errors. Do not expose decoder diagnostics or filesystem paths.

Do not put owner details in redirect URLs or log submitted values or image data. See [logging.md](logging.md). Avoid caching responses containing submitted values, for example with `Cache-Control: no-store`.

### Accidental duplicates and abuse

A 303 prevents refresh-driven reposting, but not double-clicks or retries after a lost response. Recommend a random per-form submission token, stored with the accepted submission under a unique database constraint. Repeated successful POSTs with that token should redirect to the same `/submissions/{id}` receipt URL without creating another submission, photo identifier, or receipt URL. Reuse the token after validation errors; no separate persistent record of an invalid attempt is needed. This is retry protection, not authentication or duplicate-dog detection; finalize the details with the code.

Email and photo hashes can help the operator spot separately submitted duplicates during review. Do not automatically reject matching emails or photos. Manual approval gates paid generation. Start without per-IP rate limiting, CAPTCHA, or a separate generation-budget system; retain the upload resource limits above and add further abuse controls only if needed.

## Code organization

Keep HTTP parsing, text rules, image rules, and persistence distinct. A possible initial layout is:

```text
cmd/server/submission.go                 # Routes, multipart parsing, orchestration, form state
cmd/server/submission_test.go
internal/submission/details.go           # Text values, normalization, validation
internal/submission/details_test.go
internal/images/                        # Shared image validation, with an upload policy
internal/storage/                       # Staging, accepted records, files, and atomic DB operations
templates/pages/submission/new.html
templates/pages/submission/thanks.html
```

`internal/submission` should be a small application-specific package, not a framework. A sufficient starting API is:

```go
type Details struct {
    DogName      string
    Description  string
    OwnerName    string
    OwnerEmail   string
    Neighborhood string
}

type FieldErrors map[string]string // HTML field names; one actionable message per field

func NormalizeAndValidate(details Details) (Details, FieldErrors)
```

`NormalizeAndValidate` applies the whitespace rules above without truncating values, then validates the result. It returns normalized values even when validation fails. The operation is pure and independent of HTTP, files, database access, and network services. Keep normalized field-length limits with the validation code in this package. Do not include a multipart file, storage path, job, or image decoder in `Details`.

The server owns form view data and maps expected image errors into the `image` field. Unexpected I/O/tool failures remain operational errors. `internal/images` owns actual image-format/resource checks and returns metadata; `internal/storage` owns staging locations, permanent storage keys, application SQL, and cleanup/reconciliation. The handler maps normalized details and validated image metadata into storage inputs. Neither text validation nor image validation writes application records. The server owns request-size and admission limits. Keep the upload image policy explicit at the call site.

Initially, the handler can coordinate these focused operations directly. Introduce a submission service only when orchestration is substantial or has another caller; do not introduce repository interfaces, a generic form package, or an all-purpose workflow layer in advance.

## Acceptance, review, and storage

- Allocate application-controlled identifiers and private staging paths outside Caddy's mounts. Remove temporary files on validation errors, cancellation, and ordinary failure. Invalid attempts must leave no permanent submission or photo.
- Finalize the validated original at `uploads/<photo-id>.jpg` without replacing an existing file, then record the pending-review submission with its photo ID, URL identifier, and retry token in one short SQLite transaction. Keep upload reading and decoding outside the transaction. Return success only after files and records are durable.
- Filesystem finalization and database commit are not atomic together. Provide cleanup/reconciliation for crash-created orphan files; do not blindly delete a file after an uncertain commit without checking for committed references.
- The operator will initially review valid submissions daily. Pending and manually rejected submissions stay private and must not be sent to Gemini. Retain the records and original photos of manually rejected submissions, unlike attempts that failed input validation.
- Manual approval records the decision and creates the initial processing job atomically. Do not queue a runnable generation job at receipt. Review can start with a small private operator command rather than a public moderation interface; its exact form can be decided during implementation.
- Preparation and generation run in the worker. A runnable job must reference an available file. Approval, processing success, and publication are separate: publish only approved submissions with completed presentation assets. Retain generation references, generated originals, and API outcomes on later failures; local processing intermediates are disposable. Never silently repeat a paid call.

Keep submission records and originals for the life of the site, including manually rejected submissions. The operator will handle submitter requests for deletion manually; no public deletion interface or additional removal notice is planned. Back up the database and retained files together, including an off-host copy, following [infrastructure.md](infrastructure.md).

## Focused tests when implemented

- Text normalization and required/length boundaries, including multibyte names, punctuation, whitespace-only values, optional blanks, and malformed email forms. Use synthetic personal information.
- Multipart/request limits, duplicate fields/files, malformed requests, cross-origin rejection, escaped retained values, field errors, and the success redirect using the URL identifier rather than the database primary key. Invalid attempts must not persist records/photos; repeated successful form tokens must redirect to the same receipt URL without creating duplicates. Check MIME warnings for contradictory declarations and no MIME-related logs for matching, missing, or generic declarations.
- JPEG upload policy tests alongside `internal/images`: valid JPEG acceptance regardless of declaration, non-JPEG rejection even when declared as JPEG, truncated input, pixel rejection, and minimum/maximum dimension boundaries. Do not duplicate decoder tests in handler tests.
- Storage staging tests: upload byte limits and whole-file byte counts/hashes. Persistence tests with a real temporary file-backed SQLite database: pending-review records, retained manual rejections, and job creation only after approval, plus meaningful rollback/cleanup cases. Include `go test -race ./...` in regular checks.
