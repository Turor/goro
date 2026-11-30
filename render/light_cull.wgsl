// GPU tiled light culling (Korangar port, milestone E3).
//
// Port of korangar/shaders/passes/light_culling/light_culling.slang (MIT):
// one thread per framebuffer tile tests every uploaded point light against
// the tile's view volume and writes the tile's light list. Korangar uses a
// cone around the tile; GoRO has only a view-projection matrix, so the tile
// frustum is unprojected from NDC and the light sphere is tested against its
// six planes. Both tests are conservative, so shading is unchanged.
//
// Output layout (row-major u32 storage buffer, copied into the r32uint tile
// texture; LIGHT_TILE_TEXELS words per tile across, rows padded to
// cull.row.x words): word 0 is the light count, words 1.. hold four 8-bit
// light indices each.

struct LightingUniforms {
	sun_dir: vec4<f32>,
	sun_color: vec4<f32>,
	screen_tile: vec4<f32>,
	shadow_row0: vec4<f32>,
	shadow_row1: vec4<f32>,
	shadow_row2: vec4<f32>,
	shadow_row3: vec4<f32>,
	shadow_params: vec4<f32>,
	debug: vec4<f32>,
	lights: array<vec4<f32>, 128>,
}

struct CullUniforms {
	inv0: vec4<f32>,
	inv1: vec4<f32>,
	inv2: vec4<f32>,
	inv3: vec4<f32>,
	// x tiles x, y tiles y, z per-tile cap, w light count
	grid: vec4<f32>,
	// x words per output row
	row: vec4<u32>,
}

@group(0) @binding(0) var<uniform> lighting: LightingUniforms;
@group(0) @binding(1) var<uniform> cull: CullUniforms;
@group(0) @binding(2) var<storage, read_write> tile_words: array<u32>;

const LIGHT_TILE_TEXELS: u32 = 9u;

fn unproject(ndc: vec3<f32>) -> vec3<f32> {
	let p = cull.inv0 * ndc.x + cull.inv1 * ndc.y + cull.inv2 * ndc.z + cull.inv3;
	return p.xyz / p.w;
}

// plane_through returns the plane through a, b, c with inside on its positive side.
fn plane_through(a: vec3<f32>, b: vec3<f32>, c: vec3<f32>, inside: vec3<f32>) -> vec4<f32> {
	let n = cross(b - a, c - a);
	let len = length(n);
	if (len < 1e-12) {
		return vec4<f32>(0.0, 0.0, 0.0, 1.0);
	}
	var plane = vec4<f32>(n / len, -dot(n / len, a));
	if (dot(plane.xyz, inside) + plane.w < 0.0) {
		plane = -plane;
	}
	return plane;
}

fn sphere_outside(plane: vec4<f32>, center: vec3<f32>, radius: f32) -> bool {
	return dot(plane.xyz, center) + plane.w < -radius;
}

@compute @workgroup_size(8, 8, 1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
	let tiles_x = u32(cull.grid.x);
	let tiles_y = u32(cull.grid.y);
	if (id.x >= tiles_x || id.y >= tiles_y) {
		return;
	}
	let cap = min(u32(cull.grid.z), (LIGHT_TILE_TEXELS - 1u) * 4u);
	let light_count = min(u32(cull.grid.w), 64u);
	// Tile row 0 is the top of the framebuffer (NDC y = +1).
	let x0 = f32(id.x) / f32(tiles_x) * 2.0 - 1.0;
	let x1 = f32(id.x + 1u) / f32(tiles_x) * 2.0 - 1.0;
	let y0 = 1.0 - f32(id.y) / f32(tiles_y) * 2.0;
	let y1 = 1.0 - f32(id.y + 1u) / f32(tiles_y) * 2.0;
	let n00 = unproject(vec3<f32>(x0, y0, -1.0));
	let n10 = unproject(vec3<f32>(x1, y0, -1.0));
	let n11 = unproject(vec3<f32>(x1, y1, -1.0));
	let n01 = unproject(vec3<f32>(x0, y1, -1.0));
	let f00 = unproject(vec3<f32>(x0, y0, 1.0));
	let f10 = unproject(vec3<f32>(x1, y0, 1.0));
	let f11 = unproject(vec3<f32>(x1, y1, 1.0));
	let f01 = unproject(vec3<f32>(x0, y1, 1.0));
	let inside = (n00 + n10 + n11 + n01 + f00 + f10 + f11 + f01) * 0.125;
	var planes: array<vec4<f32>, 6>;
	planes[0] = plane_through(n00, n01, f00, inside);
	planes[1] = plane_through(n10, n11, f10, inside);
	planes[2] = plane_through(n00, n10, f00, inside);
	planes[3] = plane_through(n01, n11, f01, inside);
	planes[4] = plane_through(n00, n10, n11, inside);
	planes[5] = plane_through(f00, f10, f11, inside);
	var words: array<u32, 8>;
	for (var w = 0u; w < 8u; w++) {
		words[w] = 0u;
	}
	var count = 0u;
	for (var index = 0u; index < light_count; index++) {
		if (count >= cap) {
			break;
		}
		let pos_range = lighting.lights[index * 2u];
		let color_intensity = lighting.lights[index * 2u + 1u];
		if (pos_range.w <= 0.0 || color_intensity.w <= 0.0) {
			continue;
		}
		var hit = true;
		for (var p = 0u; p < 6u; p++) {
			if (sphere_outside(planes[p], pos_range.xyz, pos_range.w)) {
				hit = false;
				break;
			}
		}
		if (hit) {
			words[count / 4u] = words[count / 4u] | (index << ((count % 4u) * 8u));
			count += 1u;
		}
	}
	let base = id.y * cull.row.x + id.x * LIGHT_TILE_TEXELS;
	tile_words[base] = count;
	for (var w = 0u; w < 8u; w++) {
		tile_words[base + 1u + w] = words[w];
	}
}
