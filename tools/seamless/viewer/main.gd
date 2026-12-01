extends Node3D
## GoRO seamless pilot: every placed overworld map at its world position as
## real terrain (GND ground texture baked per map, water planes, simplified
## RSW model boxes) with a toggleable GAT cell-grid overlay, numbered seam
## markers, a fly camera and a seam jump list. Data comes from
## `seamless plan -export data` (index.json + maps/<name>.swm, see
## tools/seamless/export.go). The web build streams the map files over HTTP,
## nearest first; the native build reads them from the pck.
##
## World mapping: cell x -> +X, cell y (north) -> -Z, height (cells) -> +Y.

const DATA := "res://data/"
const COL_NEW := Color(0.95, 0.36, 0.78)
const COL_EXT := Color(0.98, 0.72, 0.25)  # strip folded into an existing map (extend)
const COL_VALLEY := Color(0.55, 0.78, 0.38)  # connector field made of hills and one carved valley
const COL_FILL := Color(0.5, 0.56, 0.44)  # void fill patch between zones (terrain interpolated from its neighbours)
const FETCHERS := 4
## GPU budget: the web build keeps at most this many maps built (nearest to
## where the camera looks; ?maps=N in the URL overrides it), the native build
## keeps them all. A 400x400 map at half detail is about 2.5 MB of GPU memory
## (mesh ~1.4 MB, ground texture at 1 px/cell ~0.85 MB, grid 0.64 MB only
## while the grid is shown).
const WEB_MAX_MAPS := 40
const HYSTERESIS := 8
const GRID_MODES := ["grid off", "grid overlay (owner, red = claimed by two maps, yellow = seam, orange = blocked seam, magenta = flattened edge, green = carved valley, white = plan region)", "grid only (cell lines, no texture)"]

const TERRAIN_SHADER := """
shader_type spatial;
render_mode cull_disabled;
uniform sampler2D albedo_tex : source_color, filter_linear_mipmap, repeat_disable;
uniform sampler2D grid_tex : filter_nearest, repeat_disable;
uniform bool has_albedo = false;
uniform bool has_grid = false;
uniform float grid_mix = 0.0;
uniform float tex_mix = 1.0;
uniform vec3 tint = vec3(0.5);
uniform vec2 cells = vec2(100.0);
void fragment() {
	vec3 c = tint;
	if (has_albedo) {
		c = mix(tint, texture(albedo_tex, UV).rgb, tex_mix);
	}
	if (has_grid && grid_mix > 0.0) {
		vec4 g = texture(grid_tex, UV);
		c = mix(c, g.rgb, clamp(g.a * grid_mix * 1.3, 0.0, 1.0));
		vec2 p = UV * cells;
		vec2 d = fwidth(p);
		vec2 f = min(fract(p), 1.0 - fract(p)) / max(d, vec2(1e-4));
		float line = 1.0 - clamp(min(f.x, f.y) - 0.5, 0.0, 1.0);
		float fade = clamp(1.6 - max(d.x, d.y) * 3.0, 0.0, 1.0);
		c = mix(c, vec3(0.03), line * 0.55 * fade);
	}
	ALBEDO = c;
	ROUGHNESS = 0.95;
}
"""

var index: Dictionary
var cam: Camera3D
var seam_list: ItemList
var group_pick: OptionButton
var status: Label
var shown_seams: Array = []
var vscale := 1.0
var speed := 200.0
var looking := false
var yaw := 0.0
var pitch := -0.6
var map_nodes := {}  # name -> index entry
var map_roots := {}  # name -> Node3D
var maps_data := {}  # name -> parsed SWM2 dictionary
var stride := 2
var panel: PanelContainer
var shot_title: Label
var preset_pick: OptionButton
var grid_pick: OptionButton
var preset := 0
var base_z := {}
var grid_mode := 0
var show_models := true
# touch controls (t465u/t466u): rotation sphere, drag pans, pinch zooms
var touch := TouchGestures.new()
var touch_ui := false
var sphere: Control
var panel_btn: Button
var ui_layer: CanvasLayer
var ui_scale := 1.0  # touch devices: the UI drawn at CSS size (device pixel ratio)
var show_water := true
var shader: Shader
var seam_root: Node3D
var web := false
var base_url := ""
var queue: Array = []
var busy := 0
var loaded := 0
var waiting_index := true
var max_maps := 100000
var fetching := {}  # name -> true while its request is in flight
var rank := {}  # name -> distance rank from the focus point
var stream_t := 0.0
var lost_note := false
var mat_outline: StandardMaterial3D
var mat_water: StandardMaterial3D
var mat_box: StandardMaterial3D
var box_mesh: BoxMesh

func _ready() -> void:
	var env := WorldEnvironment.new()
	var e := Environment.new()
	e.background_mode = Environment.BG_COLOR
	e.background_color = Color(0.07, 0.08, 0.1)
	e.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	e.ambient_light_color = Color(0.62, 0.63, 0.67)
	e.ambient_light_energy = 0.8
	env.environment = e
	add_child(env)
	var sun := DirectionalLight3D.new()
	sun.rotation_degrees = Vector3(-55, -35, 0)
	sun.light_energy = 1.0
	add_child(sun)
	cam = Camera3D.new()
	cam.far = 20000.0
	cam.near = 1.0
	cam.fov = 60.0
	add_child(cam)
	shader = Shader.new()
	shader.code = TERRAIN_SHADER
	seam_root = Node3D.new()
	add_child(seam_root)
	_build_ui()
	get_viewport().size_changed.connect(func(): if touch_ui: _layout_touch())
	_shared_materials()
	web = OS.has_feature("web")
	if web and _saved_panel() == "min":
		_set_panel.call_deferred(false, false)
	if web:
		var href = JavaScriptBridge.eval("window.location.href.split('#')[0].split('?')[0]")
		base_url = String(href).get_base_dir() + "/data/"
		max_maps = WEB_MAX_MAPS
		# phones and tablets: show the touch controls before the first touch
		if bool(JavaScriptBridge.eval("window.matchMedia('(pointer: coarse)').matches || /[?&]touch=1/.test(window.location.search)")):
			_show_touch_ui.call_deferred()
		var q = JavaScriptBridge.eval("new URLSearchParams(window.location.search).get('maps') || ''")
		if String(q).is_valid_int() and int(String(q)) > 0:
			max_maps = int(String(q))
		lost_note = String(JavaScriptBridge.eval("new URLSearchParams(window.location.search).get('lost') || ''")) == "1"
		_watch_context_loss()
		_fetch("index.json", func(buf: PackedByteArray): _got_index(buf.get_string_from_utf8()))
	else:
		_got_index(FileAccess.get_file_as_string(DATA + "index.json"))

