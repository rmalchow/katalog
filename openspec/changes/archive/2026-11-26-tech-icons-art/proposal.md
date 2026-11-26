## Why

The owner looked at the Language filter and asked "where's the beaver?": Simple Icons only has Go's "GO"
speed-lines wordmark, while Go programmers recognise Go by its mascot, the gopher (designed by Renée French).
The `tech-icons` change only allowed single-colour Simple Icons logos, recoloured to the text colour when the brand
colour lacks contrast. A multi-colour illustration like the gopher cannot follow that rule: painting it in one fill
colour would turn it into an unrecognisable silhouette.

## What Changes

- The technology registry (`frontend/projects/shared/src/kit/tech/registry.ts`) gains a third kind of entry next to
  Simple Icons logos and lucide glyphs: **vendored artwork** — an SVG we keep in the repository
  (`kit/tech/custom/go-gopher.ts`) together with its source and licences. It is drawn in its own colours, and the
  contrast rule ("brand colour only at 3:1 or better, else text colour") does not apply to it.
- `go` (and its alias `golang`) now shows the colour gopher from the devicon project
  (`icons/go/go-original.svg`, devicon v2.16.0, MIT), instead of the Simple Icons wordmark, which is no longer
  bundled. The gopher artwork itself is © Renée French, CC BY 4.0 (go.dev/blog/gopher), so `/legal/logos` credits
  both: "Go gopher by Renée French, CC BY 4.0; icon from devicon (MIT)".
- The option labels in `kt-combobox` get a gap between icon and text, and the icon box grows to 1.25em so labels line
  up — styling only, no spec text.

Rejected: recolouring the gopher to one colour (loses what makes it recognisable); drawing our own gopher (more work,
same licence obligation, worse result); keeping the wordmark (the owner asked for the gopher).

## Capabilities

### Modified Capabilities
- `web-app`: "Technology icons" allows vendored multi-colour artwork with its own credits; the contrast scenario
  moves from Go to Groovy, which behaves the same way (text colour in light, brand colour in dark).

## Impact

Frontend only: `kit/tech/registry.ts`, `kit/tech/tech-icon.ts`, `kit/tech/custom/go-gopher.ts`,
`kit/data/combobox.ts`, `www/pages/legal-logos`, `/_kit` table, and their specs.
