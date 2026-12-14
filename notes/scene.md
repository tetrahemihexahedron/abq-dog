# Balloon scene

Plans and requirements for the balloon scene on the landing page, constructed by combining a sky-and-mountain background with a changing selection of hot-air-balloon cutouts.

## Scene architecture

- Keep image preparation, asset selection, scene composition, and presentation separate. These notes are primarily about **scene composition** in the package `internal\scene`.
- Render layered HTML: a decorative background and absolutely positioned balloon images. Go composes the scene and renders the markup; CSS controls display geometry and stacking.
- A 'layout' consists of asset-independent ordered 'slots' in a reference-pixel frame. Each slot fixes the subject's visible top-left and visible height; its visible width depends on the assigned image. Fixed portrait and landscape layouts and their corresponding backgrounds will be supplied.
- When the page is visited, an ordered collection of balloon assets is selected from the database. Landscape and portrait layouts are composed from the same ordered asset selection. Background and balloon geometry scale together within each layout.

## Assets

- Fixed backgrounds: `public/images/backgrounds/`, served at `/static/images/backgrounds/`.
- Published cutouts: `data/media/balloons/<balloon-id>/w<width>.<extension>`, served at `/media/balloons/<balloon-id>/w<width>.<extension>`.
- Original uploads and intermediate/generated working files remain private, outside the public roots.

All delivery variants of a balloon are grouped under the same balloon ID used for its generation attempt and private files. See [file_storage.md](file_storage.md) for the file layout. The width is the file's actual intrinsic canvas width in pixels, not its visible subject height or intended CSS display size.

## Metadata

Resolve each selected balloon to one reference variant for composition and fallback rendering. For each selected balloon, an `Asset` records data retrieved from the database:

- `ID`: the balloon ID, shared by its generation record, private files, and all delivery variants; not an additional asset identifier.
- `Path`: the chosen reference variant's path relative to the public-media root, such as `balloons/k7m2x9p4wa/w640.webp`.
- `Alt`: descriptive, asset-level alt text, independent of placement.
- `Canvas`: the reference variant's full intrinsic width and height in pixels, including transparent margins.
- `VisibleBox`: the measured visible bounds within that canvas, as integer `Left`, `Top`, `Width`, and `Height` in intrinsic pixels.

`Path`, `Canvas`, and `VisibleBox` must describe the same reference variant. The full variant list, formats, content hashes, and alternative delivery sources are not composition inputs; variant selection and URL construction happen outside the scene package.

Visible bounds are the bounding rectangle of pixels with **alpha > 8** on the 0–255 scale. Coordinates are zero-based intrinsic image pixels; right and bottom edges are exclusive (`left + width`, `top + height`). This rectangle includes transparent gaps within the silhouette and is a conservative spacing aid, not a collision mask.

Composition does not open images, calculate hashes, or rescan alpha on page requests. Validate asset identifiers, safe storage-relative paths, and metadata when ingesting/loading assets.

## Go composition contract

The reusable geometry and composition code will live in `internal/scene/`, with focused tests alongside it. Keep database selection and HTML/URL conversion outside this package.

```go
type IntSize struct {
    Width, Height int
}

type IntBox struct {
    Left, Top, Width, Height int
}

type Box struct {
    Left, Top, Width, Height float64
}

type Asset struct {
    ID         string
    Path       string
    Alt        string
    Canvas     IntSize
    VisibleBox IntBox
}

type Slot struct {
    Left, Top     float64
    VisibleHeight float64
    ZIndex        int
}

type Layout struct {
    BackgroundURL string
    Canvas        IntSize
    UsableBox     Box
    Slots         []Slot
}

type PlacedAsset struct {
    AssetID string
    Path    string
    Alt     string
    Box     Box
    ZIndex  int
}

type Scene struct {
    BackgroundURL string
    Canvas        IntSize
    PlacedAssets  []PlacedAsset
}

func Compose(assets []Asset, layout Layout) (Scene, error)
```

`Asset.Canvas` and `VisibleBox` use intrinsic image pixels. `Layout.Canvas` is the integer reference-frame size; slots and placed boxes use floating-point reference CSS pixels relative to its top-left. `PlacedAsset.Box` describes the **full image canvas**, including transparent margins.

### Ordering, validation, and errors

