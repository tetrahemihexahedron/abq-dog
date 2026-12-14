# Hot-air-balloon image generation

The `imagegen` package makes an API call to a Gemini image-generation model with a reference photo and a prompt and returns the result. Preparation of the reference photo and processing of the result happen outside the `imagegen` package.

The prompt asks for an image of a hot-air balloon containing the dog in the reference photo as a passenger. If successful, the model returns a JPEG, which is an intermediate artifact; the background will be removed and the image normalized in separate stages outside the `imagegen` package.

The code may assume that it's using the Gemini API. No provider interface or adapter layer is needed at this point.

## Gemini API

POST JSON to `https://generativelanguage.googleapis.com/v1beta/interactions`, with `Content-Type: application/json`, `Accept: application/json`, and server-side `x-goog-api-key: <GEMINI_API_KEY>`. Go's standard HTTP/JSON/base64 libraries are sufficient.

```json
{
  "model": "gemini-nano-banana-2.1",
  "input": [
    { "type": "text", "text": "<exact generation prompt>" },
    { "type": "image", "mime_type": "image/jpeg", "data": "<standard base64 of raw reference-photo bytes>" }
  ],
  "response_format": {
    "type": "image",
    "mime_type": "image/jpeg",
    "aspect_ratio": "2:3",
    "image_size": "1K"
  },
  "store": false
}
```

Use the photo's actual MIME type; `data` is not a data URI. Leave `response_format.delivery` unset.

In the response, require successful HTTP status, `status: "completed"`, and **exactly one** image in `steps[type=model_output].content[type=image]`. Require the declared `mime_type: "image/jpeg"`, decode its base64 `data`, and return the encoded image bytes with native `usage` when present. Enforce finite response-body and decoded-payload byte limits; reject empty or invalid base64 payloads. This validates the Gemini response, not the image file: the caller must verify that the returned bytes actually decode as JPEG and enforce dimension/pixel limits before storage or processing. Tested 1K outputs are **848 × 1264**, but the caller must read actual dimensions.

Use finite deadlines (e.g. **15 seconds connect, 300 seconds total**), no redirects, and no automatic retries: timeouts/unusable responses may still be billed. Regeneration is explicit. Sanitize provider diagnostics; never expose credentials or echoed photo/base64 data.

A good prompt will be supplied, based on successful experiments when prototyping this feature.

