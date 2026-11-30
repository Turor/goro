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
const FETCHERS := 4
const GRID_MODES := ["grid off", "grid overlay (owner, red = claimed by two maps, yellow = seam, orange = blocked seam, magenta = flattened edge, white = plan region)", "grid only (cell lines, no texture)"]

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
var show_water := true
var shader: Shader
var seam_root: Node3D
var web := false
var base_url := ""
var queue: Array = []
var busy := 0
var loaded := 0
var waiting_index := true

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
	web = OS.has_feature("web")
	if web:
		var href = JavaScriptBridge.eval("window.location.href.split('#')[0].split('?')[0]")
		base_url = String(href).get_base_dir() + "/data/"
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
	# nearest first from the start view
	var c := Vector2(cam.position.x, -cam.position.z)
	var order: Array = index["maps"].duplicate()
	order.sort_custom(func(a, b): return _dist(a, c) < _dist(b, c))
	for m in order:
		queue.append(m)
	var args := OS.get_cmdline_user_args()
	if args.size() > 0 and args[0] == "--shots":
		_shots.call_deferred(args.slice(1))

func _dist(m: Dictionary, c: Vector2) -> float:
	return Vector2(float(m["x"]) + m["w"] * 0.5, float(m["y"]) + m["h"] * 0.5).distance_to(c)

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
			_fetch(m["file"], func(buf: PackedByteArray):
				busy -= 1
				_got_map(m, buf))
	else:
		for i in 3:
			if queue.is_empty():
				break
			var m: Dictionary = queue.pop_front()
			_got_map(m, FileAccess.get_file_as_bytes(DATA + m["file"]))

func _got_map(m: Dictionary, buf: PackedByteArray) -> void:
	loaded += 1
	var d := _parse_swm(buf)
	if d.is_empty():
		push_warning("%s: %d bytes, not SWM2" % [m["file"], buf.size()])
		return
	maps_data[m["name"]] = d
	_build_map(m)
	if queue.is_empty() and busy == 0:
		_status_line()
		print("streamed %d maps (%d built), camera at %s" % [loaded, maps_data.size(), cam.position])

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
	if jl > 0:
		var img := Image.new()
		if img.load_jpg_from_buffer(buf.slice(o, o + jl)) == OK:
			img.generate_mipmaps()
			d["albedo"] = ImageTexture.create_from_image(img)
	o += jl
	var gl := buf.decode_u32(o)
	o += 4
	if gl > 0:
		var gi := Image.new()
		if gi.load_png_from_buffer(buf.slice(o, o + gl)) == OK:
			d["grid"] = ImageTexture.create_from_image(gi)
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
	if m["class"] == "town":
		return Color(0.78, 0.68, 0.45)
	return Color(0.45, 0.52, 0.42)

