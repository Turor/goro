package render

const screenShaderWGSL = `
struct Uniforms {
	screen: vec2<f32>,
	padding: vec2<f32>,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var tex_sampler: sampler;
@group(0) @binding(2) var tex: texture_2d<f32>;

struct VertexInput {
	@location(0) pos: vec2<f32>,
	@location(1) uv: vec2<f32>,
	@location(2) color: vec4<f32>,
}

struct VertexOutput {
	@builtin(position) clip: vec4<f32>,
	@location(0) uv: vec2<f32>,
	@location(1) color: vec4<f32>,
}

@vertex
fn vs_main(input: VertexInput) -> VertexOutput {
	var out: VertexOutput;
	let x = (input.pos.x / uniforms.screen.x) * 2.0 - 1.0;
	let y = 1.0 - (input.pos.y / uniforms.screen.y) * 2.0;
	out.clip = vec4<f32>(x, y, 0.0, 1.0);
	out.uv = input.uv;
	out.color = input.color;
	return out;
}

@fragment
fn fs_main(input: VertexOutput) -> @location(0) vec4<f32> {
	let color = textureSample(tex, tex_sampler, input.uv) * input.color;
	if (color.a < 0.01) {
		discard;
	}
	return color;
}
`

const worldFogShaderWGSL = `
fn fog_visibility(depth: f32, near: f32, far: f32) -> f32 {
	let visibility = clamp((far - depth) / max(far - near, 0.000001), 0.0, 1.0);
	return floor(visibility * 255.0) / 255.0;
}
`