func _got_index(txt: String) -> void:
	waiting_index = false
	if txt == "":
		status.text = "no data/index.json: run `seamless plan -export viewer/data` first"
		return
	index = JSON.parse_string(txt)
	for m in index["maps"]:
		base_z[m["name"]] = float(m["z"])
		map_nodes[m["name"]] = m
		_add_label(m)
	_fill_presets()
	_add_seams()
	_fill_groups()
	_fill_seams(-1)
	_jump_to_map("prontera")
	_stream_update()
	var args := OS.get_cmdline_user_args()
	if args.size() > 0 and args[0] == "--shots":
		_shots.call_deferred(args.slice(1))

## distance from c (world cells, y north) to map m's rectangle
func _dist(m: Dictionary, c: Vector2) -> float:
	var dx := maxf(maxf(float(m["x"]) - c.x, c.x - float(m["x"]) - m["w"]), 0.0)
	var dy := maxf(maxf(float(m["y"]) - c.y, c.y - float(m["y"]) - m["h"]), 0.0)
	return Vector2(dx, dy).length()

## the ground point the camera looks at (ray on the y = 0 plane, at most
## 1500 cells ahead), in world cells with y north
func _focus() -> Vector2:
	var f := -cam.global_transform.basis.z
	var p := cam.position
	var t := 1500.0
	if f.y < -0.05:
		t = minf(p.y / -f.y, 1500.0)
	var g := p + f * t
	return Vector2(g.x, -g.z)

## _stream_update keeps the max_maps maps nearest to the focus point built:
## farther ones (beyond max_maps + HYSTERESIS) are freed with their GPU
## textures and meshes, missing ones are queued nearest first.
func _stream_update() -> void:
	if index.is_empty():
		return
	var c := _focus()
	var order: Array = index["maps"].duplicate()
	order.sort_custom(func(a, b): return _dist(a, c) < _dist(b, c))
	rank.clear()
	for i in order.size():
		rank[order[i]["name"]] = i
	for n in maps_data.keys():
		if rank[n] >= max_maps + HYSTERESIS:
			_unload(n)
	queue.clear()
	for i in mini(max_maps, order.size()):
		var n: String = order[i]["name"]
		if not maps_data.has(n) and not fetching.has(n):
			queue.append(order[i])

func _unload(n: String) -> void:
	if map_roots.has(n):
		map_roots[n].queue_free()
		map_roots.erase(n)
	maps_data.erase(n)

func _wanted_total() -> int:
	return mini(max_maps, index["maps"].size()) if not index.is_empty() else 0

func _shared_materials() -> void:
	mat_outline = StandardMaterial3D.new()
	mat_outline.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	mat_outline.albedo_color = Color(0.45, 0.48, 0.55)
	mat_water = StandardMaterial3D.new()
	mat_water.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
	mat_water.albedo_color = Color(0.16, 0.42, 0.78, 0.55)
	mat_water.cull_mode = BaseMaterial3D.CULL_DISABLED
	mat_water.roughness = 0.2
	mat_box = StandardMaterial3D.new()
	mat_box.albedo_color = Color(0.58, 0.52, 0.44)
	mat_box.roughness = 0.9
	box_mesh = BoxMesh.new()

## Browsers drop the WebGL context when the GPU runs out of memory; Godot
## cannot restore it, so reload at once with half the map budget (?maps=N,
## lost=1 makes the status line say why).
func _watch_context_loss() -> void:
	JavaScriptBridge.eval("""
(function () {
	var c = document.querySelector('canvas');
	if (!c || c.__goroWatch) return;
	c.__goroWatch = true;
	c.addEventListener('webglcontextlost', function (e) {
		e.preventDefault();
		e.stopImmediatePropagation();  // before the engine's blocking alert()
		var u = new URL(window.location.href);
		var n = parseInt(u.searchParams.get('maps') || '%d', 10);
		n = Math.max(8, Math.floor(n / 2));
		var d = document.createElement('div');
		d.style.cssText = 'position:fixed;inset:0;display:flex;align-items:center;justify-content:center;background:#111a;color:#eee;font:18px sans-serif;z-index:99;text-align:center';
		d.textContent = "The browser ran out of GPU memory (WebGL context lost). Reloading with at most " + n + " maps loaded at once...";
		document.body.appendChild(d);
		u.searchParams.set('maps', String(n));
		u.searchParams.set('lost', '1');
		window.location.replace(u.toString());
	}, true);
})();
""" % WEB_MAX_MAPS)

# ---------------------------------------------------------------- loading

func _fetch(path: String, done: Callable) -> void:
	var rq := HTTPRequest.new()
	rq.use_threads = false
	add_child(rq)
	rq.request_completed.connect(func(result, code, _h, body):
		rq.queue_free()
		if result != HTTPRequest.RESULT_SUCCESS or code != 200:
			push_warning("fetch %s: result %d code %d" % [path, result, code])
			done.call(PackedByteArray())
		else:
			done.call(body))
	rq.request(base_url + path)

func _pump() -> void:
	if web:
		while busy < FETCHERS and queue.size() > 0:
			var m: Dictionary = queue.pop_front()
			busy += 1
			fetching[m["name"]] = true
			_fetch(m["file"], func(buf: PackedByteArray):
				busy -= 1
				fetching.erase(m["name"])
				_got_map(m, buf))
	else:
		for i in 3:
			if queue.is_empty():
				break
			var m: Dictionary = queue.pop_front()
			_got_map(m, FileAccess.get_file_as_bytes(DATA + m["file"]))

