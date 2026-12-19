# Balloon cutout normalization

Detailed recommendations for normalizing native transparent PNGs in `internal/images`. See [images.md](images.md) for package responsibilities, shared policies, and the surrounding image workflows.

These normalization defaults were tested in the prototype but still need evaluation on native model outputs.

## Inputs and tool setup

Use libvips in the worker, starting with a validated transparent PNG under the [generated-image policy](images.md#generated-balloon-images). Apply orientation (`vips autorot`), sRGB conversion, and metadata removal under the [shared transformation policies](images.md#transformations) before measuring bounds, preserving native alpha.

## Settings

Expose settings explicitly, with these defaults:

| Setting | Default |
| --- | --- |
| Canvas | **1024 × 1536** pixels |
| Margin | **64** pixels on each side |
| Bounds threshold | **8**; include pixels with alpha strictly greater than the threshold |
| Edge padding | **2** source pixels |

Require integer threshold **0–254**, nonnegative margin/padding, and positive canvas dimensions larger than twice the margin. Derive the fit box as `canvas - 2 × margin`; do not treat zero threshold/padding as a request for defaults because zero is meaningful.

## Pixel processing

With the default settings:

1. Scan alpha band **3** for exact bounds from **alpha > 8**, not RGB; transparent pixels may retain arbitrary RGB. Avoid filtered trimming that can miss isolated pixels and thin extremities.
2. Add **2 source pixels** around the bounds, clipped to the autorotated input canvas, and crop with `vips extract_area`.
3. Proportionally fit the crop inside **896 × 1408** with `vips thumbnail ... 896 --height=1408 --size=both`. This allows upscaling and uses alpha-aware resampling.
4. Verify the resized dimensions fit the target box, then center with integer offsets `x = floor((canvasWidth - resizedWidth) / 2)` and likewise for `y`. Use `vips embed` with `--extend=background --background='0 0 0 0'` to create a **1024 × 1536 transparent canvas**, leaving at least **64 pixels of margin**. Odd spare pixels may leave one extra pixel on the right/bottom.

The threshold determines crop bounds only; bounds measurement must not alter the alpha channel. Retain soft alpha inside the crop, preserving ropes, fur, and other fine detail. Faint pixels outside the padded bounds can still be discarded. Use threshold **0** to include every nonzero alpha pixel when needed, understanding that stray faint pixels can then enlarge the bounds.

This standardizes bounding-box occupancy, not opaque-pixel count. Wide subjects may be shorter; never stretch them to equal height. Upscaling does not supply additional native detail.

## Verification and results

Measure visible bounds again on the final PNG, returning `x`, `y`, `width`, and `height` in canvas pixels from the top-left, with the threshold identified. If represented as `image.Rectangle`, `Max` is exclusive. Use **alpha > 8** for bounds consumed by the scene, even if a different crop threshold was selected.

Validate the final PNG's encoding, canvas, alpha, and margins before reporting success. Return source/output hashes, source bounds, crop rectangle, resized dimensions, final visible bounds, settings, and tool versions.

Inspect native and normalized transparency against blue, light, and dark backgrounds for halos, stray pixels, unwanted holes, and clipped ropes or fur. Successful processing does not establish visual correctness; normalization cannot repair generation defects.