// lightingShaderWGSL is the enhanced-light uniform shared by world and sprite
// shaders. sun_dir.w is 0 when enhanced lighting is off, and the shade then
// matches the lightmap-only (or unlit sprite) path. When it is on, fragments
// multiply by saturate(ambient + sun·N·visibility + points) and ignore the
// baked lightmap. As in Korangar (E2), the sum and the multiply happen in
// linear colour: ambient, sun and light colours are uploaded linear, the
// texture is decoded from sRGB, and the result is encoded back for the
// (non-sRGB) target. Sun
// visibility is a 3×3 PCF of the cascaded shadow maps. Sprites pass
// receive_shadow false so they are not darkened by the billboard depth they
// cast. Ambient is shadow_params.zw and sun_color.w.
const lightingShaderWGSL = `
struct PointLightGPU {
	pos_range: vec4<f32>,
	color_intensity: vec4<f32>,
}

struct LightingUniforms {
	sun_dir: vec4<f32>,
	sun_color: vec4<f32>,
	screen_tile: vec4<f32>,
	shadow_rows: array<vec4<f32>, 12>,
	shadow_params: vec4<f32>,
	shadow_cascade: vec4<f32>,
	debug: vec4<f32>,
	lights: array<vec4<f32>, 128>,
}

@group(0) @binding(5) var<uniform> lighting: LightingUniforms;
// Sun shadow cascades, nearest first (shadow_cascades.go).
@group(0) @binding(6) var shadow_map: texture_depth_2d;
@group(0) @binding(8) var shadow_map1: texture_depth_2d;
@group(0) @binding(9) var shadow_map2: texture_depth_2d;
// Per-tile light lists (light_cull.wgsl or the CPU): LIGHT_TILE_TEXELS
// texels per tile across, the count then four 8-bit light indices each.
@group(0) @binding(7) var light_tiles: texture_2d<u32>;

const LIGHT_TILE_TEXELS: u32 = 9u;
const MAX_LIGHTS_PER_TILE: u32 = 32u;

// Each light is two vec4s: position + range, then color + intensity.
fn light_at(index: u32) -> PointLightGPU {
	return PointLightGPU(lighting.lights[index * 2u], lighting.lights[index * 2u + 1u]);
}

fn tile_texel(tile: u32, texel: u32) -> u32 {
	let tiles_x = max(u32(lighting.screen_tile.z), 1u);
	let x = (tile % tiles_x) * LIGHT_TILE_TEXELS + texel;
	return textureLoad(light_tiles, vec2<i32>(i32(x), i32(tile / tiles_x)), 0).x;
}

fn tile_count_at(tile: u32) -> u32 {
	return tile_texel(tile, 0u);
}

fn tile_index_at(tile: u32, slot: u32) -> u32 {
	let word = tile_texel(tile, 1u + slot / 4u);
	return (word >> ((slot % 4u) * 8u)) & 255u;
}

fn framebuffer_tile(pixel: vec2<f32>) -> u32 {
	let tiles = max(lighting.screen_tile.zw, vec2<f32>(1.0));
	let screen = max(lighting.screen_tile.xy, vec2<f32>(1.0));
	let tx = min(u32(pixel.x / screen.x * tiles.x), u32(tiles.x) - 1u);
	let ty = min(u32(pixel.y / screen.y * tiles.y), u32(tiles.y) - 1u);
	return ty * u32(tiles.x) + tx;
}

// light_debug_tint is the light tile heatmap: blue for one light, red at the
// per-tile cap, dimmed where a tile has none, with dark tile borders.
fn light_debug_tint(color: vec3<f32>, pixel: vec2<f32>) -> vec3<f32> {
	if (lighting.debug.x == 0.0) {
		return color;
	}
	let tiles = max(lighting.screen_tile.zw, vec2<f32>(1.0));
	let screen = max(lighting.screen_tile.xy, vec2<f32>(1.0));
	let count = f32(tile_count_at(framebuffer_tile(pixel)));
	var tint = color * 0.55;
	if (count > 0.0) {
		let heat = clamp((count - 1.0) / max(f32(MAX_LIGHTS_PER_TILE) - 1.0, 1.0), 0.0, 1.0);
		let hue = mix(vec3<f32>(0.1, 0.4, 1.0), vec3<f32>(1.0, 0.15, 0.05), heat);
		tint = mix(color, hue, 0.5);
	}
	let cell = fract(pixel / screen * tiles);
	let edge = min(min(cell.x, cell.y), min(1.0 - cell.x, 1.0 - cell.y));
	if (edge * min(screen.x / tiles.x, screen.y / tiles.y) < 1.0) {
		tint = tint * 0.5;
	}
	return tint;
}

// point_term takes a unit (or zero) normal. The squared distance rejects
// out-of-range pixels before any square root.
fn point_term(light: PointLightGPU, world_pos: vec3<f32>, unit_normal: vec3<f32>) -> vec3<f32> {
	let range = light.pos_range.w;
	let intensity = light.color_intensity.w;
	let to_light = light.pos_range.xyz - world_pos;
	let d2 = dot(to_light, to_light);
	if (range <= 0.0 || intensity <= 0.0 || d2 >= range * range || d2 <= 1e-12) {
		return vec3<f32>(0.0);
	}
	// Korangar calculate_attenuation (forward.slang): (1 - (d/r)^2)^2.
	let atten = clamp(1.0 - d2 / (range * range), 0.0, 1.0);
	let ndotl = max(dot(unit_normal, to_light) * inverseSqrt(d2), 0.0);
	return light.color_intensity.xyz * intensity * atten * atten * ndotl;
}

// SPRITE_POINT_GAIN scales the map-light intensity (typically 10, 15 on
// starlight nights) down for painted sprites so a character under a lamp is
// warmly lit without washing out. The cylinder normal is horizontal, so a
// strict N·L would ignore overhead street lamps; the wrap plus an upward
// lobe keeps those lights visible.
const SPRITE_POINT_GAIN: f32 = 0.055;

fn sprite_point_term(light: PointLightGPU, world_pos: vec3<f32>, unit_normal: vec3<f32>) -> vec3<f32> {
	let range = light.pos_range.w;
	let intensity = light.color_intensity.w;
	let to_light = light.pos_range.xyz - world_pos;
	let d2 = dot(to_light, to_light);
	if (range <= 0.0 || intensity <= 0.0 || d2 >= range * range || d2 <= 1e-12) {
		return vec3<f32>(0.0);
	}
	let atten = clamp(1.0 - d2 / (range * range), 0.0, 1.0);
	let dir = to_light * inverseSqrt(d2);
	let wrap = 0.5 + 0.5 * max(dot(unit_normal, dir), 0.0);
	let overhead = max(dir.y, 0.0);
	let lobe = mix(wrap, 1.0, overhead * 0.7);
	return light.color_intensity.xyz * intensity * atten * atten * lobe * SPRITE_POINT_GAIN;
}

// point_halo is this pixel's lamp glow on starlight nights: each light's
// colour by its falloff, whatever the surface faces, so lamps sit in a soft
// halo. tile_point_term fills it while it walks the tile.
var<private> point_halo: vec3<f32>;

fn point_glow(light: PointLightGPU, world_pos: vec3<f32>) -> vec3<f32> {
	let range = light.pos_range.w;
	let to_light = light.pos_range.xyz - world_pos;
	let d2 = dot(to_light, to_light);
	if (range <= 0.0 || light.color_intensity.w <= 0.0 || d2 >= range * range) {
		return vec3<f32>(0.0);
	}
	// A tighter falloff than the light itself: the halo hugs the lamp.
	let atten = 1.0 - d2 / (range * range);
	let a2 = atten * atten;
	return light.color_intensity.xyz * a2 * a2;
}

fn tile_point_term(world_pos: vec3<f32>, pixel: vec2<f32>, normal: vec3<f32>) -> vec3<f32> {
	// framebuffer_tile reads pixel.y / screen.y * tiles.y from the top row.
	let tile = framebuffer_tile(pixel);
	let count = min(tile_count_at(tile), MAX_LIGHTS_PER_TILE);
	var sum = vec3<f32>(0.0);
	point_halo = vec3<f32>(0.0);
	let glow = lighting.debug.w >= 0.5;
	if (count == 0u) {
		return sum;
	}
	let nlen = length(normal);
	var unit_normal = vec3<f32>(0.0);
	if (nlen > 0.000001) {
		unit_normal = normal / nlen;
	}
	var word = 0u;
	for (var slot = 0u; slot < MAX_LIGHTS_PER_TILE; slot++) {
		if (slot >= count) {
			break;
		}
		if (slot % 4u == 0u) {
			word = tile_texel(tile, 1u + slot / 4u);
		}
		let index = (word >> ((slot % 4u) * 8u)) & 255u;
		if (index < 64u) {
			let light = light_at(index);
			sum = sum + point_term(light, world_pos, unit_normal);
			if (glow) {
				point_halo = point_halo + point_glow(light, world_pos);
			}
		}
	}
	return sum;
}

fn tile_sprite_point_term(world_pos: vec3<f32>, pixel: vec2<f32>, normal: vec3<f32>) -> vec3<f32> {
	let tile = framebuffer_tile(pixel);
	let count = min(tile_count_at(tile), MAX_LIGHTS_PER_TILE);
	var sum = vec3<f32>(0.0);
	point_halo = vec3<f32>(0.0);
	let glow = lighting.debug.w >= 0.5;
	if (count == 0u) {
		return sum;
	}
	let nlen = length(normal);
	var unit_normal = vec3<f32>(0.0);
	if (nlen > 0.000001) {
		unit_normal = normal / nlen;
	}
	var word = 0u;
	for (var slot = 0u; slot < MAX_LIGHTS_PER_TILE; slot++) {
		if (slot >= count) {
			break;
		}
		if (slot % 4u == 0u) {
			word = tile_texel(tile, 1u + slot / 4u);
		}
		let index = (word >> ((slot % 4u) * 8u)) & 255u;
		if (index < 64u) {
			let light = light_at(index);
			sum = sum + sprite_point_term(light, world_pos, unit_normal);
			if (glow) {
				point_halo = point_halo + point_glow(light, world_pos);
			}
		}
	}
	return sum;
}

fn srgb_to_linear(c: vec3<f32>) -> vec3<f32> {
	let v = max(c, vec3<f32>(0.0));
	let hi = pow((v + vec3<f32>(0.055)) / 1.055, vec3<f32>(2.4));
	return select(hi, v / 12.92, v <= vec3<f32>(0.04045));
}

fn linear_to_srgb(c: vec3<f32>) -> vec3<f32> {
	let v = max(c, vec3<f32>(0.0));
	let hi = 1.055 * pow(v, vec3<f32>(1.0 / 2.4)) - vec3<f32>(0.055);
	return select(hi, v * 12.92, v <= vec3<f32>(0.0031308));
}

fn shadow_project(cascade: u32, p: vec3<f32>) -> vec4<f32> {
	let b = cascade * 4u;
	return lighting.shadow_rows[b] * p.x + lighting.shadow_rows[b + 1u] * p.y + lighting.shadow_rows[b + 2u] * p.z + lighting.shadow_rows[b + 3u];
}

fn shadow_depth(cascade: u32, texel: vec2<i32>) -> f32 {
	if (cascade == 0u) {
		return textureLoad(shadow_map, texel, 0);
	}
	if (cascade == 1u) {
		return textureLoad(shadow_map1, texel, 0);
	}
	return textureLoad(shadow_map2, texel, 0);
}

// shadow_visibility is the lit fraction of a 3×3 PCF in the nearest cascade
// that holds the receiver, which is pushed 1.5 texels along its normal first
// (normal-offset bias, as Korangar's directional shadow sampling).
fn shadow_visibility(world_pos: vec3<f32>, normal: vec3<f32>) -> f32 {
	let count = min(u32(lighting.shadow_cascade.w), 3u);
	let nlen = length(normal);
	var n = vec3<f32>(0.0);
	if (nlen > 0.000001) {
		n = normal / nlen;
	}
	let size = vec2<i32>(textureDimensions(shadow_map));
	let sizef = vec2<f32>(size);
	for (var cascade = 0u; cascade < 3u; cascade++) {
		if (cascade >= count) {
			break;
		}
		let lp = shadow_project(cascade, world_pos + n * (lighting.shadow_cascade[cascade] * 1.5));
		let ndc = lp.xyz / max(lp.w, 0.000001);
		if (abs(ndc.x) > 0.995 || abs(ndc.y) > 0.995 || ndc.z < 0.0 || ndc.z > 1.0) {
			continue;
		}
		// Clip y is up; texel rows run down.
		let base = vec2<i32>(vec2<f32>(ndc.x * 0.5 + 0.5, 0.5 - ndc.y * 0.5) * sizef);
		let receiver = ndc.z - lighting.shadow_params.y;
		var lit = 0.0;
		for (var dy = -1; dy <= 1; dy++) {
			for (var dx = -1; dx <= 1; dx++) {
				let texel = clamp(base + vec2<i32>(dx, dy), vec2<i32>(0), size - vec2<i32>(1));
				if (receiver <= shadow_depth(cascade, texel)) {
					lit = lit + 1.0;
				}
			}
		}
		return lit / 9.0;
	}
	return 1.0;
}

fn sun_ndotl(normal: vec3<f32>) -> f32 {
	let nlen = length(normal);
	let ray = lighting.sun_dir.xyz;
	let rlen = length(ray);
	if (nlen < 0.000001 || rlen < 0.000001) {
		return 0.0;
	}
	// sun_dir is the downward ray. Face the sun.
	return max(dot(normal / nlen, -ray / rlen), 0.0);
}

// night_grade is the starlight night (debug.w): a moonlit grade on the
// linear lit colour. Colour leans gently toward cool moonlight and bright
// lamp-lit pixels keep their warmth. There is no haze: the night reads
// through the moon and the lamps' glow (lit_color), not a lifted fog.
fn night_grade(c: vec3<f32>) -> vec3<f32> {
	if (lighting.debug.w < 0.5) {
		return c;
	}
	let luma = dot(c, vec3<f32>(0.2126, 0.7152, 0.0722));
	let moon = vec3<f32>(luma) * vec3<f32>(0.78, 0.90, 1.22);
	let warm = clamp((luma - 0.35) / 0.55, 0.0, 1.0);
	return mix(mix(c, moon, 0.2), c, warm);
}

// STARLIGHT_HALO is the most a lamp halo adds; STARLIGHT_LAMP_PEAK is the
// most moonlight plus lamp light multiplies a surface by. Both approach
// their limit softly, so towns full of overlapping lamps (Comodo) glow
// instead of washing out.
const STARLIGHT_HALO: f32 = 0.12;
const STARLIGHT_LAMP_PEAK: f32 = 1.15;

// light_shoulder keeps light below 0.8 as it is and rolls the rest off
// toward STARLIGHT_LAMP_PEAK.
fn light_shoulder(l: vec3<f32>) -> vec3<f32> {
	let knee = 0.8;
	let room = STARLIGHT_LAMP_PEAK - knee;
	let over = max(l - vec3<f32>(knee), vec3<f32>(0.0));
	return min(max(l, vec3<f32>(0.0)), vec3<f32>(knee)) + over / (vec3<f32>(1.0) + over / room);
}

fn soft_limit(x: vec3<f32>, limit: f32) -> vec3<f32> {
	let v = max(x, vec3<f32>(0.0));
	return v * limit / (v + vec3<f32>(limit));
}

// night_shoulder rolls bright night colour off above 0.8 toward white, per
// channel, so lamp-lit surfaces stay coloured.
fn night_shoulder(c: vec3<f32>) -> vec3<f32> {
	let over = max(c - vec3<f32>(0.8), vec3<f32>(0.0));
	return min(c, vec3<f32>(0.8)) + over / (vec3<f32>(1.0) + over / 0.2);
}

// lit_color combines a linear albedo with ambient + sun and the point
// lights, in sRGB. By day (and on plain nights) the sum saturates at one,
// as in Korangar. On starlight nights the lamps add on top of the moonlit
// colour, up to STARLIGHT_LAMP_PEAK, plus their halo.
fn lit_color(base: vec3<f32>, ambient_sun: vec3<f32>, points: vec3<f32>) -> vec3<f32> {
	let albedo = srgb_to_linear(base);
	if (lighting.debug.w >= 0.5) {
		let light = light_shoulder(clamp(ambient_sun, vec3<f32>(0.0), vec3<f32>(1.0)) + points);
		let lit = albedo * light + soft_limit(point_halo, STARLIGHT_HALO);
		return linear_to_srgb(night_shoulder(night_grade(lit)));
	}
	return linear_to_srgb(albedo * clamp(ambient_sun + points, vec3<f32>(0.0), vec3<f32>(1.0)));
}

fn enhanced_light(base: vec3<f32>, normal: vec3<f32>, world_pos: vec3<f32>, pixel: vec2<f32>, receive_shadow: bool) -> vec3<f32> {
	let ambient = vec3<f32>(lighting.shadow_params.z, lighting.shadow_params.w, lighting.sun_color.w);
	var visibility = 1.0;
	if (receive_shadow) {
		visibility = shadow_visibility(world_pos, normal);
	}
	let points = tile_point_term(world_pos, pixel, normal);
	return lit_color(base, ambient + lighting.sun_color.rgb * sun_ndotl(normal) * visibility, points);
}

// SPRITE_FLOOR is the least light a lit sprite gets, as a fraction of white
// tinted by the ambient colour: sprites are flat paintings and should read
// close to Classic in full light and stay readable in caves.
// SPRITE_SHADOW_FLOOR is the floor when the sprite stands in an object's
// shadow, low enough that the character visibly darkens.
const SPRITE_FLOOR: f32 = 0.72;
const SPRITE_SHADOW_FLOOR: f32 = 0.48;

// sprite_light is the Korangar entity model (debug.z): the sprite is an
// upright cylinder facing the camera. The sun wraps around it (half
// Lambert) so a lit character is near its painted colours, as in Classic.
// It samples the sun or moon shadow at the feet and along the billboard,
// both moved toward the light so the sprite's own caster card does not
// darken it. The darker of the two samples is used so a character standing
// in a building's shadow darkens as a whole, and a shadow falling across
// the body still shows on that part of the sprite.
fn sprite_light(base: vec3<f32>, normal: vec3<f32>, world_pos: vec3<f32>, pixel: vec2<f32>, feet: vec3<f32>) -> vec3<f32> {
	let ambient = vec3<f32>(lighting.shadow_params.z, lighting.shadow_params.w, lighting.sun_color.w);
	let ray = lighting.sun_dir.xyz;
	var toward_sun = vec3<f32>(0.0, 1.0, 0.0);
	if (length(ray) > 0.000001) {
		toward_sun = -normalize(ray);
	}
	let feet_vis = shadow_visibility(feet + vec3<f32>(0.0, 0.2, 0.0) + toward_sun * 0.6, vec3<f32>(0.0));
	let body_vis = shadow_visibility(world_pos + toward_sun * 0.6, vec3<f32>(0.0));
	let visibility = min(feet_vis, body_vis);
	let wrap = 0.5 + 0.5 * sun_ndotl(normal);
	let lit = ambient + lighting.sun_color.rgb * wrap * visibility;
	let tint = ambient / max(max(max(ambient.r, ambient.g), ambient.b), 0.000001);
	let floor_amt = mix(SPRITE_SHADOW_FLOOR, SPRITE_FLOOR, visibility);
	let floor_light = select(vec3<f32>(floor_amt), tint * floor_amt, max(max(ambient.r, ambient.g), ambient.b) > 0.000001);
	let points = tile_sprite_point_term(world_pos, pixel, normal);
	return lit_color(base, max(lit, floor_light), points);
}

// sprite_lightmap_glow is the lamp colour the GND lightmap bakes under a
// sprite's feet. light_tex holds one texel per GND cell (the cell's mean
// lightmap colour); a manual bilinear blend between cell centres keeps the
// glow smooth as the actor walks. It only adds colour: baked shadows never
// darken a sprite. Without a glow map light_tex is the black 1x1 neutral.
fn sprite_lightmap_glow(feet: vec3<f32>) -> vec3<f32> {
	if (lighting.debug.y <= 0.0) {
		return vec3<f32>(0.0);
	}
	let size = vec2<i32>(textureDimensions(light_tex));
	if (size.x < 2 || size.y < 2) {
		return vec3<f32>(0.0);
	}
	let p = feet.xz * 0.5 - vec2<f32>(0.5);
	let cell = floor(p);
	let f = clamp(p - cell, vec2<f32>(0.0), vec2<f32>(1.0));
	let last = size - vec2<i32>(1);
	let c0 = clamp(vec2<i32>(cell), vec2<i32>(0), last);
	let c1 = clamp(vec2<i32>(cell) + vec2<i32>(1), vec2<i32>(0), last);
	let a = textureLoad(light_tex, vec2<i32>(c0.x, c0.y), 0).rgb;
	let b = textureLoad(light_tex, vec2<i32>(c1.x, c0.y), 0).rgb;
	let c = textureLoad(light_tex, vec2<i32>(c0.x, c1.y), 0).rgb;
	let d = textureLoad(light_tex, vec2<i32>(c1.x, c1.y), 0).rgb;
	let glow = mix(mix(a, b, f.x), mix(c, d, f.x), f.y);
	return lighting.debug.y * clamp(glow, vec3<f32>(0.0), vec3<f32>(1.0));
}

// billboard_light picks the sprite lighting model.
fn billboard_light(base: vec3<f32>, normal: vec3<f32>, world_pos: vec3<f32>, sprite_normal: vec3<f32>, sprite_pos: vec3<f32>, pixel: vec2<f32>, feet: vec3<f32>) -> vec3<f32> {
	if (lighting.debug.z > 0.5) {
		return sprite_light(base, sprite_normal, world_pos, pixel, feet) + sprite_lightmap_glow(feet);
	}
	return enhanced_light(base, normal, world_pos, pixel, false);
}
`