func _got_map(m: Dictionary, buf: PackedByteArray) -> void:
	if rank.get(m["name"], 0) >= max_maps + HYSTERESIS:
		return  # the camera moved on while it was loading
	loaded += 1
	var d := _parse_swm(buf)
	if d.is_empty():
		push_warning("%s: %d bytes, not SWM2" % [m["file"], buf.size()])
		maps_data[m["name"]] = {"bad": true}  # counted as done, never retried
		return
	maps_data[m["name"]] = d
	_build_map(m)
	if queue.is_empty() and busy == 0:
		_status_line()
		print("streamed %d maps (%d built of %d wanted, budget %d), camera at %s" % [loaded, maps_data.size(), _wanted_total(), max_maps, cam.position])

## SWM2: see export.go.
func _parse_swm(buf: PackedByteArray) -> Dictionary:
	if buf.size() < 12 or buf.slice(0, 4).get_string_from_ascii() != "SWM2":
		return {}
	var w := buf.decode_u16(4)
	var h := buf.decode_u16(6)
	var d := {"w": w, "h": h, "step": buf.decode_u16(8)}
	var flags := buf.decode_u16(10)
	var o := 12
	d["hs"] = o
	o += 2 * w * h
	d["walk"] = o
	o += w * h
	d["raw"] = -1
	if flags & 1:
		d["raw"] = o
		o += 2 * w * h
	d["water"] = buf.decode_float(o)
	o += 4
	var nm := buf.decode_u32(o)
	o += 4
	d["models"] = o
	d["nmodels"] = nm
	o += nm * 28
	var jl := buf.decode_u32(o)
	o += 4
	d["jpg"] = [o, jl]
	o += jl
	var gl := buf.decode_u32(o)
	o += 4
	d["png"] = [o, gl]
	d["buf"] = buf
	return d

# ---------------------------------------------------------------- maps

## _mz is a map's height offset under the current preset: the exported
## baseline (normalized by default), 0 for raw terrain or the preset's own
## value (solved), minus the preset's drop for that map.
func _mz(n: String) -> float:
	var z: float = base_z.get(n, 0.0)
	if not index.has("presets") or index["presets"] == null or preset >= index["presets"].size():
		return z
	var p: Dictionary = index["presets"][preset]
	if p.get("raw", false):
		z = 0.0
	var st = p.get("set")
	if st != null and st.has(n):
		z = float(st[n])
	var d = p.get("drop")
	if d != null and d.has(n):
		z -= float(d[n])
	return z

func _raw_mode() -> bool:
	if not index.has("presets") or index["presets"] == null or preset >= index["presets"].size():
		return false
	return index["presets"][preset].get("raw", false)

func _map_tint(m: Dictionary) -> Color:
	if m["class"] == "new":
		return COL_NEW
	if String(m["class"]).begins_with("ext:"):
		return COL_EXT
	if m["class"] == "valley":
		return COL_VALLEY
	if m["class"] == "fill":
		return COL_FILL
	if m["class"] == "town":
		return Color(0.78, 0.68, 0.45)
	return Color(0.45, 0.52, 0.42)

func _add_label(m: Dictionary) -> void:
	if m["class"] == "fill":
		return  # void fill patches carry no label
	var lab := Label3D.new()
	lab.text = m["name"] + (" (new)" if m["class"] == "new" else "")
	if m["class"] == "valley":
		lab.text = m["name"] + " (valley)"
	if String(m["class"]).begins_with("ext:"):
		lab.text = String(m["class"]).substr(4) + " extension"
	lab.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	lab.pixel_size = 0.6
	lab.font_size = 48
	lab.outline_size = 12
	lab.modulate = Color(0.92, 0.93, 0.96)
	lab.visibility_range_end = 2500.0
	lab.visibility_range_begin = 280.0  # out of the way in close-ups
	lab.set_meta("map", m["name"])
	add_child(lab)
	_place_label(lab)

func _place_label(lab: Label3D) -> void:
	var m: Dictionary = map_nodes[lab.get_meta("map")]
	lab.position = Vector3(float(m["x"]) + m["w"] * 0.5, _mz(m["name"]) * vscale + 40.0, -(float(m["y"]) + m["h"] * 0.5))

