# Image preparation

## Format and processing guidance

- Use responsive image selection, reserve dimensions to avoid layout shifts, and provide alternative text according to the image's purpose.
- Choose formats by image type and measured results rather than requiring every asset in every format.
- For opaque still images, consider AVIF plus JPEG. While some older browsers support WebP but not AVIF; JPEG already provides compatibility for them. Adding WebP primarily improves fallback download size and is not necessary for this site.
- For transparent cutouts, consider lossless WebP with a PNG compatibility fallback.
- Normalize delivery images to sRGB before stripping unnecessary metadata, including location and other private information. Removing a non-sRGB profile without converting the pixels can change the colors.
- Pixel dimensions affect decoded memory as well as detail. A highly compressed large AVIF still needs a large decoded image buffer; format changes do not replace sensible resizing.
- For gallery images, size variants for their displayed width rather than sending full-resolution originals to thumbnails.

## Coming-soon illustration

The images used for the coming-soon landing page are complete illustrations, not the background layer for the eventual dynamic balloon scene. They will be the main illustration, filling at least the majority of the viewport. Only a coming-soon banner overlays the illustration, so no large text-safe area is needed within the artwork.

### Existing sources

Files are in `assets/images/coming-soon/`.

| File | Dimensions | Size |
| --- | --- | --- |
| `wide-3840x2160.png` | 3840 × 2160 | 9.82 MB |
| `narrow-1440x2560.png` | 1440 × 2560 | 4.13 MB |

Keep the PNGs as lossless masters and generate delivery variants from them.

Note: If determined helpful when designing the page, new source images with different aspect ratios can be supplied.

### Delivery variants

Start with AVIF and progressive JPEG fallback, at these sizes:

| Composition | Initial sizes | Optional higher-resolution variant |
| --- | --- | --- |
| Landscape | 1920 × 1080, 2560 × 1440 | 3840 × 2160 |
| Portrait | 720 × 1280, 1080 × 1920 | 1440 × 2560 |

Select portrait/landscape artwork according to the image region's shape, then select resolution according to its rendered size and device pixel ratio. Account for cover scaling: a tall phone can require an image wider than the viewport. Around 2× rendered resolution is a useful starting point for this illustration, not a requirement to serve the largest source to every high-density device.

Use a responsive `<picture>`/`<img>` with `object-fit: cover` and an explicitly sized region. Do not lazy-load the main illustration; reserve its layout space and check whether load prioritization is useful.

Initial transfer-size targets are roughly 100–250 kB for a phone variant and 200–500 kB for a larger desktop variant, per selected image. These are budgets to test, not measured results or hard limits. When evaluating quality, check sky gradients for banding and balloon outlines for ringing, smearing, or color loss.

### Prepared coming-soon variants

Delivery files in `public/images/coming-soon/` were generated from the PNG masters, normalized to sRGB, and stripped of metadata. The original PNGs are unchanged.

| Delivery dimensions | AVIF | Progressive JPEG |
| --- | --- | --- |
| Portrait 720 × 1280 | 61 kB | 148 kB |
| Portrait 1080 × 1920 | 102 kB | 288 kB |
| Landscape 1920 × 1080 | 154 kB | 390 kB |
| Landscape 2560 × 1440 | 209 kB | 606 kB |

Settings:
- AVIF: quality 60, effort 6, 10-bit;
- JPEG: quality 85, progressive.

Both use 4:4:4 chroma. Note that quality numbers are not equivalent between codecs.

Visual comparisons against resized masters checked sky gradients, balloon outlines, and dog/basket detail. AVIF smooths some fine texture but is suitable at display sizes. Temporary quality-85 WebP comparisons were larger than AVIF (156 kB portrait at 1080 × 1920; 228 kB landscape at 1920 × 1080). Only AVIF/JPEG are included. Note that the larger JPEG fallbacks exceed the initial budgets; retain their detail for now.

To generate the variants, run from the repository root using Bash:

```sh
for spec in \
  'wide-3840x2160 wide-1920x1080 1920x1080' \
  'wide-3840x2160 wide-2560x1440 2560x1440' \
  'narrow-1440x2560 narrow-720x1280 720x1280' \
  'narrow-1440x2560 narrow-1080x1920 1080x1920'; do
  read -r source name size <<< "$spec"
  output="$PWD/public/images/coming-soon/$name"
  vipsthumbnail "assets/images/coming-soon/$source.png" --size="$size" \
    --import-profile=srgb --export-profile=srgb --vips-concurrency=2 \
    --output="$output.avif[Q=60,effort=6,bitdepth=10,subsample-mode=off,keep=none]"
  vipsthumbnail "assets/images/coming-soon/$source.png" --size="$size" \
    --import-profile=srgb --export-profile=srgb \
    --output="$output.jpg[Q=85,interlace,subsample-mode=off,keep=none]"
done
```

Note that later 'wide' and 'narrow' in the names of the public variants were changed to 'landscape' and 'portrait'.

## Future scene background and balloon cutouts

- Prepare clean sky-and-mountain artwork without balloons, labels, or title text baked in. Balloon cutouts will be independent foreground layers.
- Use separate landscape and portrait compositions if that improves the scene. Reuse the responsive-sizing approach above, but choose dimensions after the actual scene region is defined. Keep the horizon and mountains positioned intentionally when cropping, for example with bottom anchoring where appropriate.
- The background can often tolerate lower resolution or more compression than the foreground dogs and baskets. Test the combined scene, rather than judging each layer only at full-size magnification. Large smooth skies still need care to avoid banding.
- Prefer opaque AVIF/JPEG variants for an opaque background. Preserve transparency in cutouts: compare lossless WebP with PNG, checking edges against the actual scene for halos. AVIF also supports transparency, but JPEG is not a suitable fallback for a transparent asset.

## References

- [AVIF browser support](https://caniuse.com/avif)
- [WebP browser support](https://caniuse.com/webp)
