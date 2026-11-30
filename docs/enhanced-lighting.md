# Enhanced lighting

Enhanced lighting (`enhanced_lighting = true` in `[render]`, `--enhanced-lighting`,
or the settings window checkbox) replaces the classic lightmap shading of the
world with GPU lighting ported from [Korangar](https://github.com/vE5li/korangar).
With it off (Classic) the renderer draws exactly what it drew before.

## What Enhanced draws

- **Sun and ambient** from the map RSW, summed in linear light: textures are
  decoded from sRGB in the shader, light colours are uploaded already linear,
  and the result is encoded back to sRGB.
- **Sun shadows**: three cascades of 2048² depth maps (nearest about 10 tiles
  across, then 28 and 64), texel-snapped so they do not shimmer, sampled with
  a normal-offset 3×3 PCF. Shadow casters are batched into packed
  position-only draws.
- **Point lights** from the RSW, binned into 16 px screen tiles (up to 32
  lights per tile). A compute pass bins them on the GPU; if the device has no
  usable compute pipeline the CPU fills the same tile texture.
- **Transparency**: world alpha that does not write depth (water) is drawn
  with weighted blended order-independent transparency and resolved in one
  fullscreen pass. Devices without independent blending or the WebGPU texture
  formats, and MSAA, keep the ordered alpha path.

## Fallbacks

Every Enhanced feature has a path that works on the GLES backend: GPU light
binning falls back to CPU binning, and WBOIT falls back to ordered alpha. The
lighting uniform stays under the 16 KiB GLES uniform-block minimum.

## Diagnostics

| Variable | Effect |
|---|---|
| `GORO_LIGHT_DEBUG=1` | Light-tile heatmap and a light count overlay. |
| `GORO_LIGHT_CULL=cpu` | Bin point lights on the CPU instead of the compute pass. |

## Cost

Enhanced is meant for a discrete GPU. The cascaded shadow pass and the PCF
lookups are the largest cost; on a software rasteriser (lavapipe) a scene
that draws in about 7 ms in Classic takes about 17–27 ms in Enhanced.

## Lighting model

Enhanced uses Korangar's lighting model. No light is baked into vertex colours on the
CPU: the ground, models and sprites keep their texture and map colours, and
the GPU applies `saturate(ambient + sun * N.L * shadow + point lights)` once,
in linear light. The sun direction follows Korangar (`lighting.rs`). As in
Korangar, the GND lightmaps (the hand-painted shade and glows) are not used,
so caves and dungeons rely on their RSW lights.

- Sprites are lit as upright cylinders facing the camera, receive the sun
  shadow at a point just above the ground, and do not cast billboard
  shadows.
- Point lights use Korangar's falloff, `(1 - (d/r)^2)^2`, at intensity 10.

The old `korangar_lighting` setting and `--korangar-lighting` flag are
accepted and ignored.

## Starlight nights

At night (the server's night, or Soul Link) Enhanced draws a stylised
moonlit world instead of halving the sun: a cool blue-silver moon from the
sun's direction, a raised moonlit ambient so the world stays readable,
lamps 1.5x brighter, and a colour grade that lifts shadows toward blue and
keeps lamp-lit pixels warm. `starlight_night = false` (`--starlight-night=false`,
or the settings checkbox) keeps the plain dimmed night. The offline preview
can start at night with `GORO_PREVIEW_NIGHT=1`. Caves and dungeons, whose sun is
already dim, keep their day look at night, as with the plain night.