func _build_map(m: Dictionary) -> void:
	var n: String = m["name"]
	if map_roots.has(n):
		map_roots[n].queue_free()
		map_roots.erase(n)
	if not maps_data.has(n):
		return
	var d: Dictionary = maps_data[n]
	if d.has("bad"):
		return
	var buf: PackedByteArray = d["buf"]
	var w: int = d["w"]
	var h: int = d["h"]
	var step: int = d["step"]
	var hoff: int = d["hs"]
	if _raw_mode() and d["raw"] >= 0:
		hoff = d["raw"]
	var walk_off: int = d["walk"]
	# One extra vertex on the east and north so the last GAT cell is covered.
	# Without it, default stride 2 stops at w-2 (a 1-tile void on every
	# east/north edge). Under drawn-edge abut that crack is visible all
	# the way around; portal overlaps used to hide it.
	var sw := (w + stride - 1) / stride + 1
	var sh := (h + stride - 1) / stride + 1
	var cell := float(step * stride)
	var ox := float(m["x"])
	var oy := float(m["y"])
	var oz := _mz(n)
	var mw := float(m["w"])
	var mh := float(m["h"])
	var verts := PackedVector3Array()
	var norms := PackedVector3Array()
	var uvs := PackedVector2Array()
	verts.resize(sw * sh)
	norms.resize(sw * sh)
	uvs.resize(sw * sh)
	var hs := PackedFloat32Array()
	hs.resize(sw * sh)
	for j in sh:
		for i in sw:
			var si := mini(j * stride, h - 1) * w + mini(i * stride, w - 1)
			var hv := (float(buf.decode_s16(hoff + 2 * si)) / 4.0 + oz) * vscale
			var k := j * sw + i
			hs[k] = hv
			var cx := minf(i * cell, mw)
			var cy := minf(j * cell, mh)
			verts[k] = Vector3(ox + cx, hv, -(oy + cy))
			uvs[k] = Vector2((cx + 0.5) / mw, 1.0 - (cy + 0.5) / mh)
	for j in sh:
		for i in sw:
			var k := j * sw + i
			var hl := hs[j * sw + maxi(i - 1, 0)]
			var hr := hs[j * sw + mini(i + 1, sw - 1)]
			var hd := hs[maxi(j - 1, 0) * sw + i]
			var hu := hs[mini(j + 1, sh - 1) * sw + i]
			norms[k] = Vector3(hl - hr, 2.0 * cell, hu - hd).normalized()
	var idx := PackedInt32Array()
	idx.resize((sw - 1) * (sh - 1) * 6)
	var q := 0
	# cells past a blended seam (walk bit 1) belong to the neighbour: skip a
	# quad when all four corners are hidden so only one surface is drawn
	var hid := PackedByteArray()
	hid.resize(sw * sh)
	for j in sh:
		for i in sw:
			var si := mini(j * stride, h - 1) * w + mini(i * stride, w - 1)
			hid[j * sw + i] = (buf[walk_off + si] >> 1) & 1
	for j in sh - 1:
		for i in sw - 1:
			var a := j * sw + i
			var c := a + sw
			if hid[a] == 1 and hid[a + 1] == 1 and hid[c] == 1 and hid[c + 1] == 1:
				continue
			idx[q] = a; idx[q + 1] = a + 1; idx[q + 2] = c
			idx[q + 3] = a + 1; idx[q + 4] = c + 1; idx[q + 5] = c
			q += 6
	idx.resize(q)
	var arr := []
	arr.resize(Mesh.ARRAY_MAX)
	arr[Mesh.ARRAY_VERTEX] = verts
	arr[Mesh.ARRAY_NORMAL] = norms
	arr[Mesh.ARRAY_TEX_UV] = uvs
	arr[Mesh.ARRAY_INDEX] = idx
	var mesh := ArrayMesh.new()
	mesh.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, arr)
	var mat := ShaderMaterial.new()
	mat.shader = shader
	mat.set_shader_parameter("tint", _map_tint(m))
	mat.set_shader_parameter("cells", Vector2(mw, mh))
	var alb := _albedo(d)
	if alb != null:
		mat.set_shader_parameter("albedo_tex", alb)
		mat.set_shader_parameter("has_albedo", true)
	mat.set_meta("map", n)
	_apply_grid(mat)
	var root := Node3D.new()
	var mi := MeshInstance3D.new()
	mi.mesh = mesh
	mi.material_override = mat
	mi.set_meta("terrain", true)
	root.add_child(mi)
	# outline
	var outline := MeshInstance3D.new()
	var im := ImmediateMesh.new()
	var y0 := oz * vscale
	im.surface_begin(Mesh.PRIMITIVE_LINE_STRIP)
	for p in [Vector2(0, 0), Vector2(mw, 0), Vector2(mw, mh), Vector2(0, mh), Vector2(0, 0)]:
		im.surface_add_vertex(Vector3(ox + p.x, y0, -(oy + p.y)))
	im.surface_end()
	outline.mesh = im
	outline.material_override = mat_outline
	root.add_child(outline)
	# water plane
	var wz: float = d["water"]
	if show_water and not is_nan(wz):
		var wm := MeshInstance3D.new()
		var pm := PlaneMesh.new()
		pm.size = Vector2(mw, mh)
		wm.mesh = pm
		wm.material_override = mat_water
		wm.position = Vector3(ox + mw * 0.5, (wz + oz) * vscale, -(oy + mh * 0.5))
		root.add_child(wm)
	# model boxes (simplified RSW models)
	var nm: int = d["nmodels"]
	if show_models and nm > 0:
		var mm := MultiMesh.new()
		mm.transform_format = MultiMesh.TRANSFORM_3D
		mm.mesh = box_mesh
		mm.instance_count = nm
		var mo: int = d["models"]
		for k in nm:
			var b := mo + k * 28
			var cx := buf.decode_float(b)
			var cy := buf.decode_float(b + 4)
			var z := buf.decode_float(b + 8)
			var bw := maxf(buf.decode_float(b + 12), 0.3)
			var bd := maxf(buf.decode_float(b + 16), 0.3)
			var bh := maxf(buf.decode_float(b + 20), 0.3) * vscale
			var rot := deg_to_rad(buf.decode_float(b + 24))
			var basis := Basis(Vector3.UP, -rot).scaled(Vector3(bw, bh, bd))
			mm.set_instance_transform(k, Transform3D(basis, Vector3(ox + cx, (z + oz) * vscale + bh * 0.5, -(oy + cy))))
		var mmi := MultiMeshInstance3D.new()
		mmi.multimesh = mm
		mmi.material_override = mat_box
		mmi.visibility_range_end = 3000.0
		root.add_child(mmi)
	add_child(root)
	map_roots[n] = root

## _albedo decodes the ground texture on demand: 1 px per cell at half
## detail (a quarter of the exported size), the exported tex_px with F.
func _albedo(d: Dictionary) -> Texture2D:
	var px := 0 if stride == 1 else 1
	if d.has("albedo") and d["albedo_px"] == px:
		return d["albedo"]
	var jo: Array = d["jpg"]
	if jo[1] <= 0:
		return null
	var img := Image.new()
	if img.load_jpg_from_buffer(d["buf"].slice(jo[0], jo[0] + jo[1])) != OK:
		return null
	var cw: int = d["w"] * d["step"]  # map size in cells (w, h are per sample step)
	var ch: int = d["h"] * d["step"]
	if px == 1 and img.get_width() > cw:
		img.resize(cw, ch, Image.INTERPOLATE_BILINEAR)
	img.convert(Image.FORMAT_RGB8)
	img.generate_mipmaps()
	d["albedo"] = ImageTexture.create_from_image(img)
	d["albedo_px"] = px
	return d["albedo"]

## _grid_tex decodes the GAT grid overlay only while the grid is shown.
func _grid_tex(d: Dictionary) -> Texture2D:
	if d.has("grid"):
		return d["grid"]
	var po: Array = d["png"]
	if po[1] <= 0:
		return null
	var gi := Image.new()
	if gi.load_png_from_buffer(d["buf"].slice(po[0], po[0] + po[1])) != OK:
		return null
	d["grid"] = ImageTexture.create_from_image(gi)
	return d["grid"]

func _apply_grid(mat: ShaderMaterial) -> void:
	var n: String = mat.get_meta("map", "")
	var d: Dictionary = maps_data.get(n, {})
	if grid_mode == 0:
		if d.has("grid"):
			d.erase("grid")  # free the overlay texture
		mat.set_shader_parameter("grid_tex", null)
		mat.set_shader_parameter("has_grid", false)
	elif not d.is_empty():
		var g := _grid_tex(d)
		mat.set_shader_parameter("grid_tex", g)
		mat.set_shader_parameter("has_grid", g != null)
	mat.set_shader_parameter("grid_mix", 0.0 if grid_mode == 0 else 0.85)
	mat.set_shader_parameter("tex_mix", 0.0 if grid_mode == 2 else 1.0)

