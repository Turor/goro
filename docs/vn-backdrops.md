# Visual-novel portrait backdrops

The visual-novel NPC dialog draws a backdrop inside each portrait frame, behind
the character sprites. The backdrop is generated at run time from the active UI
theme: there is no artwork and no per-map lookup, so every map and every theme
gets a backdrop that matches the rest of the UI.

It is built in layers:

1. A vertical **gradient** from `backdrop_gradient_top` to
   `backdrop_gradient_bottom`. By default these are the theme's `panel_alt`
   colour and `panel_alt` darkened, so light themes get a pale gradient and
   dark themes a dark one.
2. A subtle repeating **pattern** (`backdrop_pattern`) drawn over the gradient in
   `backdrop_pattern_color` (the theme's `accent` by default) at low strength.
3. A **vignette** that darkens the frame edges and an **overlay** that darkens
   the lower part of the frame, so the sprite standing there stays readable.

The frame fill (`frame_fill`) is still painted under the backdrop and is what
shows when `backdrop_enabled = 0`.

## Patterns

| `backdrop_pattern` | Look |
|---|---|
| `lattice` (default) | Two sets of crossed diagonal hairlines: a diamond lattice. |
| `lines` | Diagonal hairlines. |
| `dots` | Staggered dots. |
| `none` | Gradient only. |

Any other value draws no pattern. `backdrop_pattern_scale` is the size in pixels
of one repeat (default 14), and `backdrop_pattern_alpha` is how strongly the
pattern shows over the gradient (default 0.22; 0 hides it).

## Tokens

In `ui-layout.ini`, section `[vn_dialog]` (see `ui-layout.default.ini`):

| Key | Default | Meaning |
|---|---|---|
| `backdrop_enabled` | 1 | 0 returns to the flat `frame_fill` square. |
| `backdrop_gradient_top` | `@panel_alt` | Gradient colour at the top of the frame. |
| `backdrop_gradient_bottom` | `@panel_alt darken(10%)` | Gradient colour at the bottom of the frame. |
| `backdrop_pattern` | `lattice` | `none`, `lines`, `dots` or `lattice`. |
| `backdrop_pattern_color` | `@accent` | Colour of the pattern. Its own alpha scales the pattern too. |
| `backdrop_pattern_alpha` | 0.22 | Pattern strength, 0 to 1. |
| `backdrop_pattern_scale` | 14 | Pattern repeat size in pixels, 4 to 96. |
| `backdrop_overlay` | 0.35 | Strength of the gradient that darkens the lower part of the backdrop. 0 turns it off. |
| `backdrop_vignette` | 0.25 | Strength of the edge darkening. 0 turns it off. |

The colours are palette references like every other theme colour, so a theme
file only has to set its `[palette]`; a theme can also override any token above
under `[vn_dialog]`. The shade colour of the overlay and vignette is the
gradient's bottom colour darkened.

### Retired tokens

`backdrop_fallback_light` and `backdrop_fallback_dark` (how far the old
no-art gradient was lightened and darkened from `frame_fill`) are replaced by
`backdrop_gradient_top` and `backdrop_gradient_bottom`. They are still read so
existing `ui-layout.ini` files load without warnings, but they do nothing.

The painted per-map backdrops, the `data/texture/goro/vn_backdrop/` override and
the map-to-group rules from earlier builds are gone: a file in that folder is no
longer read.

## Notes

- The image is generated once per frame size and set of theme values, and
  cached; it is not redrawn each frame. Switching theme or editing a token
  generates a new image the next time the dialog opens, and switching back
  reuses the cached one.
- The gradient and pattern follow whichever theme is active, including user
  themes, with no extra files.