// spriteCylinderWGSL is the Korangar entity normal (entity.slang): the
// camera direction flattened to the ground plane, turned by the horizontal
// position across the sprite.
const spriteCylinderWGSL = `
fn sprite_cylinder_normal(local_x: f32) -> vec3<f32> {
	var toward = -vec3<f32>(uniforms.c0[3], 0.0, uniforms.c2[3]);
	toward = toward / max(length(toward), 0.000001);
	let angle = local_x - 0.5;
	return vec3<f32>(toward.x * cos(angle) + toward.z * sin(angle), 0.0, -toward.x * sin(angle) + toward.z * cos(angle));
}
`

const modelShaderWGSL = `
struct ModelUniforms {
	model0: vec4<f32>,
	model1: vec4<f32>,
	model2: vec4<f32>,
	model3: vec4<f32>,
	uv_offset: vec4<f32>,
	// Korangar water (passes/forward/wave.slang): phase (deg), amplitude,
	// frequency (deg per cell), 1/texture_repeat. Repeat 0 is Classic.
	water_wave: vec4<f32>,
}

@group(1) @binding(0) var<uniform> model_uniforms: ModelUniforms;

fn model_point(pos: vec3<f32>) -> vec3<f32> {
	let p = model_uniforms.model0 * pos.x + model_uniforms.model1 * pos.y + model_uniforms.model2 * pos.z + model_uniforms.model3;
	return p.xyz;
}

// A GND cell is 2 world units. Korangar uses 10, the same tile before the /5 scale.
const WATER_TILE: f32 = 2.0;

fn water_phase(world_xz: vec2<f32>, params: vec4<f32>) -> f32 {
	let tile = world_xz / WATER_TILE;
	let phase_delta = i32(round(tile.x + tile.y - 1.0));
	let origin = i32(params.x);
	let freq = i32(params.z);
	var deg = (origin + phase_delta * freq) % 360;
	if (deg < 0) {
		deg = deg + 360;
	}
	return radians(f32(deg));
}

fn water_height(phase: f32, amplitude: f32) -> f32 {
	return sin(phase) * amplitude;
}

fn water_normal(phase: f32, params: vec4<f32>) -> vec3<f32> {
	let dphase = radians(f32(i32(params.z)));
	let dh = cos(phase) * params.y;
	return normalize(vec3<f32>(dh * dphase, 1.0, dh * dphase));
}
`