func _set_grid(i: int) -> void:
	grid_mode = i
	grid_pick.select(i)
	for n in map_roots:
		for c in map_roots[n].get_children():
			if c is MeshInstance3D and c.has_meta("terrain"):
				_apply_grid(c.material_override)
	_status_line()

# ---------------------------------------------------------------- seams

func _seam_pos(s: Dictionary) -> Vector3:
	var z := float(s["z"])
	if s.has("maps") and s["maps"] != null and s["maps"].size() > 0:
		var n: String = s["maps"][0]
		z += _mz(n) - float(base_z.get(n, 0.0))
	return Vector3(s["x"], z * vscale, -float(s["y"]))

func _add_seams() -> void:
	for c in seam_root.get_children():
		c.queue_free()
	for s in index["seams"]:
		var col := Color(0.31, 0.86, 1.0)
		if s["kind"] == "plan":
			col = Color(1.0, 0.59, 0.12)
		elif s.get("walk", "") == "ok":
			col = Color(0.35, 0.95, 0.45)  # carved valley, walked by A*
		elif s.get("walk", "") == "blocked":
			col = Color(1.0, 0.15, 0.15)
		elif s.has("issues") and s["issues"] != null and s["issues"].size() > 0:
			col = Color(1.0, 0.24, 0.9)
		var mk := MeshInstance3D.new()
		var sp := SphereMesh.new()
		sp.radius = 5.0
		sp.height = 10.0
		mk.mesh = sp
		var mat := StandardMaterial3D.new()
		mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		mat.albedo_color = col
		mk.material_override = mat
		mk.position = _seam_pos(s) + Vector3(0, 6, 0)
		seam_root.add_child(mk)
		var lab := Label3D.new()
		lab.text = str(int(s["n"]))
		lab.billboard = BaseMaterial3D.BILLBOARD_ENABLED
		lab.no_depth_test = true
		lab.fixed_size = true
		lab.pixel_size = 0.0012
		lab.font_size = 28
		lab.outline_size = 8
		lab.modulate = col
		lab.visibility_range_end = 1400.0
		lab.position = mk.position + Vector3(0, 12, 0)
		seam_root.add_child(lab)

# ---------------------------------------------------------------- UI

func _build_ui() -> void:
	var layer := CanvasLayer.new()
	ui_layer = layer
	add_child(layer)
	panel = PanelContainer.new()
	panel.position = Vector2(8, 8)
	panel.custom_minimum_size = Vector2(380, 0)
	panel.size = Vector2(380, 0)
	layer.add_child(panel)
	var box := VBoxContainer.new()
	panel.add_child(box)
	shot_title = Label.new()
	shot_title.position = Vector2(16, 12)
	shot_title.add_theme_font_size_override("font_size", 24)
	shot_title.add_theme_color_override("font_outline_color", Color.BLACK)
	shot_title.add_theme_constant_override("outline_size", 6)
	shot_title.visible = false
	layer.add_child(shot_title)
	var head := HBoxContainer.new()
	box.add_child(head)
	var title := Label.new()
	title.text = "GoRO seamless pilot"
	title.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	head.add_child(title)
	var mini := Button.new()
	mini.text = " _ "
	mini.tooltip_text = "Minimize the menu (H)"
	mini.custom_minimum_size = Vector2(48, 40)
	mini.pressed.connect(func(): _set_panel(false))
	head.add_child(mini)
	preset_pick = OptionButton.new()
	preset_pick.item_selected.connect(func(i): _set_preset(i))
	preset_pick.fit_to_longest_item = false
	preset_pick.clip_text = true
	preset_pick.custom_minimum_size = Vector2(370, 0)
	box.add_child(preset_pick)
	grid_pick = OptionButton.new()
	for g in GRID_MODES:
		grid_pick.add_item(g)
	grid_pick.item_selected.connect(func(i): _set_grid(i))
	grid_pick.fit_to_longest_item = false
	grid_pick.clip_text = true
	grid_pick.custom_minimum_size = Vector2(370, 0)
	box.add_child(grid_pick)
	group_pick = OptionButton.new()
	group_pick.item_selected.connect(func(i): _fill_seams(i - 1))
	group_pick.fit_to_longest_item = false
	group_pick.clip_text = true
	group_pick.custom_minimum_size = Vector2(370, 0)
	box.add_child(group_pick)
	seam_list = ItemList.new()
	seam_list.custom_minimum_size = Vector2(370, 300)
	seam_list.item_selected.connect(func(i): _jump_to_seam(shown_seams[i]))
	box.add_child(seam_list)
	status = Label.new()
	status.autowrap_mode = TextServer.AUTOWRAP_WORD
	status.custom_minimum_size = Vector2(370, 0)
	status.text = "loading..."
	box.add_child(status)
	var help := Label.new()
	help.autowrap_mode = TextServer.AUTOWRAP_WORD
	help.custom_minimum_size = Vector2(370, 0)
	help.add_theme_font_size_override("font_size", 12)
	help.text = "WASD move, Q/E down/up, right mouse drag look, wheel speed, Shift fast. H or the _ button minimizes this menu. G grid overlay (off / overlay / cells only), M model boxes, O water, V height x3, F full detail, Z next height preset (normalized, normalized + plan, raw terrain as stored, solved, per-entry)."
	box.add_child(help)
	var touch_help := Label.new()
	touch_help.autowrap_mode = TextServer.AUTOWRAP_WORD
	touch_help.custom_minimum_size = Vector2(370, 0)
	touch_help.add_theme_font_size_override("font_size", 12)
	touch_help.text = "Touch: drag on the sphere (bottom right) to rotate, drag anywhere else to move, pinch to zoom out, spread to zoom in. The _ button minimizes this menu; tap Menu to bring it back."
	box.add_child(touch_help)
	sphere = Control.new()
	sphere.mouse_filter = Control.MOUSE_FILTER_IGNORE
	sphere.visible = false
	sphere.draw.connect(_draw_sphere)
	layer.add_child(sphere)
	# the minimized menu: a small tab where the panel was, tap to restore
	panel_btn = Button.new()
	panel_btn.text = "Menu"
	panel_btn.tooltip_text = "Show the menu (H)"
	panel_btn.add_theme_font_size_override("font_size", 22)
	panel_btn.custom_minimum_size = Vector2(96, 56)
	panel_btn.position = Vector2(8, 8)
	panel_btn.visible = false
	panel_btn.pressed.connect(func(): _set_panel(true))
	layer.add_child(panel_btn)

