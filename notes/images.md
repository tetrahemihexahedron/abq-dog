# Image inspection and processing

`internal/images` inspects and validates image files and performs explicit local transformations. Go's standard package is `image`, singular, so the two packages can be imported without a naming collision.

## Responsibilities and boundaries

The package provides:

- Read-only inspection: actual format/MIME type, encoded byte size, dimensions, orientation, relevant color-profile metadata, and SHA-256 hashes of the exact encoded bytes.
- Validation against caller-supplied policies, including successful full decoding and resource limits.
- Preparation of reference photos, background removal, cutout normalization, and generation of resized/re-encoded delivery derivatives.
- Results identifying the inputs, completed outputs, image metadata, processing settings, and tool/model versions. Transparent outputs can also include measured visible bounds and the alpha threshold used.

Keep these operations separate, rather than hiding the entire workflow behind one transformation. Separate operations and implementation files within `images` are sufficient initially; a later split into `images` and `imageproc` is warranted only if processing dependencies or maintenance justify it.

The package does not call Gemini, interpret its response schema, choose permanent storage locations, persist application records, or implement retention and publication. It also does not choose page layouts, construct URLs, or render HTML/CSS. The application coordinates `images`, `imagegen`, and `storage`; `images` does not import `imagegen` or `storage`. See [site.md](../site.md), [imagegen.md](imagegen.md), and [scene.md](scene.md) for those responsibilities.