const worldShaderWGSL = worldFogShaderWGSL + modelShaderWGSL + `
struct Uniforms {
	c0: vec4<f32>,
	c1: vec4<f32>,
	c2: vec4<f32>,
	c3: vec4<f32>,
	fog: vec4<f32>,
	fog_color: vec4<f32>,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var tex_sampler: sampler;
@group(0) @binding(2) var tex: texture_2d<f32>;
@group(0) @binding(3) var light_tex: texture_2d<f32>;
@group(0) @binding(4) var light_sampler: sampler;
` + lightingShaderWGSL + `
struct VertexInput {
	@location(0) pos: vec3<f32>,
	@location(1) uv: vec2<f32>,
	@location(2) color: vec4<f32>,
	@location(3) depth_pos: vec3<f32>,
	@location(4) depth_bias: f32,
	@location(5) fog_enabled: f32,
	@location(6) light_uv: vec2<f32>,
}

struct VertexOutput {
	@builtin(position) clip: vec4<f32>,
	@location(0) uv: vec2<f32>,
	@location(1) color: vec4<f32>,
	@location(2) fog_enabled: f32,
	@location(3) light_uv: vec2<f32>,
	@location(4) fog_visibility: vec2<f32>,
	@location(5) world_pos: vec3<f32>,
	@location(6) wave_normal: vec3<f32>,
	@location(7) water_mode: f32,
}

@vertex
fn vs_main(input: VertexInput) -> VertexOutput {
	var out: VertexOutput;
	var world_pos = model_point(input.pos);
	var depth_world = model_point(input.depth_pos);
	var wave_normal = vec3<f32>(0.0, 1.0, 0.0);
	var water_mode = 0.0;
	if (model_uniforms.water_wave.w != 0.0) {
		let phase = water_phase(world_pos.xz, model_uniforms.water_wave);
		let height = water_height(phase, model_uniforms.water_wave.y);
		world_pos.y = world_pos.y + height;
		depth_world.y = depth_world.y + height;
		wave_normal = water_normal(phase, model_uniforms.water_wave);
		water_mode = 1.0;
		out.uv = vec2<f32>(world_pos.x, world_pos.z) / WATER_TILE * model_uniforms.water_wave.w;
	} else {
		out.uv = input.uv + model_uniforms.uv_offset.xy;
	}
	let clip = uniforms.c0 * world_pos[0] + uniforms.c1 * world_pos[1] + uniforms.c2 * world_pos[2] + uniforms.c3;
	let depth_clip = uniforms.c0 * depth_world[0] + uniforms.c1 * depth_world[1] + uniforms.c2 * depth_world[2] + uniforms.c3;
	let clip_z = clip[2] * 0.5 + clip[3] * 0.5;
	let depth_z = depth_clip[2] * 0.5 + depth_clip[3] * 0.5;
	let occlusion_z = min(clip_z, depth_z * clip[3] / max(depth_clip[3], 0.000001));
	let final_z = max(0.0, occlusion_z - input.depth_bias * clip[3]);
	out.clip = vec4<f32>(clip[0], clip[1], final_z, clip[3]);
	out.color = input.color;
	out.fog_enabled = input.fog_enabled;
	out.light_uv = input.light_uv;
	// Dividing the interpolated (visibility * w, w) pair gives screen-linear fog.
	// Avoids GLES noperspective and backend differences in fragment position.w.
	out.fog_visibility = vec2<f32>(fog_visibility(clip[3], uniforms.fog[0], uniforms.fog[1]), 1.0) * clip[3];
	out.world_pos = world_pos;
	out.wave_normal = wave_normal;
	out.water_mode = water_mode;
	return out;
}

// world_color is the lit, fogged fragment colour; fs_main writes it and
// fs_wboit (wboitShaderWGSL) accumulates it.
fn world_color(input: VertexOutput) -> vec4<f32> {
	var color = textureSample(tex, tex_sampler, input.uv) * input.color;
	var lit: vec3<f32>;
	if (lighting.sun_dir.w != 0.0 && input.water_mode != 0.0) {
		// Korangar wave.slang calculate_wave_color: ambient + sun N·L, no
		// point lights, no shadows, no lightmap glow. lit_color keeps the
		// linear sum and starlight grade the rest of Enhanced uses.
		let ambient = vec3<f32>(lighting.shadow_params.z, lighting.shadow_params.w, lighting.sun_color.w);
		lit = lit_color(color.rgb, ambient + lighting.sun_color.rgb * sun_ndotl(input.wave_normal), vec3<f32>(0.0));
	} else if (lighting.sun_dir.w != 0.0) {
		let n = cross(dpdx(input.world_pos), dpdy(input.world_pos));
		lit = enhanced_light(color.rgb, n, input.world_pos, input.clip.xy, true);
		// Classic's baked lamp glow, colour only: the GND lightmap colour
		// scaled by debug.y. Its shadow alpha is not used. Models sample the
		// neutral lightmap (no colour) and get nothing.
		if (lighting.debug.y > 0.0) {
			let baked = textureSample(light_tex, light_sampler, input.light_uv);
			lit = lit + lighting.debug.y * clamp(baked.rgb, vec3<f32>(0.0), vec3<f32>(1.0));
		}
	} else {
		let lightmap = textureSample(light_tex, light_sampler, input.light_uv);
		lit = color.rgb * lightmap.a + clamp(lightmap.rgb, vec3<f32>(0.0), vec3<f32>(1.0));
	}
	color = vec4<f32>(lit, color.a);
	color = vec4<f32>(light_debug_tint(color.rgb, input.clip.xy), color.a);
	if (color[3] < 0.01) {
		discard;
	}
	let fog = clamp((1.0 - input.fog_visibility.x / input.fog_visibility.y) * uniforms.fog[2] * uniforms.fog[3] * input.fog_enabled, 0.0, 1.0);
	return vec4<f32>(
		color[0] * (1.0 - fog) + uniforms.fog_color[0] * fog,
		color[1] * (1.0 - fog) + uniforms.fog_color[1] * fog,
		color[2] * (1.0 - fog) + uniforms.fog_color[2] * fog,
		color[3],
	);
}

@fragment
fn fs_main(input: VertexOutput) -> @location(0) vec4<f32> {
	return world_color(input);
}
`

