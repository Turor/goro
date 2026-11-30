extends Node3D
## GoRO seamless pilot: shows every placed overworld map as a GAT heightfield
## at its solved world position, with numbered seam markers, a fly camera and
## a seam jump list. Data comes from `seamless plan -export data`.
##
## World mapping: cell x -> +X, cell y (north) -> -Z, height (cells) -> +Y.

const DATA := "res://data/"
const COL_UNWALK := Color(0.16, 0.17, 0.2)
const COL_TOWN := Color(0.84, 0.70, 0.36)
const COL_NEW := Color(0.95, 0.36, 0.78)
const FIELD_COLS := [Color(0.35, 0.59, 0.38), Color(0.27, 0.48, 0.59), Color(0.59, 0.50, 0.31), Color(0.47, 0.38, 0.59), Color(0.31, 0.55, 0.51), Color(0.59, 0.39, 0.38)]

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
var map_nodes := {}
var stride := 2
var panel: PanelContainer
var shot_title: Label
var preset_pick: OptionButton
var preset := 0
var base_z := {}

func _ready() -> void:
	var env := WorldEnvironment.new()
	var e := Environment.new()
	e.background_mode = Environment.BG_COLOR
	e.background_color = Color(0.07, 0.08, 0.1)
	e.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	e.ambient_light_color = Color(0.55, 0.57, 0.62)
	e.ambient_light_energy = 0.7
	env.environment = e
	add_child(env)
	var sun := DirectionalLight3D.new()
	sun.rotation_degrees = Vector3(-55, -35, 0)
	sun.light_energy = 1.1
	add_child(sun)
	cam = Camera3D.new()
	cam.far = 20000.0
	cam.near = 1.0
	cam.fov = 60.0
	add_child(cam)
	_build_ui()
	var txt := FileAccess.get_file_as_string(DATA + "index.json")
	if txt == "":
		status.text = "no data/index.json: run `seamless plan -export viewer/data` first"
		return
	index = JSON.parse_string(txt)
	stride = 2
	for m in index["maps"]:
		base_z[m["name"]] = float(m["z"])
	_fill_presets()
	for m in index["maps"]:
		_add_map(m)
	_add_seams()
	_fill_groups()
	_fill_seams(-1)
	_jump_to_map("prontera")
	var args := OS.get_cmdline_user_args()
	if args.size() > 0 and args[0] == "--shots":
		_shots.call_deferred(args.slice(1))

# ---------------------------------------------------------------- maps

## _mz is a map's height offset under the current preset: the solved
## offset, or 0 for raw terrain, minus the preset's drop for that map.
func _mz(n: String) -> float:
	var z: float = base_z.get(n, 0.0)
	if not index.has("presets") or index["presets"] == null or preset >= index["presets"].size():
		return z
	var p: Dictionary = index["presets"][preset]
	if p.get("raw", false):
		z = 0.0
	var d = p.get("drop")
	if d != null and d.has(n):
		z -= float(d[n])
	return z

func _map_color(m: Dictionary) -> Color:
	if m["class"] == "new":
		return COL_NEW
	if m["class"] == "town":
		return COL_TOWN
	return FIELD_COLS[int(m["name"].hash()) % FIELD_COLS.size()]

func _add_map(m: Dictionary) -> void:
	var buf := FileAccess.get_file_as_bytes(DATA + m["file"])
	if buf.size() < 10:
		return
	var w := buf.decode_u16(4)
	var h := buf.decode_u16(6)
	var step := buf.decode_u16(8)
	var walk_off := 10 + 2 * w * h
	var sw := (w + stride - 1) / stride
	var sh := (h + stride - 1) / stride
	var cell := float(step * stride)
	var ox := float(m["x"])
	var oy := float(m["y"])
	var oz := _mz(m["name"])
	var base := _map_color(m)
	var verts := PackedVector3Array()
	var cols := PackedColorArray()
	var norms := PackedVector3Array()
	verts.resize(sw * sh)
	cols.resize(sw * sh)
	norms.resize(sw * sh)
	var hs := PackedFloat32Array()
	hs.resize(sw * sh)
	var walk := PackedByteArray()
	walk.resize(sw * sh)
	for j in sh:
		for i in sw:
			var si := mini(j * stride, h - 1) * w + mini(i * stride, w - 1)
			var hv := (float(buf.decode_s16(10 + 2 * si)) / 4.0 + oz) * vscale
			var k := j * sw + i
			hs[k] = hv
			walk[k] = buf[walk_off + si]
			verts[k] = Vector3(ox + i * cell, hv, -(oy + j * cell))
	for j in sh:
		for i in sw:
			var k := j * sw + i
			var hl := hs[j * sw + maxi(i - 1, 0)]
			var hr := hs[j * sw + mini(i + 1, sw - 1)]
			var hd := hs[maxi(j - 1, 0) * sw + i]
			var hu := hs[mini(j + 1, sh - 1) * sw + i]
			norms[k] = Vector3(hl - hr, 2.0 * cell, hu - hd).normalized()
			if walk[k] != 0:
				cols[k] = base
			else:
				cols[k] = COL_UNWALK
	var idx := PackedInt32Array()
	for j in sh - 1:
		for i in sw - 1:
			var a := j * sw + i
			var b := a + 1
			var c := a + sw
			var d := c + 1
			if walk[a] + walk[b] + walk[c] + walk[d] == 0:
				continue
			# counter-clockwise seen from above (+Y), Z grows south
			idx.append_array([a, b, c, b, d, c])
	var arr := []
	arr.resize(Mesh.ARRAY_MAX)
	arr[Mesh.ARRAY_VERTEX] = verts
	arr[Mesh.ARRAY_NORMAL] = norms
	arr[Mesh.ARRAY_COLOR] = cols
	arr[Mesh.ARRAY_INDEX] = idx
	var mesh := ArrayMesh.new()
	if idx.size() > 0:
		mesh.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, arr)
	var mat := StandardMaterial3D.new()
	mat.vertex_color_use_as_albedo = true
	mat.cull_mode = BaseMaterial3D.CULL_DISABLED
	mat.roughness = 0.95
	var mi := MeshInstance3D.new()
	mi.mesh = mesh
	mi.material_override = mat
	add_child(mi)
	# outline and name
	var outline := MeshInstance3D.new()
	var im := ImmediateMesh.new()
	var y0 := oz * vscale
	im.surface_begin(Mesh.PRIMITIVE_LINE_STRIP)
	for p in [Vector2(0, 0), Vector2(m["w"], 0), Vector2(m["w"], m["h"]), Vector2(0, m["h"]), Vector2(0, 0)]:
		im.surface_add_vertex(Vector3(ox + p.x, y0, -(oy + p.y)))
	im.surface_end()
	outline.mesh = im
	var lm := StandardMaterial3D.new()
	lm.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	lm.albedo_color = Color(0.45, 0.48, 0.55)
	outline.material_override = lm
	add_child(outline)
	var lab := Label3D.new()
	lab.text = m["name"] + (" (new)" if m["class"] == "new" else "")
	lab.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	lab.pixel_size = 0.6
	lab.font_size = 48
	lab.outline_size = 12
	lab.modulate = Color(0.92, 0.93, 0.96)
	lab.visibility_range_end = 2500.0
	lab.position = Vector3(ox + m["w"] * 0.5, y0 + 40.0, -(oy + m["h"] * 0.5))
	add_child(lab)
	map_nodes[m["name"]] = m

