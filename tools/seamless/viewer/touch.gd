class_name TouchGestures
extends RefCounted
## Touch gestures for the seamless viewer (mobile web, t465u/t466u). Pure
## logic: feed it touch presses/moves, read back what the camera should do;
## main.gd applies the results.
##
## - a finger that starts on the rotation sphere orbits the camera
##   (trackball: x drag = yaw, y drag = pitch)
## - one finger dragging anywhere else grabs the ground and pans
## - two fingers: together = zoom out, apart = zoom in (log of the
##   finger-distance ratio, so the zoom follows the fingers smoothly)
## - touches that start on the UI panel are ignored (the panel takes them)

const ROT_PER_PX := 0.006  # radians of yaw/pitch per pixel dragged on the sphere

enum { IDLE, ORBIT, PAN, PINCH }

var mode := IDLE
var pts := {}  # index -> Vector2 (fingers this class owns)
var orbit_finger := -1
var pinch_d := 0.0
var sphere_c := Vector2.ZERO
var sphere_r := 0.0  # 0 = no sphere
var blocked: Array[Rect2] = []  # screen areas owned by the UI
# outputs, consumed by take_*()
var rot := Vector2.ZERO
var pan := Vector2.ZERO  # finger pixels dragged (grab-the-ground)
var zoom := 0.0  # > 0 zoom in, < 0 zoom out

func on_sphere(pos: Vector2) -> bool:
	return sphere_r > 0.0 and pos.distance_to(sphere_c) <= sphere_r

func press(i: int, pos: Vector2) -> bool:
	for r in blocked:
		if r.has_point(pos):
			return false
	if on_sphere(pos) and orbit_finger < 0:
		# the sphere finger orbits on its own and never joins a pinch
		orbit_finger = i
		return true
	pts[i] = pos
	if pts.size() == 1:
		mode = PAN
	elif pts.size() == 2:
		mode = PINCH
		pinch_d = _dist()
	return true

func release(i: int) -> void:
	if i == orbit_finger:
		orbit_finger = -1
		return
	pts.erase(i)
	if pts.is_empty():
		mode = IDLE
	elif pts.size() == 1:
		mode = PAN  # the remaining finger keeps panning from where it is

func move(i: int, pos: Vector2, rel: Vector2) -> void:
	if i == orbit_finger:
		rot += rel
		return
	if not pts.has(i):
		return
	pts[i] = pos
	if mode == PAN:
		pan += rel
	elif mode == PINCH and pts.size() >= 2:
		var d := _dist()
		if pinch_d > 1.0 and d > 1.0:
			zoom += log(d / pinch_d)
		pinch_d = d

func orbiting() -> bool:
	return orbit_finger >= 0

func take_rot() -> Vector2:
	var r := rot * ROT_PER_PX
	rot = Vector2.ZERO
	return r

func take_pan() -> Vector2:
	var p := pan
	pan = Vector2.ZERO
	return p

func take_zoom() -> float:
	var z := zoom
	zoom = 0.0
	return z

func _dist() -> float:
	var v: Array = pts.values()
	return (v[0] as Vector2).distance_to(v[1])