// wboitShaderWGSL adds the weighted blended order-independent transparency
// entry point to the world shader (Korangar port E5; Korangar
// passes/forward/model.slang transparent_main, weights from McGuire and
// Bavoil 2013). Korangar uses reversed depth, so the weight here uses 1 - z.
const wboitShaderWGSL = `
struct WboitOutput {
	@location(0) accum: vec4<f32>,
	@location(1) reveal: vec4<f32>,
}

@fragment
fn fs_wboit(input: VertexOutput) -> WboitOutput {
	let color = world_color(input);
	let a = clamp(color.a, 0.0, 1.0);
	let near = (1.0 - clamp(input.clip.z, 0.0, 1.0)) * 0.9;
	let weight = clamp(pow(min(1.0, a * 10.0) + 0.01, 3.0) * 1e8 * near * near * near, 0.01, 3000.0);
	var out: WboitOutput;
	out.accum = vec4<f32>(color.rgb * a, a) * weight;
	out.reveal = vec4<f32>(a);
	return out;
}
`

const worldBillboardShaderWGSL = worldFogShaderWGSL + `
struct Uniforms {
	c0: vec4<f32>,
	c1: vec4<f32>,
	c2: vec4<f32>,
	c3: vec4<f32>,
	fog: vec4<f32>,
	fog_color: vec4<f32>,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var tex_sampler: sampler;
@group(0) @binding(2) var tex: texture_2d<f32>;
@group(0) @binding(3) var light_tex: texture_2d<f32>;
` + lightingShaderWGSL + spriteCylinderWGSL + `
struct VertexInput {
	@location(0) local: vec2<f32>,
	@location(1) uv: vec2<f32>,
	@location(2) center: vec3<f32>,
	@location(3) right_axis: vec3<f32>,
	@location(4) up_axis: vec3<f32>,
	@location(5) depth_up_axis: vec3<f32>,
	@location(6) params: vec4<f32>,
	@location(7) color: vec4<f32>,
	@location(8) depth_bias: f32,
	@location(9) fog_enabled: f32,
}

struct VertexOutput {
	@builtin(position) clip: vec4<f32>,
	@location(0) uv: vec2<f32>,
	@location(1) color: vec4<f32>,
	@location(2) fog_visibility: vec2<f32>,
	@location(3) fog_enabled: f32,
	@location(4) world_pos: vec3<f32>,
	@location(5) normal: vec3<f32>,
	@location(6) sprite_pos: vec3<f32>,
	@location(7) sprite_normal: vec3<f32>,
	@location(8) feet: vec3<f32>,
}

fn billboard_vertex(input: VertexInput, depth_only: bool) -> VertexOutput {
	var out: VertexOutput;
	let width = input.params[0];
	let height = input.params[1];
	let anchor = vec2<f32>(input.params[2], input.params[3]);
	let pixel = vec2<f32>(input.local[0] * width, input.local[1] * height) - anchor;
	let pos = input.center + input.right_axis * pixel[0] + input.up_axis * pixel[1];
	let depth_pos = input.center + input.right_axis * pixel[0] + input.depth_up_axis * pixel[1];
	let clip = uniforms.c0 * pos[0] + uniforms.c1 * pos[1] + uniforms.c2 * pos[2] + uniforms.c3;
	let depth_clip = uniforms.c0 * depth_pos[0] + uniforms.c1 * depth_pos[1] + uniforms.c2 * depth_pos[2] + uniforms.c3;
	let clip_z = clip[2] * 0.5 + clip[3] * 0.5;
	let depth_z = depth_clip[2] * 0.5 + depth_clip[3] * 0.5;
	let occlusion_z = min(clip_z, depth_z * clip[3] / max(depth_clip[3], 0.000001));
	var final_z = max(0.0, occlusion_z - input.depth_bias * clip[3]);
	if (depth_only) {
		let center = uniforms.c0 * input.center[0] + uniforms.c1 * input.center[1] + uniforms.c2 * input.center[2] + uniforms.c3;
		final_z = max(0.0, center[2] / max(center[3], 0.000001) * 0.5 + 0.5 - input.depth_bias) * clip[3];
	}
	out.clip = vec4<f32>(clip[0], clip[1], final_z, clip[3]);
	out.uv = input.uv;
	out.color = input.color;
	out.fog_visibility = vec2<f32>(fog_visibility(clip[3], uniforms.fog[0], uniforms.fog[1]), 1.0) * clip[3];
	out.fog_enabled = input.fog_enabled;
	out.world_pos = pos;
	out.normal = cross(input.right_axis, input.up_axis);
	out.sprite_pos = depth_pos;
	out.sprite_normal = sprite_cylinder_normal(input.local[0]);
	out.feet = input.center;
	return out;
}

@vertex
fn vs_main(input: VertexInput) -> VertexOutput {
	return billboard_vertex(input, false);
}

@vertex
fn vs_depth_main(input: VertexInput) -> VertexOutput {
	return billboard_vertex(input, true);
}

@fragment
fn fs_main(input: VertexOutput) -> @location(0) vec4<f32> {
	var color = textureSample(tex, tex_sampler, input.uv) * input.color;
	if (lighting.sun_dir.w != 0.0) {
		color = vec4<f32>(billboard_light(color.rgb, input.normal, input.world_pos, input.sprite_normal, input.sprite_pos, input.clip.xy, input.feet), color.a);
	}
	color = vec4<f32>(light_debug_tint(color.rgb, input.clip.xy), color.a);
	if (color[3] < 0.01) {
		discard;
	}
	let fog = clamp((1.0 - input.fog_visibility.x / input.fog_visibility.y) * uniforms.fog[2] * uniforms.fog[3] * input.fog_enabled, 0.0, 1.0);
	return vec4<f32>(
		color[0] * (1.0 - fog) + uniforms.fog_color[0] * fog,
		color[1] * (1.0 - fog) + uniforms.fog_color[1] * fog,
		color[2] * (1.0 - fog) + uniforms.fog_color[2] * fog,
		color[3],
	);
}
`

