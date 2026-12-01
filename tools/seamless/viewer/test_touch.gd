extends SceneTree
## godot --headless --path tools/seamless/viewer --script res://test_touch.gd
var fails := 0

func check(c: bool, what: String) -> void:
	if not c:
		fails += 1
		print("FAIL ", what)

func _init() -> void:
	var g := TouchGestures.new()
	g.sphere_c = Vector2(900, 700)
	g.sphere_r = 80
	g.blocked = [Rect2(0, 0, 300, 400)]
	# pinch together -> zoom out
	g.press(0, Vector2(300, 500))
	g.press(1, Vector2(700, 500))
	g.move(0, Vector2(400, 500), Vector2(100, 0))
	g.move(1, Vector2(600, 500), Vector2(-100, 0))
	var z := g.take_zoom()
	check(absf(z - log(0.5)) < 1e-4, "pinch in = log 0.5, got %f" % z)
	check(g.take_rot() == Vector2.ZERO and g.take_pan() == Vector2.ZERO, "pinch neither rotates nor pans")
	g.move(0, Vector2(100, 500), Vector2(-300, 0))
	check(g.take_zoom() > 0, "spread zooms in")
	g.release(0)
	check(g.mode == g.PAN, "one finger left pans")
	g.release(1)
	check(g.mode == g.IDLE, "idle after release")
	# drag off the sphere pans, never rotates
	g.press(0, Vector2(500, 500))
	g.move(0, Vector2(540, 470), Vector2(40, -30))
	check(g.take_pan() == Vector2(40, -30), "drag pans")
	check(g.take_rot() == Vector2.ZERO, "drag does not rotate")
	g.release(0)
	# drag that starts on the sphere orbits, even when it leaves the sphere
	g.press(3, Vector2(900, 700))
	check(g.orbiting(), "sphere touch orbits")
	g.move(3, Vector2(700, 650), Vector2(-200, -50))
	var r := g.take_rot()
	check(absf(r.x + 200 * g.ROT_PER_PX) < 1e-6 and absf(r.y + 50 * g.ROT_PER_PX) < 1e-6, "orbit rot %s" % r)
	check(g.take_pan() == Vector2.ZERO, "orbit does not pan")
	# a second finger elsewhere pans while orbiting, no pinch
	g.press(4, Vector2(400, 500))
	g.move(4, Vector2(410, 500), Vector2(10, 0))
	check(g.take_pan() == Vector2(10, 0) and g.take_zoom() == 0.0, "orbit + pan finger")
	g.release(3)
	g.release(4)
	check(not g.orbiting() and g.mode == g.IDLE, "all released")
	# UI panel area is ignored
	check(not g.press(5, Vector2(100, 100)), "panel touch ignored")
	g.move(5, Vector2(150, 100), Vector2(50, 0))
	check(g.take_pan() == Vector2.ZERO, "panel drag ignored")
	print("touch tests: ", "PASS" if fails == 0 else "%d FAIL" % fails)
	quit(1 if fails else 0)
