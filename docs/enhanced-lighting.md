# Enhanced lighting

Enhanced lighting (`enhanced_lighting = true` in `[render]`, `--enhanced-lighting`,
or the settings window checkbox) replaces the classic lightmap shading of the
world with GPU lighting ported from [Korangar](https://github.com/vE5li/korangar).
With it off (Classic) the renderer draws exactly what it drew before.

## What Enhanced draws

- **Sun and ambient** from the map RSW, summed in linear light: textures are
  decoded from sRGB in the shader, light colours are uploaded already linear,
  and the result is encoded back to sRGB.
- **Sun and moon shadows**: three cascades of 2048² depth maps (nearest about
  10 tiles across, then 28 and 64), texel-snapped so they do not shimmer,
  sampled with a normal-offset 3×3 PCF. Shadow casters (RSM models, terrain,
  and actor billboards) are batched into packed position-only draws. A
  **shadow quality** setting (`shadow_quality` in `[render]`,
  `--shadow-quality`, or the settings dropdown) chooses off (no shadow pass),
  low (one mid-range cascade), or high (all three). Classic ignores it.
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
in linear light. The sun direction follows Korangar (`lighting.rs`). The GND
lightmaps' baked shade is not used (Korangar uses none of the lightmap); only
their lamp colour comes back, as the lightmap glow below.

- Sprites are lit as upright cylinders facing the camera. The sun wraps
  around them (half Lambert) and they never drop below 72% of white in full
  light, so a character looks close to its Classic colours and stays
  readable in caves. They receive the sun or moon shadow at their feet and
  along the billboard, both moved toward the light so their own caster card
  does not darken them. In an object's shadow the floor falls to 48% of
  white so the character visibly darkens.
- Sprites cast the sun shadow, as Korangar entities do. The Classic drop
  shadow (the ellipse under the feet) is drawn only in Classic. Enhanced
  leaves it off, because the real-time sun shadow already grounds the
  sprite.
- Point lights use Korangar's falloff, `(1 - (d/r)^2)^2`, at intensity 10.
  Maps that use their RSW lights as dense decorative fill get a per-map
  scale (`game/map/lamp_scale.go`): Comodo's 393 lights run at 0.1 by day
  and 0.2 at night, easing between the two over 2 s when night starts or
  ends. With the lightmap glow its day reads 123 mean grey at 188,160
  (Classic 109) and its night 191 (Classic 106). No general rule singled those maps out: the baked lightmap glow is
  about 0.17 of the intensity-10 sum on every lit map, and light-density
  measures rank the sewers, which are darker than Classic, above Comodo.
- Lightmap glow: Enhanced adds 0.3 of the GND lightmap colour, the lamp
  glow Classic bakes into the ground, on top of its own lighting. Colour
  only; the baked shadows stay out. Korangar adds none. It shows where maps
  have RSW lights (dungeons, lit towns); maps without lights bake no colour
  and are unchanged. Sprites get the same glow: each GND cell's mean
  lightmap colour goes into a small per-map texture, sampled with a bilinear
  blend at the sprite's feet, so an actor walking past a torch warms up
  smoothly. It only adds colour: the 72% floor and the drop shadow stay.
  `GORO_DEV_LIGHTMAP_GLOW` overrides the strength for development (0 turns
  it off, ground and sprites).

The old `korangar_lighting` setting and `--korangar-lighting` flag are
accepted and ignored.

## Water

Enhanced uses Korangar's water (its `forward/wave.slang` pass), driven by
the map's RSW water block or, on GND 1.8/1.9 maps, the 2025 multi-water
planes. Classic is unchanged: a retained mesh with a static wave baked in
and a scrolling, cycling texture.

- Wave height, speed and pitch move in the vertex shader, with analytic
  normals. The texture cycles through the 32 water frames at the map's
  animation speed.
- Texture repeat is 4 cells, or 16 for water types 4 and 6, as in
  Korangar. Opacity is 144/255, or fully opaque for types 4 and 6.
- Lighting is Korangar's water term: `albedo * (ambient + sun · N·L)`.
  Water does not receive point lights, sun shadows, or the lightmap glow.
  It still goes through WBOIT and the scene fog (and starlight grading at
  night).

Korangar's water has no reflection, no specular highlight, and no
depth-based tint; Enhanced does not invent them.

## Day and night

Enhanced derives a continuous time of day from the same clock as the
server's night flag (a 1-hour game day, half day and half night). The map
RSW longitude and latitude are noon. From there the sun travels east to
west, peaking at that noon orientation. Sun intensity and ambient follow a
smooth elevation curve: they stay high around noon, dim through late
afternoon into dusk, and rise again at dawn, with no step when the night
flag flips (the clock eases to sunset or sunrise over a few seconds). Near
the horizon the light warms: a strong red at sunrise that fades to the
map's noon colour by mid-morning, and a slightly purple orange at dusk, so
the two twilights stay distinct. The moon travels a similar arc at night at
one fifth of the noon sun's brightness, and only one of the two casts
shadows at a time, crossfading at the horizon. Indoor and already-dim maps
stay at noon. Classic keeps the static RSW sun and the binary night cap.

The offline preview can pin the clock with
`GORO_PREVIEW_TOD=predawn|sunrise|morning|noon|afternoon|dusk|early-night|night`
or a 0–1 phase.

## Starlight nights

At night (the server's night, or Soul Link) Enhanced draws a stylised
moonlit world instead of halving the sun: a cool blue-silver moon from the
sun's direction, a raised moonlit ambient so the world stays readable, and
glowing lamps. There is no haze. Lamps are 1.5x brighter, their light adds
on top of the moonlight (rolling off toward 1.15x white) instead of
saturating, every
surface near a lamp gets a soft halo in its colour, bright pixels roll off
toward white instead of clipping, and bloom is on for the
night even when the bloom setting is off. A gentle grade leans colour toward
moonlight and keeps lamp-lit pixels warm. `starlight_night = false` (`--starlight-night=false`,
or the settings checkbox) keeps the plain dimmed night. The offline preview
can start at night with `GORO_PREVIEW_NIGHT=1`. Caves and dungeons, whose sun is
already dim, keep their day look at night, as with the plain night.