Returning metadata does not require persisting it. See [database.md](database.md#application-records) for record contents and [file_storage.md](file_storage.md) for file retention.

## General policies

### Inspection and validation

- Validate actual bytes, not a filename extension or declared MIME type alone. Determine actual format/MIME independently of the declaration. The caller's policy determines whether a mismatch is an error (generated images) or diagnostic only (uploads, as specified in [submission.md](submission.md)). Different stages use different allowed-format policies.
- Every policy must bound encoded bytes, dimensions, and decoded pixels. Enforce byte limits while reading, inspect dimensions and check pixel limits before full decode, and bound metadata parsing. Limit concurrent decodes as well as per-image sizes.
- A readable header or successful inspection does not establish validity. Require successful full decoding; reject unsupported encodings and malformed or incomplete input with useful, sanitized errors.
- Neither inspection nor validation changes its input. Distinguish encoded dimensions from dimensions after applying orientation. If inspection and validation are separate calls, use the same immutable bytes or open file, not a path whose contents might change between calls. A convenience operation may combine the two.
- Revalidate every transformation output and calculate its own metadata and hash. Do not assume metadata from an input still describes its derivative.

### Transformations

- Transformations are explicit and produce new outputs; do not overwrite inputs or silently retry. Working locations are caller-controlled, with explicit ownership and cleanup. Do not require manifests or embed provenance in image files as a substitute for returning metadata.
- Apply EXIF orientation before geometry-dependent processing. Interpret an embedded ICC profile and convert pixels to sRGB **before** stripping metadata; removing a non-sRGB profile without conversion can change colors. Treat invalid profiles as errors. For unprofiled RGB inputs, the initial assumption is sRGB.
- Reference and delivery derivatives must omit EXIF/GPS, XMP, IPTC, embedded thumbnails, and other unnecessary source metadata. Inspection of an original is not a metadata-removal operation.
- Preserve aspect ratio. Cropping, upscaling, and alpha flattening must be deliberate options of the relevant operation, not incidental effects of decoding or encoding. Use alpha-aware resampling for transparent images; independently resizing straight RGB and alpha can introduce halos.
- Honor context cancellation, including terminating subprocesses. Return available metadata and completed outputs alongside an error, clearly distinguishing them from partial files. Preserve usable inputs and earlier results. Bound diagnostics and do not expose image payloads.

## Uploaded dog images

**Validation:** initially accept JPEG only, under the policy in [submission.md](submission.md). Inspect the actual encoding, orientation, and color-profile metadata, enforce the upload's byte/dimension/pixel limits, and fully decode the file. Supporting a format in an installed tool does not automatically make it an accepted upload format.

**Transformations:** acceptance does not alter the uploaded bytes. Prepare separate reference and presentation derivatives using the policies below. Do not resize, strip metadata, or repeatedly recompress the original as part of validation. A validated upload is not automatically ready to send to Gemini or display publicly.

## Reference images sent to Gemini

Prepare a reference derivative from a validated dog image:

1. Apply orientation and sRGB conversion, then remove unnecessary metadata under the general policies.
2. Preserve the whole dog and identifying details. Do not automatically crop, stretch, or upscale. Downsample proportionally only as needed. A **2048-pixel longest-edge cap** is an initial policy to evaluate, not a tested optimum or a Gemini requirement; a small dog within a large frame may require more detail.
3. Use high-quality JPEG as a photo default. PNG is an alternative if supported by the selected model and within the caller's request budget. For transparent inputs, require an explicit flattening policy before JPEG encoding rather than silently discarding alpha. Avoid repeated JPEG recompression.
4. Validate the prepared output's actual encoding/MIME type, orientation, dimensions, and encoded size, using the caller's policy for the selected model. Return metadata and a hash for the exact prepared bytes.

This preparation policy is an **untested production recommendation**, not a demonstrated quality improvement. The caller supplies the prepared image and its validated MIME type to `imagegen`, which sends the bytes unchanged. Model request limits and request-size accounting belong to that integration, not this package.

## Generated balloon images

The selected pipeline is **generated JPEG → rembg/IS-Net cutout → normalized transparent PNG**. Keep image-file validation, background removal, and normalization independently callable.

**Validation of the generated image:** require actual JPEG encoding matching the declared MIME type, enforce byte/dimension/pixel limits, fully decode it, and calculate its hash and dimensions. An API response containing a complete base64 payload is not proof of image-file validity. Read actual dimensions rather than treating a provider output-size setting as exact dimensions.

**Background removal:** use rembg's `isnet-general-use` model to produce a soft grayscale mask and an RGBA PNG cutout. Preserve the decoded, oriented, color-converted source RGB and attach the mask as alpha. Validate the mask/cutout relationship and reject wholly transparent or wholly opaque masks as failed extractions. Supporting generated PNG inputs is a possible extension; define treatment of existing alpha before adding it.

**Normalization:** require an 8-bit RGBA PNG with a usable object mask. Find exact alpha-derived bounds, add edge padding, crop, proportionally fit, and center on a transparent canvas. Keep soft alpha; a bounds threshold is not a request to binarize the image. Normalization standardizes bounding-box occupancy, not opaque-pixel count or visible height: wider subjects can be shorter.

Validate the normalized PNG's encoding, canvas, alpha, and margins, and measure final visible bounds again. Bounds use top-left canvas coordinates and exclusive right/bottom edges; `image.Rectangle.Max` is exclusive. Scene metadata uses **alpha > 8**, as specified in [scene.md](scene.md).

Successful processing does not establish that the extraction is visually correct. It can erase real foreground or leave holes, halos, and clipped details that normalization cannot fix. The detailed [balloon cutout processing recommendations](balloon_cutouts.md) preserve the tested tool settings, model checksum, resource observations, normalization defaults, and verification steps.

## Preparing images for presentation

This package prepares pixels and encoded files; the caller chooses target dimensions, framing, and formats from the intended use. Responsive markup, layout shifts, alt text, URLs, and browser source selection are presentation concerns, not processing operations.

- Create appropriately sized derivatives rather than using full-resolution images for small thumbnails. Account for decoded memory as well as encoded download size; a highly compressed large image still needs a large pixel buffer.
- Derive variants from a common high-quality source rather than repeatedly recompressing lossy derivatives. Resizing cannot recover missing native detail.
- Apply orientation, sRGB conversion, and metadata removal. Preserve transparency in cutouts, and inspect resized edges for halos against blue, light, and dark backgrounds.
- Interchangeable resolution/format variants must preserve the same framing and canvas aspect ratio. An intentional art-directed crop is a different composition, not an interchangeable source.
- Validate every encoded variant's actual format, dimensions, and intended alpha. Remeasure visible bounds after cropping, resizing, or other changes; resampling can change threshold-based bounds.
- Choose formats and settings by measured results, not by requiring every image in every format. Inspect detail, edges, and smooth gradients at intended display sizes; quality numbers are not comparable across codecs.

Suggested starting settings for libvips-based encoding, to adjust after inspection:

| Format | Suggested settings | Use |
| --- | --- | --- |
| AVIF | Quality **60**, effort **6**, **10-bit**, **4:4:4** chroma | Opaque photographs, illustrations, and backgrounds; JPEG can provide compatibility. |
| JPEG | Quality **85**, progressive, **4:4:4** chroma | Opaque photo delivery and compatibility fallback; not a transparent-cutout format. |
| WebP | Lossless, preserving alpha | Transparent cutout delivery; compare edges and size with PNG. |
| PNG | Lossless, preserving alpha where present | Cutout intermediates and transparent compatibility fallback. |

AVIF also supports transparency and can be evaluated for cutouts. For opaque images, AVIF plus JPEG is sufficient initially: adding WebP mainly reduces fallback download size for browsers that support WebP but not AVIF. Browser support references: [AVIF](https://caniuse.com/avif), [WebP](https://caniuse.com/webp).

## API and tool dependencies

Keep inspection and validation usable without Python, rembg, model weights, libvips, or ExifTool. Go's `image`, `image/jpeg`, and `image/png` packages support basic inspection and decoding, but do not provide complete EXIF orientation handling, ICC color conversion, or metadata stripping.

A `Processor` owns subprocess configuration, model-cache location, and thread settings; constructing it validates the configured local tools. Model installation is explicit, never an implicit download during processing. Supply our own Python helper around rembg rather than depending on scripts from another project. Tool setup and the tested baseline for cutout processing are in [balloon_cutouts.md](balloon_cutouts.md).

Path-based transformation operations suit external tools. Provide byte-based inspection/validation too, so generated bytes can be checked without first writing a file. Avoid an elaborate input abstraction unless both forms actually require it.