func _status_line() -> void:
	if index.is_empty():
		return
	var total: int = index["maps"].size()
	var want := _wanted_total()
	var ld := "%d/%d maps loaded%s, " % [maps_data.size(), total, "" if want >= total else " (budget %d nearest)" % max_maps]
	if not queue.is_empty() or busy > 0:
		ld = "loading %d/%d nearest maps (%d placed), " % [maps_data.size(), want, total]
	if lost_note:
		ld = "GPU memory ran out (WebGL context lost): reloaded with a budget of %d maps. " % max_maps + ld
	status.text = "%sheight x%.0f, detail %s, %s, %s%s%s" % [ld, vscale, "full" if stride == 1 else "half", preset_pick.get_item_text(preset), GRID_MODES[grid_mode].split(" (")[0], "" if show_models else ", no models", "" if show_water else ", no water"]

func _fill_presets() -> void:
	preset_pick.clear()
	if not index.has("presets") or index["presets"] == null or index["presets"].size() == 0:
		preset_pick.add_item("heights: solved per-map offsets")
		preset_pick.disabled = true
		return
	for p in index["presets"]:
		preset_pick.add_item("heights: " + p["name"])

func _set_preset(i: int) -> void:
	preset = i
	preset_pick.select(i)
	_rebuild()

func _fill_groups() -> void:
	group_pick.clear()
	group_pick.add_item("all seams")
	for g in index["groups"]:
		group_pick.add_item(g["title"])

func _fill_seams(g: int) -> void:
	seam_list.clear()
	shown_seams.clear()
	var want := {}
	if g >= 0:
		for n in index["groups"][g]["seams"]:
			want[int(n)] = true
	for s in index["seams"]:
		if g >= 0 and not want.has(int(s["n"])):
			continue
		shown_seams.append(s)
		var mark := ""
		if s["kind"] == "plan":
			mark = "[plan] "
		elif s.get("walk", "") == "ok":
			mark = "[valley ok] "
		elif s.get("walk", "") == "blocked":
			mark = "[BLOCKED] "
		elif s.has("issues") and s["issues"] != null and s["issues"].size() > 0:
			mark = "[!] "
		seam_list.add_item("%d  %s%s" % [int(s["n"]), mark, s["label"]])
	if g >= 0 and shown_seams.size() > 0:
		_jump_to_group(shown_seams)

func _look_at_point(target: Vector3, dist: float) -> void:
	pitch = -0.75
	yaw = 0.0
	var dir := Vector3(0, sin(-pitch), cos(-pitch)) * dist
	cam.position = target + dir
	_apply_rot()

func _jump_to_seam(s: Dictionary) -> void:
	_look_at_point(_seam_pos(s), 220.0)
	var issues := ""
	if s.has("issues") and s["issues"] != null:
		issues = ", ".join(s["issues"])
	status.text = "#%d %s\n%s" % [int(s["n"]), s["label"], issues]

func _jump_to_group(list: Array) -> void:
	var lo := Vector3(INF, INF, INF)
	var hi := -lo
	for s in list:
		var p := _seam_pos(s)
		lo = lo.min(p)
		hi = hi.max(p)
	var c := (lo + hi) * 0.5
	var ext := maxf(hi.x - lo.x, hi.z - lo.z)
	_look_at_point(c, maxf(350.0, ext * 0.75 + 220.0))

func _look_from_above(list: Array) -> void:
	var lo := Vector3(INF, INF, INF)
	var hi := -lo
	for s in list:
		var p := _seam_pos(s)
		lo = lo.min(p)
		hi = hi.max(p)
	var c := (lo + hi) * 0.5
	var ext := maxf(hi.x - lo.x, hi.z - lo.z)
	pitch = -1.35
	yaw = 0.0
	var d := maxf(500.0, ext * 0.9 + 300.0)
	cam.position = c + Vector3(0, sin(-pitch), cos(-pitch)) * d
	_apply_rot()

func _jump_to_map(n: String) -> void:
	if not map_nodes.has(n):
		return
	var m: Dictionary = map_nodes[n]
	_look_at_point(Vector3(m["x"] + m["w"] * 0.5, _mz(n) * vscale, -(m["y"] + m["h"] * 0.5)), 900.0)

# ---------------------------------------------------------------- touch

## open or minimize the menu; remembered in localStorage on the web
func _set_panel(open: bool, save := true) -> void:
	panel.visible = open
	panel_btn.visible = not open
	if save and web:
		JavaScriptBridge.eval("try{localStorage.setItem('seamless-viewer.menu','%s')}catch(e){}" % ("open" if open else "min"))

func _saved_panel() -> String:
	if not web:
		return ""
	return str(JavaScriptBridge.eval("(function(){try{return localStorage.getItem('seamless-viewer.menu')||''}catch(e){return ''}})()"))

func _show_touch_ui() -> void:
	if touch_ui:
		return
	touch_ui = true
	sphere.visible = true
	# phones start with the menu minimized unless it was left open
	if _saved_panel() != "open":
		_set_panel(false, false)
	_layout_touch()

func _layout_touch() -> void:
	var full := get_viewport().get_visible_rect().size
	# phones render at device pixels: scale the UI layer so the menu and its
	# buttons come out at their CSS size, but never wider than the screen
	var dpr := 1.0
	if web:
		dpr = float(JavaScriptBridge.eval("window.devicePixelRatio || 1"))
	ui_scale = clampf(minf(dpr, (full.x - 16.0) / 392.0), 1.0, 4.0)
	ui_layer.scale = Vector2(ui_scale, ui_scale)
	var vs := full / ui_scale
	var r := clampf(minf(vs.x, vs.y) * 0.12, 44.0, 90.0)
	sphere.size = Vector2(r, r) * 2.0
	sphere.position = vs - sphere.size - Vector2(r, r) * 0.35
	# gesture coordinates are screen pixels
	touch.sphere_c = (sphere.position + Vector2(r, r)) * ui_scale
	touch.sphere_r = r * 1.15 * ui_scale  # a little slack around the drawn edge for thumbs
	sphere.queue_redraw()

