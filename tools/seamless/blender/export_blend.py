"""Build the hand-sculpt .blend from a seamless sculpt dump (t471u).

    blender -b --factory-startup --app-template Sculpting \
        --python tools/seamless/blender/export_blend.py -- \
        --dump world-dump.npz --out seamless-world.blend

One terrain mesh object per placement group (the whole stitched world in
one file), one vertex per GAT cell sample, quads between them. Layers:
  cell (int)       flat grid index: the importer's topology check
  orig_z (float)   height at export: the importer's delta base
  flags (int)      walk 1, water 2, city/vanilla 4, locked 8, rim 16,
                   portal corridor 32, fill patch 64, double claim 128
  map (int)        owner map index (scene property seamless_maps)
  terrain (color)  walkable green, cliff brown, water blue, city purple,
                   portal corridor orange, world rim red, fill tan
  maps (color)     one colour per owner map (map borders)
  .sculpt_mask     1 on locked vertices: brushes cannot move them
  .sculpt_face_set one face set per owner map (H isolates one)
  vertex group 'locked'
Water planes per map (collection "Water (locked)"), map name labels, a
README text block, sculpt mode with the Smooth brush and Lock X/Y on.
"""

import argparse
import json
import os
import sys
import time

import bpy
import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import sculpt_core as sc  # noqa: E402

README = """SEAMLESS WORLD - HAND SCULPTING (t471u)
=========================================

What this is
  The whole stitched GoRO seamless overworld, one vertex per GAT cell
  (1 Blender unit = 1 cell; x east, y north, z up, heights in cells).
  One terrain object per placement group ("terrain.<anchor map>"); the
  big one is the main continent. Exported from plan commit {commit},
  build {build}.

How to sculpt
  - The file opens in Sculpt mode with the Smooth brush. F = brush size,
    Shift+F = strength, Ctrl+Z / Ctrl+Shift+Z = undo / redo.
  - Flatten: pick "Flatten/Contrast" in the brush shelf (Shift+Space or
    the asset shelf at the bottom). Set its Plane to "Z" (Brush settings >
    Plane) to level ground horizontally.
  - ONLY MOVE VERTICES UP AND DOWN. Sculpt > Options > Lock X and Lock Y
    are already on: keep them on. Sideways moves are rejected on import.
  - Do NOT use Dyntopo, Remesh, Multires, Decimate or delete anything: the
    vertex count and the "cell" layer must stay intact.
  - To work on one area fast: hover a map and press H (hide all other face
    sets = maps); Alt+H shows everything again.

What is protected (masked dark, red/orange/purple in the colours)
  - cities and gef_fild13 (purple)
  - the world rim, 2 cells (red)
  - portal corridors: the straight +-10 columns at every crossing (orange)
  These carry a sculpt mask so brushes skip them. If you clear the mask
  (Alt+M) and edit them anyway, the import puts them back and says so.
  Water planes (collection "Water (locked)") and map labels are not
  selectable; hide them in the outliner if they are in the way.

Colours (Viewport Shading > Attribute)
  terrain: green walkable, brown cliff/blocked, blue water, purple city,
  tan void-fill patch, orange portal corridor, red rim.
  Switch the active colour attribute to "maps" (Object Data > Color
  Attributes) to see each map's own colour and the map borders.

Autosave, undo, versions (Blender preferences, per user, not in this file)
  Edit > Preferences > Save & Load:
    - Auto Save: Timer on. With a file this size use 5 minutes.
      Auto-saves go to /tmp/<pid>_autosave.blend (File > Recover >
      Auto Save after a crash).
    - Save Versions: 2 or more (keeps .blend1, .blend2 backups on Ctrl+S).
  Edit > Preferences > System > Undo Steps: 64 is fine for sculpting.
  Save often with Ctrl+S.

Handing it back
  Save it as ~/Work/seamless-blender/seamless-world-edited.blend (or any
  name in ~/Work/seamless-blender/) and tell the agent. It imports the
  heights as a plan override (tools/seamless/overrides/sculpt-*.npz), runs
  the seamless pipeline and its checks (water levels, walkable paths,
  slopes, cliff continuity) and redeploys the seamless viewer.
"""