Re-check [Interactions documentation](https://ai.google.dev/api/interactions-api) and model availability during Go integration.

### Reference-photo sizing

Reference preparation belongs to [`images`](images.md). Check the selected model's current format and request-size limits when choosing the preparation policy. Base64 adds roughly one-third to the encoded photo's byte size; output settings such as `1K` do not specify reference-photo dimensions. Smaller uploads do not necessarily mean lower provider charges.

The generation prototype sent existing reference files unchanged, without its own metadata-removal or resizing stage. Recorded Gemini attempts used **22 distinct JPEG references**, with longest edges of **1,500–2,295 pixels**, **1.33–3.53 megapixels**, and encoded sizes of **110,130–794,640 bytes**. Most had a 1,536-pixel longest edge. These observations do not establish an optimal input size or demonstrate a quality benefit from the proposed preparation policy.

## Draft Go public API

The following is an API outline, not implementation code. It is a draft and not prescriptive. It uses the standard `context`, `encoding/json`, `net/http`, and `time` packages.

```go
package imagegen

// Opaque type; HTTP dependencies stay private.
type Generator struct { /* unexported fields */ }

type GeneratorConfig struct {
    APIKey     string
    Endpoint   string
    Model      string
    HTTPClient *http.Client
}

type Request struct {
    BalloonID string // Required caller-assigned ID for the intended balloon.
    PhotoPath string // Caller-validated prepared photo; exact bytes sent to Gemini
    PhotoMIME string // Actual MIME type established by the caller's image validator
    Prompt    string // Exact prompt sent; do not silently rewrite it
}

type SourcePhoto struct {
    Path      string // Input path, not a stored copy created by imagegen
    MIMEType  string // From Request.PhotoMIME
    SHA256    string // Hash of the exact bytes read and sent
    SizeBytes int64
}

type GeneratedImage struct {
    Data     []byte // Encoded image-file bytes, not decoded pixels or base64
    MIMEType string // Declared by Gemini; not verified against the bytes
}

type Generation struct {
    BalloonID        string
    Provider         string // "gemini"; provenance, not provider selection
    RequestedModel   string
    ActualModel      string // Empty if Gemini does not report it
    Settings         json.RawMessage // Credential-free effective request settings
    Prompt           string
    Source           *SourcePhoto // Prepared input read; nil if unavailable
    Image            *GeneratedImage // Decoded payload; not image-validated or stored
    StartedAt        time.Time
    FinishedAt       time.Time
    Duration         time.Duration // Elapsed time for the entire Generate operation
    ProviderCalled   bool // HTTP call initiated; does not prove remote receipt
    InteractionID    string // Gemini response's top-level id, if available
    HTTPStatus       int // Zero if no HTTP response was received
    Usage            json.RawMessage // Native usage, if present
    Outcome          string // succeeded, failed, canceled, or unknown
    MayHaveBeenBilled bool // True includes unknown billing outcomes
    Failure          *Failure // Nil on success; includes local failures
}

type Failure struct {
    Stage   string // input, provider, or response
    Code    string // Stable sanitized code where available
    Message string // Brief sanitized diagnostic, not a response body
}

func NewGenerator(config GeneratorConfig) (*Generator, error)
func (g *Generator) Generate(ctx context.Context, req Request) (*Generation, error)

// Sanitized Gemini failure, including ambiguous billing outcomes.
type APIError struct {
    HTTPStatus        int // Zero if no HTTP response was received
    Code, Message     string
    MayHaveBeenBilled bool // True includes unknown billing outcomes
}

func (e *APIError) Error() string
func (e *APIError) Unwrap() error
```

`BalloonID` is caller-assigned and retained in the result on success or failure. One intended API call has one generation record and one balloon ID; there is no additional externally assigned attempt identifier. Retain that attempt's prepared reference and generated original under its balloon ID, as described in [file_storage.md](file_storage.md). Local processing retries reuse the saved image without calling `Generate` again.

The package's only filesystem responsibility is reading the reference photo file; passing prepared photo bytes and their MIME type into the package would remove the dependency on the filesystem, if desired in the future.

### Behavior and boundaries

- `NewGenerator` defaults the endpoint/model to those above and supplies finite HTTP deadlines when no client is provided. Disable redirects without mutating the caller's client, and require a transport that does not retry automatically. Validate configuration locally without making a paid call. Never return `APIKey` in provenance or diagnostics.
- The model and endpoint are configurable, but this is not a generic provider API. Validate supported configuration explicitly and do not silently fall back to another model. The caller can record the resolved configuration and fixed request settings before the call; no separate provider-description API is needed.
- `Generate` initializes a result with the caller's `BalloonID`, exact prompt, start time, requested model, and effective request settings before validating request fields or making a paid call. Read the prepared file once with a finite input-byte limit, hash the bytes read, and send those same bytes without resizing or re-encoding. The caller validates the input image beforehand and supplies its actual MIME type; `imagegen` checks supported MIME values but does not decode the input image. Populate `Source` once reading succeeds; its presence alone does not prove dispatch. Make one generation request and return the decoded payload, not an output file.
- Return a non-nil `Generation` on every `Generate` return, including input failures, cancellation, and response failures. Populate all available provenance, timestamps, elapsed duration, and diagnostics alongside the error. A nil `Image` means no complete payload satisfying the API-response checks is available. Do not return partially decoded payloads as successful images. Retain model, IDs, HTTP status, and usage even if response validation or base64 decoding fails. Apply finite limits while reading the HTTP body and decoding the payload, not only after allocating the entire result.
- `Settings` records effective explicit request settings, including defaults applied by the package, but not unknown server-side defaults. Omit credentials, prompt/photo payloads already represented separately, and echoed base64 data. Native `Usage` is optional; absent usage is not zero usage. Return only sanitized metadata, not full HTTP requests or responses.
- Record the requested model separately from the actual model reported by Gemini. Do not invent an actual model identifier when only an alias was requested. `Outcome` describes this generation operation: `succeeded` means a valid Gemini response yielded a complete image payload; it does not mean the bytes passed image-file validation or were stored; `unknown` covers an indeterminate remote outcome such as a lost response; explicit cancellation is `canceled`, and other definite failures are `failed`. Later local failure does not erase evidence of a completed API call.
- `MayHaveBeenBilled` is false only when it is known no charge could have occurred, such as failure before dispatch. It is true for successful paid calls and potentially billed failures, including cancellation/timeouts after dispatch and unusable responses. Preserve billing uncertainty even if a later local stage fails.
- The application owns source-photo retention, output validation/hashing, dimensions, storage, and any optional manifest export. Record downstream image-validation or storage failures separately from the Gemini outcome; preserve the returned API metadata and bytes where possible. Such failures must not silently trigger another paid generation request.
- Honor context cancellation. On failure, return available partial metadata alongside the error. Callers can use `errors.As` for `APIError` and `errors.Is` for wrapped cancellation/deadline errors. Never silently retry.