func _draw_sphere() -> void:
	var r := sphere.size.x * 0.5
	var c := Vector2(r, r)
	var a := 0.55 if touch.orbiting() else 0.32
	sphere.draw_circle(c, r, Color(0.55, 0.7, 0.95, a * 0.6))
	sphere.draw_circle(c + Vector2(-r, -r) * 0.28, r * 0.45, Color(1, 1, 1, a * 0.35))
	sphere.draw_arc(c, r, 0, TAU, 64, Color(1, 1, 1, a + 0.2), 2.0, true)
	# a meridian and the equator, turned with the camera so it reads as a ball
	var e := r * absf(sin(pitch))
	sphere.draw_arc(c, r * 0.999, 0, TAU, 48, Color(1, 1, 1, a), 1.0, true)
	for k in 2:
		var pts := PackedVector2Array()
		for j in 33:
			var t := TAU * j / 32.0
			if k == 0:
				pts.append(c + Vector2(cos(t) * r, sin(t) * e))
			else:
				pts.append(c + Vector2(cos(t) * r * absf(sin(yaw)), sin(t) * r))
		sphere.draw_polyline(pts, Color(1, 1, 1, a), 1.0, true)

func _touch_blocked() -> void:
	touch.blocked.clear()
	for c in [panel, panel_btn]:
		if c.visible:
			var g: Rect2 = c.get_global_rect()
			touch.blocked.append(Rect2(g.position * ui_scale, g.size * ui_scale))

## ground distance along the view, for pan and zoom scale
func _view_dist() -> float:
	var h := maxf(cam.position.y, 30.0)
	return h / maxf(sin(-pitch), 0.25)

func _apply_touch() -> void:
	var r := touch.take_rot()
	if r != Vector2.ZERO:
		yaw -= r.x
		pitch = clampf(pitch - r.y, -1.55, 1.55)
		_apply_rot()
	var vs := get_viewport().get_visible_rect().size
	var d := _view_dist()
	var p := touch.take_pan()
	if p != Vector2.ZERO:
		# grab the ground: the point under the finger follows the finger
		var wpp := 2.0 * d * tan(deg_to_rad(cam.fov) * 0.5) / maxf(vs.y, 1.0)
		var right := Vector3(cos(yaw), 0, -sin(yaw))
		var fwd := Vector3(-sin(yaw), 0, -cos(yaw))
		cam.position += (-right * p.x + fwd * p.y) * wpp
	var z := touch.take_zoom()
	if z != 0.0:
		# move along the view by the finger ratio of the ground distance
		var step := clampf(z * d, -d * 2.0, d - 20.0)
		var np := cam.position - cam.global_transform.basis.z * step
		if np.y <= 15000.0 or step > 0:
			cam.position = np
	if touch_ui:
		sphere.queue_redraw()
	if web and Engine.get_process_frames() % 10 == 0:
		# camera state for browser tests (window.svCam)
		JavaScriptBridge.eval("window.svCam=[%f,%f,%f,%f,%f,%d,%d]" % [cam.position.x, cam.position.y, cam.position.z, yaw, pitch, int(touch_ui), int(panel.visible)])

func _input(ev: InputEvent) -> void:
	if ev is InputEventScreenTouch:
		_show_touch_ui()
		if ev.pressed:
			_touch_blocked()
			touch.press(ev.index, ev.position)
		else:
			touch.release(ev.index)
	elif ev is InputEventScreenDrag:
		touch.move(ev.index, ev.position, ev.relative)

func _apply_rot() -> void:
	cam.rotation = Vector3(pitch, yaw, 0)

# ---------------------------------------------------------------- input

func _unhandled_input(ev: InputEvent) -> void:
	if ev is InputEventMouseButton:
		if ev.button_index == MOUSE_BUTTON_RIGHT:
			looking = ev.pressed
		elif ev.button_index == MOUSE_BUTTON_WHEEL_UP and ev.pressed:
			speed = minf(speed * 1.25, 5000.0)
		elif ev.button_index == MOUSE_BUTTON_WHEEL_DOWN and ev.pressed:
			speed = maxf(speed / 1.25, 10.0)
	elif ev is InputEventMouseMotion and looking:
		yaw -= ev.relative.x * 0.004
		pitch = clampf(pitch - ev.relative.y * 0.004, -1.55, 1.55)
		_apply_rot()
	elif ev is InputEventKey and ev.pressed and not ev.echo:
		if ev.keycode == KEY_V:
			vscale = 3.0 if vscale == 1.0 else 1.0
			_rebuild()
		elif ev.keycode == KEY_Z and preset_pick.item_count > 1:
			_set_preset((preset + 1) % preset_pick.item_count)
		elif ev.keycode == KEY_F:
			stride = 1 if stride == 2 else 2
			_rebuild()
		elif ev.keycode == KEY_H:
			_set_panel(not panel.visible)
		elif ev.keycode == KEY_G:
			_set_grid((grid_mode + 1) % GRID_MODES.size())
		elif ev.keycode == KEY_M:
			show_models = not show_models
			_rebuild()
		elif ev.keycode == KEY_O:
			show_water = not show_water
			_rebuild()

func _rebuild() -> void:
	if index.is_empty():
		return
	for n in maps_data:
		_build_map(map_nodes[n])
	for c in get_children():
		if c is Label3D and c.has_meta("map"):
			_place_label(c)
	_add_seams()
	_status_line()

func _process(dt: float) -> void:
	stream_t += dt
	if stream_t > 0.4:
		stream_t = 0.0
		_stream_update()
	if not queue.is_empty():
		_pump()
		if Engine.get_process_frames() % 10 == 0:
			_status_line()
	_apply_touch()
	var v := Vector3.ZERO
	if Input.is_key_pressed(KEY_W):
		v.z -= 1
	if Input.is_key_pressed(KEY_S):
		v.z += 1
	if Input.is_key_pressed(KEY_A):
		v.x -= 1
	if Input.is_key_pressed(KEY_D):
		v.x += 1
	if Input.is_key_pressed(KEY_E):
		v.y += 1
	if Input.is_key_pressed(KEY_Q):
		v.y -= 1
	if v != Vector3.ZERO:
		var s := speed * (4.0 if Input.is_key_pressed(KEY_SHIFT) else 1.0)
		cam.position += cam.global_transform.basis * v.normalized() * s * dt