def parse():
    argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
    ap = argparse.ArgumentParser()
    ap.add_argument("--dump", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--groups", default="", help="comma list of group indexes (default all)")
    ap.add_argument("--no-labels", action="store_true")
    ap.add_argument("--no-compress", action="store_true")
    return ap.parse_args(argv)


def log(*a):
    print("[export_blend]", *a, flush=True)


def terrain_colours(flags):
    n = len(flags)
    c = np.empty((n, 4), dtype=np.float32)
    c[:] = (0.51, 0.43, 0.35, 1.0)  # blocked / cliff
    walk = (flags & sc.F_WALK) != 0
    c[walk] = (0.47, 0.67, 0.35, 1.0)
    c[(flags & sc.F_FILL) != 0] = (0.72, 0.64, 0.48, 1.0)
    c[(flags & sc.F_WATER) != 0] = (0.24, 0.43, 0.78, 1.0)
    town = (flags & sc.F_TOWN) != 0
    c[town] = (0.62, 0.45, 0.72, 1.0)
    c[town & ~walk] = (0.42, 0.30, 0.50, 1.0)
    c[(flags & sc.F_PORTAL) != 0] = (0.90, 0.58, 0.16, 1.0)
    c[(flags & sc.F_RIM) != 0] = (0.80, 0.22, 0.22, 1.0)
    return c


def map_colours(owner):
    hue = (owner.astype(np.float64) * 0.618033988749895) % 1.0
    s, v = 0.55, 0.85
    i = np.floor(hue * 6).astype(int) % 6
    f = hue * 6 - np.floor(hue * 6)
    p, q, t = v * (1 - s), v * (1 - s * f), v * (1 - s * (1 - f))
    r = np.choose(i, [v, q, p, p, t, v])
    g = np.choose(i, [t, v, v, q, p, p])
    b = np.choose(i, [p, p, t, v, v, q])
    return np.stack([r, g, b, np.ones_like(r)], axis=1).astype(np.float32)


def set_colour(me, name, rgba):
    attr = me.color_attributes.new(name, "BYTE_COLOR", "POINT")
    key = "color_srgb" if hasattr(attr.data[0] if len(attr.data) else None, "color_srgb") else "color"
    attr.data.foreach_set(key, rgba.ravel())
    return attr


def build_terrain(meta, comp, g, coll):
    t0 = time.time()
    m = sc.grid_mesh(comp, g)
    n, f = len(m["co"]), len(m["quads"])
    name = "terrain.%s" % comp["anchor"]
    me = bpy.data.meshes.new(name)
    me.vertices.add(n)
    me.vertices.foreach_set("co", m["co"].ravel())
    me.loops.add(4 * f)
    me.loops.foreach_set("vertex_index", m["quads"].ravel())
    me.polygons.add(f)
    me.polygons.foreach_set("loop_start", np.arange(0, 4 * f, 4, dtype=np.int32))
    me.update(calc_edges=True)
    for nm, typ, arr in (("cell", "INT", m["cell"]), ("orig_z", "FLOAT", m["orig_z"]),
                         ("flags", "INT", m["flags"]), ("map", "INT", m["owner"])):
        me.attributes.new(nm, typ, "POINT").data.foreach_set("value", arr)
    locked = (m["flags"] & sc.F_LOCKED) != 0
    me.attributes.new(".sculpt_mask", "FLOAT", "POINT").data.foreach_set("value", locked.astype(np.float32))
    me.attributes.new(".sculpt_face_set", "INT", "FACE").data.foreach_set("value", m["face_owner"] + 1)
    tc = set_colour(me, "terrain", terrain_colours(m["flags"]))
    set_colour(me, "maps", map_colours(m["owner"]))
    me.color_attributes.active_color = tc
    try:
        me.color_attributes.render_color_index = me.color_attributes.active_color_index
    except Exception:
        pass
    ob = bpy.data.objects.new(name, me)
    coll.objects.link(ob)
    vg = ob.vertex_groups.new(name="locked")
    li = np.nonzero(locked)[0]
    for s in range(0, len(li), 1_000_000):
        vg.add(li[s:s + 1_000_000].tolist(), 1.0, "REPLACE")
    props = {"seamless_comp": comp["index"], "anchor": comp["anchor"], "x0": comp["x0"], "y0": comp["y0"],
             "w": comp["w"], "h": comp["h"], "shift_x": comp["shift_x"], "shift_y": comp["shift_y"],
             "n_verts": n, "n_faces": f, "locked": int(locked.sum()), "cell_size": meta.get("cell_size", 1.0),
             "source_build": meta["build"], "source_commit": meta["commit"]}
    for k, v in props.items():
        ob[k] = v
    ob.lock_location = ob.lock_rotation = ob.lock_scale = (True, True, True)
    log("%s: %d vertices, %d quads, %d locked (%.1fs)" % (name, n, f, int(locked.sum()), time.time() - t0))
    return ob, m


def build_water(meta, comps, coll, mat):
    shift = {c["index"]: (c["shift_x"], c["shift_y"]) for c in comps}
    k = 0
    for mm in meta["maps"]:
        if mm.get("water") is None or mm["comp"] not in shift:
            continue
        sx, sy = shift[mm["comp"]]
        x0, y0 = mm["x"] + sx - 0.5, mm["y"] + sy - 0.5
        x1, y1 = x0 + mm["w"], y0 + mm["h"]
        z = mm["water"]
        me = bpy.data.meshes.new("water.%s" % mm["name"])
        me.from_pydata([(x0, y0, z), (x1, y0, z), (x1, y1, z), (x0, y1, z)], [], [(0, 1, 2, 3)])
        set_colour(me, "terrain", np.tile(np.array([[0.20, 0.40, 0.85, 1.0]], dtype=np.float32), (4, 1)))
        me.materials.append(mat)
        ob = bpy.data.objects.new("water.%s" % mm["name"], me)
        ob["water_level"] = z
        ob["map"] = mm["name"]
        ob.hide_select = True
        ob.lock_location = ob.lock_rotation = ob.lock_scale = (True, True, True)
        coll.objects.link(ob)
        k += 1
    return k


def build_labels(meta, comps, groups, coll):
    by = {c["index"]: (c, g) for c, g in zip(comps, groups)}
    for i, mm in enumerate(meta["maps"]):
        if mm["comp"] not in by or mm["class"] == "fill":
            continue
        c, g = by[mm["comp"]]
        cx, cy = mm["x"] + mm["w"] // 2, mm["y"] + mm["h"] // 2
        r, col = cy - c["y0"], cx - c["x0"]
        z = 0.0
        if 0 <= r < g["h"].shape[0] and 0 <= col < g["h"].shape[1] and np.isfinite(g["h"][r, col]):
            z = float(g["h"][r, col])
        cu = bpy.data.curves.new("label.%s" % mm["name"], "FONT")
        cu.body = mm["name"]
        cu.size = 14.0
        cu.align_x = "CENTER"
        ob = bpy.data.objects.new("label.%s" % mm["name"], cu)
        ob.location = (cx + c["shift_x"], cy + c["shift_y"], z + 25.0)
        ob.hide_select = True
        coll.objects.link(ob)


def setup_view(main, m):
    co = m["co"]
    cx, cy = float(co[:, 0].mean()), float(co[:, 1].mean())
    cz = float(np.median(co[:, 2]))
    for scr in bpy.data.screens:
        for area in scr.areas:
            if area.type != "VIEW_3D":
                continue
            for sp in area.spaces:
                if sp.type != "VIEW_3D":
                    continue
                sp.clip_start = 0.5
                sp.clip_end = 100000.0
                sh = sp.shading
                sh.type = "SOLID"
                sh.color_type = "VERTEX"
                sh.light = "STUDIO"
                ov = sp.overlay
                for attr, val in (("show_floor", False), ("show_axis_x", False), ("show_axis_y", False),
                                  ("show_sculpt_mask", True), ("show_sculpt_face_sets", True),
                                  ("sculpt_mode_mask_opacity", 0.55), ("sculpt_mode_face_sets_opacity", 0.25)):
                    if hasattr(ov, attr):
                        setattr(ov, attr, val)
                r3 = sp.region_3d
                if r3 is not None:
                    from mathutils import Euler, Vector
                    r3.view_location = Vector((cx, cy, cz))
                    r3.view_distance = 2500.0
                    r3.view_rotation = Euler((0.75, 0.0, 0.0)).to_quaternion()
                    r3.view_perspective = "PERSP"


def main():
    a = parse()
    t0 = time.time()
    meta, groups = sc.read_dump(a.dump)
    comps = meta["comps"]
    if a.groups:
        keep = {int(x) for x in a.groups.split(",")}
        pairs = [(c, g) for c, g in zip(comps, groups) if c["index"] in keep]
        comps, groups = [p[0] for p in pairs], [p[1] for p in pairs]
    # start clean: drop the template's objects (camera, light, sphere)
    for ob in list(bpy.data.objects):
        bpy.data.objects.remove(ob, do_unlink=True)
    for me in list(bpy.data.meshes):
        bpy.data.meshes.remove(me)
    scene = bpy.context.scene
    root = scene.collection
    terr = bpy.data.collections.new("Terrain")
    water = bpy.data.collections.new("Water (locked)")
    labels = bpy.data.collections.new("Map names")
    for c in (terr, water, labels):
        root.children.link(c)
    mat = bpy.data.materials.new("water")
    mat.diffuse_color = (0.2, 0.4, 0.85, 0.6)
    built = []
    for c, g in zip(comps, groups):
        built.append(build_terrain(meta, c, g, terr))
    nw = build_water(meta, comps, water, mat)
    if not a.no_labels:
        build_labels(meta, comps, groups, labels)
    names = [mm["name"] for mm in meta["maps"]]
    export_id = "blend-" + time.strftime("%Y%m%d%H%M")
    scene["seamless_maps"] = json.dumps(names)
    scene["seamless_build"] = meta["build"]
    scene["seamless_commit"] = meta["commit"]
    scene["seamless_export"] = export_id
    scene["seamless_dump"] = os.path.basename(a.dump)
    scene["seamless_unit"] = meta.get("unit", "GAT cell")
    scene.unit_settings.system = "NONE"
    txt = bpy.data.texts.new("README")
    txt.write(README.format(commit=meta["commit"], build=meta["build"]))
    # sculpt the main (largest) group, Smooth brush, Z only
    main_ob, main_m = max(built, key=lambda b: b[1]["co"].shape[0])
    for ob in bpy.data.objects:
        ob.select_set(False)
    bpy.context.view_layer.objects.active = main_ob
    main_ob.select_set(True)
    ts = scene.tool_settings
    ts.sculpt.lock_x = True
    ts.sculpt.lock_y = True
    setup_view(main_ob, main_m)
    try:
        bpy.ops.object.mode_set(mode="SCULPT")
        bpy.ops.brush.asset_activate(asset_library_type="ESSENTIALS",
                                     relative_asset_identifier="brushes/essentials_brushes-mesh_sculpt.blend/Brush/Smooth")
    except Exception as e:  # older Blender: brushes are local data
        log("brush setup: %s" % e)
    for ws in bpy.data.workspaces:
        if hasattr(ws, "object_mode"):
            ws.object_mode = "SCULPT"
    total = sum(b[1]["co"].shape[0] for b in built)
    faces = sum(b[1]["quads"].shape[0] for b in built)
    log("groups %d, vertices %d, quads %d, water planes %d, build %s, commit %s" % (len(built), total, faces, nw, meta["build"], meta["commit"]))
    bpy.ops.wm.save_as_mainfile(filepath=os.path.abspath(a.out), compress=not a.no_compress)
    log("saved %s (%.1f MB) in %.1fs" % (a.out, os.path.getsize(a.out) / 1e6, time.time() - t0))
    stats = {"groups": len(built), "vertices": total, "quads": faces, "water_planes": nw, "build": meta["build"],
             "commit": meta["commit"], "export": export_id, "bytes": os.path.getsize(a.out),
             "objects": [{"name": b[0].name, "vertices": int(b[1]["co"].shape[0]), "quads": int(b[1]["quads"].shape[0])} for b in built]}
    with open(os.path.abspath(a.out) + ".json", "w") as fh:
        json.dump(stats, fh, indent=2)


main()