# ---------------------------------------------------------------- seams

func _seam_pos(s: Dictionary) -> Vector3:
	var z := float(s["z"])
	if s.has("maps") and s["maps"] != null and s["maps"].size() > 0:
		var n: String = s["maps"][0]
		z += _mz(n) - float(base_z.get(n, 0.0))
	return Vector3(s["x"], z * vscale, -float(s["y"]))

func _add_seams() -> void:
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
		add_child(mk)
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
		add_child(lab)

# ---------------------------------------------------------------- UI

func _build_ui() -> void:
	var layer := CanvasLayer.new()
	add_child(layer)
	panel = PanelContainer.new()
	panel.position = Vector2(8, 8)
	panel.custom_minimum_size = Vector2(380, 0)
	layer.add_child(panel)
	var box := VBoxContainer.new()
	panel.add_child(box)
	shot_title = Label.new()
	shot_title.position = Vector2(16, 12)
	shot_title.add_theme_font_size_override("font_size", 26)
	shot_title.add_theme_color_override("font_outline_color", Color.BLACK)
	shot_title.add_theme_constant_override("outline_size", 6)
	shot_title.visible = false
	layer.add_child(shot_title)
	var title := Label.new()
	title.text = "GoRO seamless pilot"
	box.add_child(title)
	preset_pick = OptionButton.new()
	preset_pick.item_selected.connect(func(i): _set_preset(i))
	box.add_child(preset_pick)
	group_pick = OptionButton.new()
	group_pick.item_selected.connect(func(i): _fill_seams(i - 1))
	box.add_child(group_pick)
	seam_list = ItemList.new()
	seam_list.custom_minimum_size = Vector2(370, 420)
	seam_list.item_selected.connect(func(i): _jump_to_seam(shown_seams[i]))
	box.add_child(seam_list)
	status = Label.new()
	status.autowrap_mode = TextServer.AUTOWRAP_WORD
	status.custom_minimum_size = Vector2(370, 0)
	status.text = "WASD move, Q/E down/up, right mouse drag look, wheel speed, Shift fast, V height x3, F detail near camera, Z next height preset (top list)"
	box.add_child(status)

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

func _rebuild() -> void:
	for c in get_children():
		if c is MeshInstance3D or c is Label3D:
			c.queue_free()
	map_nodes.clear()
	for m in index["maps"]:
		_add_map(m)
	_add_seams()
	status.text = "height x%.0f, detail %s, %s" % [vscale, "full" if stride == 1 else "half", preset_pick.get_item_text(preset)]

func _process(dt: float) -> void:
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

## --shots <dir>: renders one PNG per jump-list group (needs a display).
func _shots(args: Array) -> void:
	var dir: String = args[0] if args.size() > 0 else "user://shots"
	DirAccess.make_dir_recursive_absolute(dir)
	vscale = 3.0
	_rebuild()
	panel.visible = false
	shot_title.visible = true
	for gi in index["groups"].size():
		shot_title.text = "%s  (height x3; orange = plan entry, magenta = crossing with issues, cyan = clean)" % index["groups"][gi]["title"]
		group_pick.select(gi + 1)
		_fill_seams(gi)
		for i in 8:
			await get_tree().process_frame
		var img := get_viewport().get_texture().get_image()
		img.save_png(dir.path_join("seam-%s.png" % index["groups"][gi]["name"]))
	# every height preset over the groups that ask for it (name ends in -height)
	for gi in index["groups"].size():
		var g: Dictionary = index["groups"][gi]
		if not String(g["name"]).ends_with("-height"):
			continue
		for pi in preset_pick.item_count:
			_set_preset(pi)
			shot_title.text = "%s  - %s  (height x3)" % [g["title"], preset_pick.get_item_text(pi)]
			group_pick.select(gi + 1)
			_fill_seams(gi)
			for i in 8:
				await get_tree().process_frame
			var img := get_viewport().get_texture().get_image()
			img.save_png(dir.path_join("seam-%s-preset%d.png" % [g["name"], pi]))
	get_tree().quit()
