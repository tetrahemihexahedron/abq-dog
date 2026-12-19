# Hot-air-balloon image generation

The `imagegen` package sends a prepared reference photo of a dog and a prompt to Gemini to generate a transparent PNG image of a hot-air balloon with the dog as a passenger. Reference preparation, image-file validation, and normalization belong to [`images`](images.md).

No provider interface or adapter layer is needed at this point.

## Gemini API

POST JSON to `https://generativelanguage.googleapis.com/v1beta/interactions`, with `Content-Type: application/json`, `Accept: application/json`, and server-side `x-goog-api-key: <GEMINI_API_KEY>`. Go's standard HTTP/JSON/base64 libraries are sufficient.

```json
{
  "model": "gemini-nano-banana-3",
  "input": [
    { "type": "text", "text": "<exact generation prompt>" },
    { "type": "image", "mime_type": "image/jpeg", "data": "<standard base64 of raw reference-photo bytes>" }
  ],
  "response_format": {
    "type": "image",
    "mime_type": "image/png",
    "background": "transparent",
    "aspect_ratio": "2:3",
    "image_size": "1K"
  },
  "store": false
}
```

Use the photo's actual MIME type; `data` is not a data URI. Leave `response_format.delivery` unset. Nano Banana 3 requires a paid-tier Gemini API key.

In the response, require successful HTTP status, `status: "completed"`, and **exactly one** image in `steps[type=model_output].content[type=image]`. Require the declared `mime_type: "image/png"`, decode its base64 `data`, and return the encoded image bytes with native `usage` when present. Enforce finite response-body and decoded-payload byte limits while reading and decoding; reject empty or invalid base64 payloads. These are API-response checks only; the caller must validate the image file under [images.md](images.md#generated-balloon-images) before storage or normalization.

Use finite deadlines (e.g. **15 seconds connect, 300 seconds total**), no redirects, and no automatic retries: timeouts/unusable responses may still be billed. Regeneration is explicit. Sanitize provider diagnostics; never expose credentials or echoed photo/base64 data.

A good prompt will be supplied, based on successful experiments when prototyping this feature.

Re-check the [Nano Banana 3 developer guide](https://aistudio.google.com/learn/nano-banana-3-developer-guide), [Interactions documentation](https://ai.google.dev/api/interactions-api), and model availability during Go integration.

### Request sizing

Check the selected model's current format and request-size limits when choosing the reference-preparation policy. Include base64's roughly one-third size overhead in request budgets. Output-size settings do not specify reference-photo dimensions.

## Draft Go public API

This outline is a recommendation, not implementation code.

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

### Behavior and boundaries

- `NewGenerator` defaults the endpoint/model to those above and supplies finite HTTP deadlines when no client is provided. Disable redirects without mutating the caller's client, and require a transport that does not retry automatically. Validate configuration locally without making a paid call. Never return `APIKey` in provenance or diagnostics.
- The model and endpoint are configurable. Validate supported configuration explicitly and do not silently fall back to another model. The caller can record the resolved configuration and fixed request settings before the call.
- `Generate` initializes a result with the caller's `BalloonID`, exact prompt, start time, requested model, and effective request settings before validating request fields or making a paid call. Read the prepared file once with a finite input-byte limit, hash the bytes read, and send those same bytes without resizing or re-encoding. The caller validates the input image beforehand and supplies its actual MIME type; `imagegen` checks supported MIME values but does not decode the input image. Populate `Source` once reading succeeds; its presence alone does not prove dispatch. Make one generation request and return the decoded payload, not an output file.
- Return a non-nil `Generation` on every `Generate` return, including input failures, cancellation, and response failures. Populate all available provenance, timestamps, elapsed duration, and diagnostics alongside the error. A nil `Image` means no complete payload satisfying the API-response checks is available. Do not return partially decoded payloads as successful images. Retain model, IDs, HTTP status, and usage even if response validation or base64 decoding fails.
- `Settings` records effective explicit request settings, including defaults applied by the package, but not unknown server-side defaults. Omit credentials, prompt/photo payloads already represented separately, and echoed base64 data. Native `Usage` is optional; absent usage is not zero usage. Return only sanitized metadata, not full HTTP requests or responses.
- Record the requested model separately from the actual model reported by Gemini. Do not invent an actual model identifier when only an alias was requested. `Outcome` describes this generation operation: `succeeded` means a valid Gemini response yielded a complete image payload; it does not mean the bytes passed image-file validation or were stored; `unknown` covers an indeterminate remote outcome such as a lost response; explicit cancellation is `canceled`, and other definite failures are `failed`. Later local failure does not erase evidence of a completed API call.
- `MayHaveBeenBilled` is false only when it is known no charge could have occurred, such as failure before dispatch. It is true for successful paid calls and potentially billed failures, including cancellation/timeouts after dispatch and unusable responses. Preserve billing uncertainty even if a later local stage fails.
- The application owns retention, downstream image validation, and storage. Record downstream failures separately from the Gemini outcome; preserve the returned API metadata and bytes where possible.
- Honor context cancellation. Callers can use `errors.As` for `APIError` and `errors.Is` for wrapped cancellation/deadline errors.