func _add_label(m: Dictionary) -> void:
	var lab := Label3D.new()
	lab.text = m["name"] + (" (new)" if m["class"] == "new" else "")
	lab.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	lab.pixel_size = 0.6
	lab.font_size = 48
	lab.outline_size = 12
	lab.modulate = Color(0.92, 0.93, 0.96)
	lab.visibility_range_end = 2500.0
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
	var buf: PackedByteArray = d["buf"]
	var w: int = d["w"]
	var h: int = d["h"]
	var step: int = d["step"]
	var hoff: int = d["hs"]
	if _raw_mode() and d["raw"] >= 0:
		hoff = d["raw"]
	var walk_off: int = d["walk"]
	var sw := (w + stride - 1) / stride
	var sh := (h + stride - 1) / stride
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
			var cx := minf(i * cell, mw - 1)
			var cy := minf(j * cell, mh - 1)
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
	for j in sh - 1:
		for i in sw - 1:
			var a := j * sw + i
			var c := a + sw
			idx[q] = a; idx[q + 1] = a + 1; idx[q + 2] = c
			idx[q + 3] = a + 1; idx[q + 4] = c + 1; idx[q + 5] = c
			q += 6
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
	if d.has("albedo"):
		mat.set_shader_parameter("albedo_tex", d["albedo"])
		mat.set_shader_parameter("has_albedo", true)
	if d.has("grid"):
		mat.set_shader_parameter("grid_tex", d["grid"])
		mat.set_shader_parameter("has_grid", true)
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
	var lm := StandardMaterial3D.new()
	lm.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	lm.albedo_color = Color(0.45, 0.48, 0.55)
	outline.material_override = lm
	root.add_child(outline)
	# water plane
	var wz: float = d["water"]
	if show_water and not is_nan(wz):
		var wm := MeshInstance3D.new()
		var pm := PlaneMesh.new()
		pm.size = Vector2(mw, mh)
		wm.mesh = pm
		var wmat := StandardMaterial3D.new()
		wmat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		wmat.albedo_color = Color(0.16, 0.42, 0.78, 0.55)
		wmat.cull_mode = BaseMaterial3D.CULL_DISABLED
		wmat.roughness = 0.2
		wm.material_override = wmat
		wm.position = Vector3(ox + mw * 0.5, (wz + oz) * vscale, -(oy + mh * 0.5))
		root.add_child(wm)
	# model boxes (simplified RSW models)
	var nm: int = d["nmodels"]
	if show_models and nm > 0:
		var mm := MultiMesh.new()
		mm.transform_format = MultiMesh.TRANSFORM_3D
		mm.mesh = BoxMesh.new()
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
		var bmat := StandardMaterial3D.new()
		bmat.albedo_color = Color(0.58, 0.52, 0.44)
		bmat.roughness = 0.9
		mmi.material_override = bmat
		mmi.visibility_range_end = 3000.0
		root.add_child(mmi)
	add_child(root)
	map_roots[n] = root

func _apply_grid(mat: ShaderMaterial) -> void:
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
	var title := Label.new()
	title.text = "GoRO seamless pilot"
	box.add_child(title)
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
	help.text = "WASD move, Q/E down/up, right mouse drag look, wheel speed, Shift fast. H hides this panel. G grid overlay (off / overlay / cells only), M model boxes, O water, V height x3, F full detail, Z next height preset (normalized, normalized + plan, raw terrain as stored, solved, per-entry)."
	box.add_child(help)

func _status_line() -> void:
	if index.is_empty():
		return
	var total: int = index["maps"].size()
	var ld := "" if loaded >= total else "loading %d/%d maps, " % [loaded, total]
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

func _jump_to_map(n: String) -> void:
	if not map_nodes.has(n):
		return
	var m: Dictionary = map_nodes[n]
	_look_at_point(Vector3(m["x"] + m["w"] * 0.5, _mz(n) * vscale, -(m["y"] + m["h"] * 0.5)), 900.0)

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
			panel.visible = not panel.visible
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
	if not queue.is_empty():
		_pump()
		if Engine.get_process_frames() % 10 == 0:
			_status_line()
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
	while not queue.is_empty() or busy > 0:
		await get_tree().process_frame
	vscale = 3.0
	_rebuild()
	panel.visible = false
	shot_title.visible = true
	for gi in index["groups"].size():
		var g: Dictionary = index["groups"][gi]
		group_pick.select(gi + 1)
		_fill_seams(gi)
		_set_grid(0)
		shot_title.text = "%s  (terrain, height x3; orange = plan entry, magenta = crossing with issues, cyan = clean)" % g["title"]
		await _snap(dir, "seam-%s.png" % g["name"])
		_set_grid(1)
		shot_title.text = "%s  (GAT grid: owner colour, red = claimed by two maps, yellow = seam, orange = blocked seam, magenta = flattened edge, white = plan region)" % g["title"]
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
		_set_grid(0)
	for gi in index["groups"].size():
		var g: Dictionary = index["groups"][gi]
		if not String(g["name"]).ends_with("-height"):
			continue
		for pi in preset_pick.item_count:
			_set_preset(pi)
			shot_title.text = "%s  - %s  (height x3)" % [g["title"], preset_pick.get_item_text(pi)]
			group_pick.select(gi + 1)
			_fill_seams(gi)
			await _snap(dir, "seam-%s-preset%d.png" % [g["name"], pi])
	get_tree().quit()
