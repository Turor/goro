# Visual-novel portrait backdrops

The visual-novel NPC dialog draws a backdrop inside each portrait frame, behind
the character sprites. It follows the map the player is on. Backdrops are
optional: with no art in the client data or built into the client, the
client draws a gradient derived from the theme's
`vn_dialog.frame_fill`, so a frame is never blank.

## Where the art goes

Client data (a loose file in the data directory, or an entry in a GRF such as
`translation.grf`), under:

```
data/texture/goro/vn_backdrop/<key>.png
```

`.jpg` is also read when there is no `.png` for a key. Lowercase file names.
Files are opaque artwork: transparency is not keyed (magenta stays magenta), and
width and height must each be 4096 pixels or less.

In a GRF the path uses backslashes like every other entry:
`data\texture\goro\vn_backdrop\prontera.png`.

## Which file a map uses

For the current map the client tries, in order, and stops at the first file that
exists:

1. the exact map name, for example `prt_in.png`, `prt_fild08.png`
2. the map's group, for example `prontera.png`, `field.png`, `dungeon.png`
3. `default.png`

The client data is searched first for the whole chain: loose files in the data
directory, local GRFs and files streamed from the asset server all count. Only
when none of the three keys exists in the client data does the client try the
backdrops built into it, along the same chain (exact map, group, default). So
any backdrop in the client data overrides the built-in art, even a data
`default.png` for a map whose group has built-in art. When neither has art, the
generated gradient is drawn.

## Built-in backdrops

The client ships six backdrops, compiled in from `ui/vn_backdrop/`:
`default.jpg`, `prontera.jpg`, `payon.jpg`, `geffen.jpg`, `dungeon.jpg` and
`field.jpg`, each 1024 x 576. They are used when the client data has no
backdrop for the map, so a fresh install shows painted art instead of the
gradient without any download. To replace one, put a file with the same key in
the client data as described above.

The built-in art is output of FLUX.3 Image Klein, generated locally, and is
provided under the FLUX Kommunity License. See `CREDITS.md`.

Groups come from a table in `ui/vn_backdrop.go` (`vnBackdropGroupRules`),
matching the lowercase map name against patterns, first match wins. Map-type
patterns come before towns, so `gef_dun00` is a dungeon and `prt_fild08` is a
field, not Geffen or Prontera.

| Group key (file name) | Maps |
|---|---|
| `dungeon` | `*_dun*`, `*_sewb*`, `gl_*`, `moc_pryd*`, `anthell*`, `orcsdun*`, `abyss_*`, `tha_t*`, `treasure*`, `juperos_*`, `thor_v*`, `odin_tem*`, `izlu2dun` |
| `field` | `*_fild*`, `*_field*` |
| `prontera` | `prontera`, `prt_*` |
| `payon` | `payon`, `pay_*` |
| `geffen` | `geffen`, `gef_*` |
| `morocc` | `morocc`, `moc_*` |
| `alberta` | `alberta`, `alb_*` |
| `izlude` | `izlude*` |
| `aldebaran` | `aldebaran`, `alde_*` |
| `comodo` | `comodo`, `cmd_*` |
| `yuno` | `yuno*` |
| `lutie` | `xmas*` |
| `einbroch` | `einbroch`, `einbech`, `ein_*` |
| `lighthalzen` | `lighthalzen`, `lhz_*` |
| `hugel` | `hugel`, `hu_*` |
| `rachel` | `rachel`, `ra_*` |
| `veins` | `veins`, `ve_*` |
| `umbala` | `umbala`, `um_*` |
| `amatsu` | `amatsu`, `ama_*` |
| `gonryun` | `gonryun`, `gon_*` |
| `louyang` | `louyang`, `lou_*` |
| `ayothaya` | `ayothaya`, `ayo_*` |
| `niflheim` | `niflheim`, `nif_*` |
| `jawaii` | `jawaii*` |
| `brasilis` | `brasilis`, `bra_*` |
| `dicastes` | `dicastes*`, `dic_*` |
| `moscovia` | `moscovia`, `mosk_*` |
| `dewata` | `dewata`, `dew_*` |
| `eclage` | `eclage*`, `ecl_*` |
| `default` | every other map (and any group with no file) |

To add a town or a map type, add a line to `vnBackdropGroupRules` and a row
above; `TestVNBackdropDocNamesEveryGroup` fails if a group is missing here.

## Sizes

Each frame is a square of about 110 to 200 pixels on screen, depending on the
window height. The art is scaled to cover the square (cropped, never
stretched), and the scene is shown through a vignette and a darkening gradient,
so keep the subject away from the edges and the bottom.

| Use | Size | Notes |
|---|---|---|
| Recommended | 1024 x 576 (16:9) | The player frame shows the left of the image and the NPC frame the right, so it reads as one scene across both frames. Keep the left and right thirds interesting. |
| Also fine | 512 x 512 (square) | Both frames show the same crop. |
| Minimum | 256 x 256 | Smaller looks soft on high-DPI screens. |
| Maximum | 4096 x 4096 | Larger files load slower and are downscaled anyway. |

PNG for flat painted art, JPG for photographic scenes.

## Tokens

In `ui-layout.ini`, section `[vn_dialog]` (see `ui-layout.default.ini`):

| Key | Default | Meaning |
|---|---|---|
| `backdrop_enabled` | 1 | 0 returns to the flat `frame_fill` square. |
| `backdrop_overlay` | 0.35 | Strength of the gradient that darkens the lower part of every backdrop (art or fallback) so the sprite stands out. 0 turns it off. |
| `backdrop_vignette` | 0.25 | Strength of the edge darkening. 0 turns it off. |
| `backdrop_fallback_light` | 0.10 | No-art gradient: how far the top is lightened from `frame_fill`. |
| `backdrop_fallback_dark` | 0.22 | No-art gradient: how far the bottom is darkened from `frame_fill`. |

The shade colour of the overlay and vignette is `frame_fill` darkened, so the
effect follows the theme.

## Notes

- Lookups are cached for the life of the client, including "no file", so
  restart the client after dropping in new art.
- A packed GRF streamed from the server is searched too (exact path only), so
  art can ship in a custom GRF overlay such as `translation.grf` (see
  docs/turoran-data.md) with no
  client change.
- Add `default.png` first: it covers every map until the specific art exists.
  Remember that a data `default.png` also hides the built-in art of every
  group.