- Assign the first `min(len(assets), len(layout.Slots))` pairs. Ignore excess entries, including invalid unused tail entries. No assets or no slots produces a background-only scene.
- Preserve slice order. Slots are ordered by **fill priority**, so prominent passengers appear in sparse scenes. Visible heights need not decrease with fill order. Fill priority is independent of draw order; larger `ZIndex` values draw in front. Compose does not sort or skip invalid entries.
- The same asset can occur more than once. Slice index identifies an occurrence and pairs it across layouts; no instance IDs are required.
- Always require a positive frame size and non-empty background URL. Used assets require positive canvas and visible dimensions, with visible bounds inside the canvas. Used slot positions must be finite, visible heights positive and finite, and computed boxes finite with positive dimensions.
- An invalid used entry returns an identifying error and no partial scene. Neither input is mutated. Handle composition errors before rendering.
- `UsableBox` is an authoring guide, not a runtime containment constraint. Compose does not move or reject valid geometry for overlapping another balloon or extending outside the preferred region or scene frame. Negative positions and transparent margins outside the frame are allowed.

### Placement arithmetic

Scale from visible height, then compensate for transparent-margin offsets:

```go
scale := slot.VisibleHeight / float64(asset.VisibleBox.Height)
box := Box{
    Left:   slot.Left - float64(asset.VisibleBox.Left)*scale,
    Top:    slot.Top - float64(asset.VisibleBox.Top)*scale,
    Width:  float64(asset.Canvas.Width) * scale,
    Height: float64(asset.Canvas.Height) * scale,
}
```

Visible width is `float64(asset.VisibleBox.Width) * scale`. The visible left, top, and bottom edges stay fixed for a slot when its assigned asset changes; width varies.

## Responsive composition and rendering

### Layouts and framing

Landscape and portrait presets will be supplied, each scaled proportionally to the **scene container**, including constraints from page padding or columns. Each layout supplies its reference frame, background, preferred balloon region, and fill-ordered slots. Some balloon overlap and clipping at the scene edges are expected and acceptable.

Prepared backgrounds must match their frames' aspect ratios. Background and cutouts share the same reference coordinates: preserve their framing and scale together without stretching or independently cropping the background.

Choose delivery dimensions after the scene region is defined. Backgrounds can often tolerate lower resolution or more compression than foreground dogs and baskets; test the combined scene, including smooth skies for banding, rather than judging each layer only at full-size magnification.

Choose the breakpoint visually where the landscape layout loses useful foreground readability or spacing. Within each layout, scale positions and sizes together; independent minimum-size clamps can introduce overlap. Cap and center the scene on very wide pages, and allow normal vertical scrolling on short screens.

### Pairing placements and building the view

1. Select one ordered asset slice and call `Compose` separately for each layout. Layouts may have different slot counts; each displays a prefix of that same selection, without independent reshuffling.
2. Build `max(len(landscape.PlacedAssets), len(portrait.PlacedAssets))` balloon views. Pair by slice index, including repeated assets. Each view represents one occurrence, with shared source/alt text and separate landscape/portrait geometry, ZIndex, and presence flags.
3. Convert each full image box to percentages of **its own frame**, using floating-point arithmetic:
   - `left = 100 * box.Left / frame.Width`
   - `top = 100 * box.Top / frame.Height`
   - `width = 100 * box.Width / frame.Width`
   - `height = 100 * box.Height / frame.Height`
4. Preserve offsets and out-of-frame values; do not clamp or normalize only visible bounds. Construct media URLs in presentation, and include each frame's dimensions and background URL. Background-only scenes still provide their frame and background.

### HTML and CSS

Use one `<img>` per occurrence used by either layout. Emit each layout's geometry, stacking, and visibility through inline CSS custom properties. Use a separate wrapper with `container-type: inline-size` and a named container query so switching follows available container width, not assumed viewport width.

Switch frame aspect ratio, background, image geometry, visibility, and ZIndex together. The scene is relatively positioned with `width: 100%`, `aspect-ratio`, and `overflow: hidden`; balloons are absolutely positioned. The aspect ratio reserves height before images load. `background-size: 100% 100%` is appropriate only when the prepared background and frame have matching aspect ratios.

Give the scene a local stacking context with `isolation: isolate`. Keep the decorative background behind all balloons, including those with negative `ZIndex` values.

Use numeric view fields and normal Go `html/template` escaping, with application-controlled background URLs. Do not mark arbitrary CSS strings as trusted. Provide descriptive asset-level alt text, keep the background decorative, and hide occurrences absent from the active layout with `display: none`. Hidden images leave the accessibility tree but may still download.

Use the reference variant's path for the fallback `src`. Presentation can provide `srcset` and `sizes` for resolution choices and a `<picture>` wrapper for format alternatives, retaining one `<img>` per occurrence. Responsive image delivery is separate from responsive composition.

Choose cutout resolutions by visible subject height, including canopy, passenger, and basket: native visible height should cover displayed CSS visible height multiplied by device pixel ratio. A large transparent canvas or an upscaled derivative does not establish sufficient native detail. See [images.md](images.md) for derivative preparation; presentation chooses source sizes and formats.
