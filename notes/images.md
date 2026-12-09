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

The images used for the coming-soon landing page are complete illustrations, not the background layer for the eventual dynamic balloon scene. The source PNGs are in `assets/images/coming-soon/`.

Delivery files in `public/images/coming-soon/` were generated from the PNG masters, normalized to sRGB, and stripped of metadata.

Settings:
- AVIF: quality 60, effort 6, 10-bit;
- JPEG: quality 85, progressive.

Both use 4:4:4 chroma. Note that quality numbers are not equivalent between codecs.

`vipsthumbnail` was used to generate the variants:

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

### Balloon cutouts

Preserve source files and make prepared copies. Use PNG cutouts with real transparency and consistent color handling, such as sRGB. Trim excessive transparent margins with a small safety margin, preserving aspect ratio, ropes, fur, and other fine detail. Bounds measurement must not alter the alpha channel.

Scale by visible subject height, including canopy, passenger, and basket. A large transparent canvas does not imply sufficient subject resolution: native visible height should cover displayed CSS visible height multiplied by device pixel ratio.

Prepare multiple delivery resolutions and formats, such as PNG, WebP, and AVIF with transparency, for the intended display sizes before deployment. Variants used as interchangeable responsive sources must preserve the same framing and canvas aspect ratio so source switching does not change placement. Measure metadata again for every cropped, resized, or otherwise changed variant.

#### Background removal

When evaluating background removal software, inspect edges against blue, light, and dark backgrounds for halos, stray pixels, and clipped details.


## References

- [AVIF browser support](https://caniuse.com/avif)
- [WebP browser support](https://caniuse.com/webp)