# ---------------------------------------------------------------- shots

func _snap(dir: String, name: String) -> void:
	for i in 8:
		await get_tree().process_frame
	var img := get_viewport().get_texture().get_image()
	img.save_png(dir.path_join(name))

## --shots <dir>: renders PNGs per jump-list group once every map is loaded
## (terrain, terrain + grid, grid close-up; height presets for *-height
## groups). Needs a display.
func _shots(args: Array) -> void:
	var dir: String = args[0] if args.size() > 0 else "user://shots"
	DirAccess.make_dir_recursive_absolute(dir)
	while maps_data.size() < _wanted_total() or busy > 0:
		await get_tree().process_frame
	vscale = 3.0
	_rebuild()
	panel.visible = false
	shot_title.visible = true
	var only: Array = String(args[1]).split(",") if args.size() > 1 else []
	for gi in index["groups"].size():
		var g: Dictionary = index["groups"][gi]
		if only.size() > 0 and not only.has(g["name"]):
			continue
		group_pick.select(gi + 1)
		_fill_seams(gi)
		_set_grid(0)
		shot_title.text = "%s  (terrain, height x3; orange = plan entry, green = valley walked by A*, magenta = crossing with issues, cyan = clean)" % g["title"]
		await _snap(dir, "seam-%s.png" % g["name"])
		_set_grid(1)
		shot_title.text = "%s  (GAT grid: owner colour, red = claimed by two maps, yellow = seam, orange = blocked seam, magenta = flattened edge, green = carved valley, white = plan region)" % g["title"]
		await _snap(dir, "seam-%s-grid.png" % g["name"])
		var close: Dictionary = {}
		for s in shown_seams:
			if s["kind"] == "crossing":
				close = s
				break
		if close.is_empty() and shown_seams.size() > 0:
			close = shown_seams[0]
		if not close.is_empty():
			_look_at_point(_seam_pos(close), 160.0)
			shot_title.text = "%s  - cell grid at seam #%d %s" % [g["title"], int(close["n"]), close["label"]]
			await _snap(dir, "seam-%s-grid-close.png" % g["name"])
		if shown_seams.size() > 0:
			_look_from_above(shown_seams)
			_set_grid(0)
			shot_title.text = "%s  (from above; green markers = joins A* walked)" % g["title"]
			await _snap(dir, "seam-%s-top.png" % g["name"])
			_set_grid(1)
			shot_title.text = "%s  (from above, GAT grid; green cells = carved valley)" % g["title"]
			await _snap(dir, "seam-%s-top-grid.png" % g["name"])
		_set_grid(0)
	# args[2]: comma list of seam numbers or labels for close-ups
	# (terrain from two angles + grid), e.g. "161,gef_fild05 / gef_fild07"
	var close_list: Array = String(args[2]).split(",") if args.size() > 2 else []
	for want in close_list:
		var hit: Dictionary = {}
		if want.begins_with("map:"):
			# map:NAME or map:NAME@x;y (local GAT cell): a close-up of any map
			var spec: String = want.substr(4)
			var mn: String = spec.get_slice("@", 0)
			if map_nodes.has(mn):
				var m: Dictionary = map_nodes[mn]
				var lx := float(m["w"]) * 0.5
				var ly := float(m["h"]) * 0.5
				if spec.contains("@"):
					var xy: String = spec.get_slice("@", 1)
					lx = float(xy.get_slice(";", 0))
					ly = float(xy.get_slice(";", 1))
				hit = {"n": 0, "label": spec, "x": float(m["x"]) + lx, "y": float(m["y"]) + ly, "z": _mz(mn), "tag": "map-" + spec.replace("@", "-").replace(";", "-")}
		for s in index["seams"]:
			if not hit.is_empty():
				break
			if str(int(s["n"])) == want or s["label"] == want:
				hit = s
				break
		if hit.is_empty():
			continue
		group_pick.select(0)
		_fill_seams(-1)
		var tag: String = hit.get("tag", "seam%d" % int(hit["n"]))
		_set_grid(0)
		_look_at_point(_seam_pos(hit), 170.0)
		shot_title.text = "seam #%d %s  (terrain, height x3)" % [int(hit["n"]), hit["label"]]
		await _snap(dir, "%s.png" % tag)
		pitch = -0.32
		cam.position = _seam_pos(hit) + Vector3(0, sin(0.32), cos(0.32)) * 140.0
		_apply_rot()
		shot_title.text = "seam #%d %s  (terrain, low angle, height x3)" % [int(hit["n"]), hit["label"]]
		await _snap(dir, "%s-low.png" % tag)
		_set_grid(1)
		_look_at_point(_seam_pos(hit), 170.0)
		shot_title.text = "seam #%d %s  (GAT grid)" % [int(hit["n"]), hit["label"]]
		await _snap(dir, "%s-grid.png" % tag)
		# straight down from 220 cells
		pitch = -1.45
		yaw = 0.0
		cam.position = _seam_pos(hit) + Vector3(0, sin(1.45), cos(1.45)) * 220.0
		_apply_rot()
		shot_title.text = "seam #%d %s  (GAT grid, from above)" % [int(hit["n"]), hit["label"]]
		await _snap(dir, "%s-above-grid.png" % tag)
		_set_grid(0)
		shot_title.text = "seam #%d %s  (terrain, from above, height x3)" % [int(hit["n"]), hit["label"]]
		await _snap(dir, "%s-above.png" % tag)
	for gi in index["groups"].size():
		var g: Dictionary = index["groups"][gi]
		if not String(g["name"]).ends_with("-height") or (only.size() > 0 and not only.has(g["name"])):
			continue
		for pi in preset_pick.item_count:
			_set_preset(pi)
			shot_title.text = "%s  - %s  (height x3)" % [g["title"], preset_pick.get_item_text(pi)]
			group_pick.select(gi + 1)
			_fill_seams(gi)
			await _snap(dir, "seam-%s-preset%d.png" % [g["name"], pi])
	get_tree().quit()