// worldBillboardArrayShaderWGSL samples a texture array so one instanced draw
// can cover billboards that differ only by texture.
const worldBillboardArrayShaderWGSL = worldFogShaderWGSL + `
struct Uniforms {
	c0: vec4<f32>,
	c1: vec4<f32>,
	c2: vec4<f32>,
	c3: vec4<f32>,
	fog: vec4<f32>,
	fog_color: vec4<f32>,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var tex_sampler: sampler;
@group(0) @binding(2) var tex: texture_2d_array<f32>;
@group(0) @binding(3) var light_tex: texture_2d<f32>;
` + lightingShaderWGSL + spriteCylinderWGSL + `
struct VertexInput {
	@location(0) local: vec2<f32>,
	@location(1) uv: vec2<f32>,
	@location(2) center: vec3<f32>,
	@location(3) right_axis: vec3<f32>,
	@location(4) up_axis: vec3<f32>,
	@location(5) depth_up_axis: vec3<f32>,
	@location(6) params: vec4<f32>,
	@location(7) color: vec4<f32>,
	@location(8) depth_bias: f32,
	@location(9) fog_enabled: f32,
	@location(10) layer_uv: vec4<f32>,
}

struct VertexOutput {
	@builtin(position) clip: vec4<f32>,
	@location(0) uv: vec2<f32>,
	@location(1) color: vec4<f32>,
	@location(2) fog_visibility: vec2<f32>,
	@location(3) fog_enabled: f32,
	@location(4) world_pos: vec3<f32>,
	@location(5) normal: vec3<f32>,
	@location(6) layer_uv: vec4<f32>,
	@location(7) sprite_pos: vec3<f32>,
	@location(8) sprite_normal: vec3<f32>,
	@location(9) feet: vec3<f32>,
}

@vertex
fn vs_main(input: VertexInput) -> VertexOutput {
	var out: VertexOutput;
	let width = input.params[0];
	let height = input.params[1];
	let anchor = vec2<f32>(input.params[2], input.params[3]);
	let pixel = vec2<f32>(input.local[0] * width, input.local[1] * height) - anchor;
	let pos = input.center + input.right_axis * pixel[0] + input.up_axis * pixel[1];
	let depth_pos = input.center + input.right_axis * pixel[0] + input.depth_up_axis * pixel[1];
	let clip = uniforms.c0 * pos[0] + uniforms.c1 * pos[1] + uniforms.c2 * pos[2] + uniforms.c3;
	let depth_clip = uniforms.c0 * depth_pos[0] + uniforms.c1 * depth_pos[1] + uniforms.c2 * depth_pos[2] + uniforms.c3;
	let clip_z = clip[2] * 0.5 + clip[3] * 0.5;
	let depth_z = depth_clip[2] * 0.5 + depth_clip[3] * 0.5;
	let occlusion_z = min(clip_z, depth_z * clip[3] / max(depth_clip[3], 0.000001));
	let final_z = max(0.0, occlusion_z - input.depth_bias * clip[3]);
	out.clip = vec4<f32>(clip[0], clip[1], final_z, clip[3]);
	out.uv = input.uv;
	out.color = input.color;
	out.fog_visibility = vec2<f32>(fog_visibility(clip[3], uniforms.fog[0], uniforms.fog[1]), 1.0) * clip[3];
	out.fog_enabled = input.fog_enabled;
	out.world_pos = pos;
	out.normal = cross(input.right_axis, input.up_axis);
	out.sprite_pos = depth_pos;
	out.sprite_normal = sprite_cylinder_normal(input.local[0]);
	out.feet = input.center;
	out.layer_uv = input.layer_uv;
	return out;
}

@fragment
fn fs_main(input: VertexOutput) -> @location(0) vec4<f32> {
	let uv = input.uv * max(input.layer_uv.yz, vec2<f32>(0.000001));
	var color = textureSample(tex, tex_sampler, uv, i32(input.layer_uv.x)) * input.color;
	if (lighting.sun_dir.w != 0.0) {
		color = vec4<f32>(billboard_light(color.rgb, input.normal, input.world_pos, input.sprite_normal, input.sprite_pos, input.clip.xy, input.feet), color.a);
	}
	color = vec4<f32>(light_debug_tint(color.rgb, input.clip.xy), color.a);
	if (color[3] < 0.01) {
		discard;
	}
	let fog = clamp((1.0 - input.fog_visibility.x / input.fog_visibility.y) * uniforms.fog[2] * uniforms.fog[3] * input.fog_enabled, 0.0, 1.0);
	return vec4<f32>(
		color[0] * (1.0 - fog) + uniforms.fog_color[0] * fog,
		color[1] * (1.0 - fog) + uniforms.fog_color[1] * fog,
		color[2] * (1.0 - fog) + uniforms.fog_color[2] * fog,
		color[3],
	);
}
`
