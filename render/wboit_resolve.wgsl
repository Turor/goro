// WBOIT resolve (Korangar port E5): port of korangar/shaders/passes/
// postprocessing/wboit_resolve.slang (MIT). Averages the weighted colours and
// blends them over the opaque scene by the product of (1 - alpha), which the
// pipeline does with src = 1 - a, dst = a.

@group(0) @binding(0) var accum_tex: texture_2d<f32>;
@group(0) @binding(1) var reveal_tex: texture_2d<f32>;

@vertex
fn vs_main(@builtin(vertex_index) index: u32) -> @builtin(position) vec4<f32> {
	let uv = vec2<f32>(f32((index << 1u) & 2u), f32(index & 2u));
	return vec4<f32>(uv * 2.0 - vec2<f32>(1.0), 0.0, 1.0);
}

@fragment
fn fs_main(@builtin(position) position: vec4<f32>) -> @location(0) vec4<f32> {
	let pixel = vec2<i32>(position.xy);
	let accum = textureLoad(accum_tex, pixel, 0);
	let reveal = textureLoad(reveal_tex, pixel, 0).r;
	if (reveal > 0.999) {
		discard;
	}
	return vec4<f32>(accum.rgb / max(accum.a, 0.00001), reveal);
}
