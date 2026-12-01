import bpy, time, sys, resource
t0 = float(sys.argv[sys.argv.index("--") + 1])
def P(*a): print("BENCH", *a, flush=True)
P("open %.1fs" % (time.time() - t0))
ob = bpy.context.active_object
P("active", ob.name, ob.mode, len(ob.data.vertices), "verts", len(ob.data.polygons), "faces")
win = bpy.context.window_manager.windows[0]; scr = win.screen
area = [a for a in scr.areas if a.type == 'VIEW_3D'][0]
region = [r for r in area.regions if r.type == 'WINDOW'][0]
t = time.time()
with bpy.context.temp_override(window=win, screen=scr, area=area, region=region):
    bpy.ops.object.mode_set(mode='OBJECT')
    t1 = time.time()
    bpy.ops.object.mode_set(mode='SCULPT')
P("sculpt mode off %.1fs, on %.1fs" % (t1 - t, time.time() - t1))
t = time.time()
with bpy.context.temp_override(window=win, screen=scr, area=area, region=region):
    bpy.ops.ed.undo_push(message="bench")
P("undo push %.1fs" % (time.time() - t))
P("peak rss %.0f MB" % (resource.getrusage(resource.RUSAGE_SELF).ru_maxrss / 1024))
