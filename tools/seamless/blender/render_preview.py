"""Render a still of a seamless sculpt .blend (report screenshots).

    blender -b seamless-world.blend --python render_preview.py -- \
        --out shot.png [--engine CYCLES|BLENDER_WORKBENCH] [--focus map] [--size 1600x1000]

Lights the terrain with its "terrain" colour attribute (or "maps"), puts a
camera over the main group (or over one map) and renders. Does not save
the .blend.
"""

import argparse
import json
import math
import sys

import bpy
from mathutils import Vector


def parse():
    argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--engine", default="CYCLES")
    ap.add_argument("--focus", default="")
    ap.add_argument("--radius", type=float, default=0)
    ap.add_argument("--colour", default="terrain")
    ap.add_argument("--size", default="1600x1000")
    ap.add_argument("--samples", type=int, default=12)
    ap.add_argument("--hide-labels", action="store_true")
    return ap.parse_args(argv)


def main():
    a = parse()
    if bpy.context.object and bpy.context.object.mode != "OBJECT":
        bpy.ops.object.mode_set(mode="OBJECT")
    sc = bpy.context.scene
    terr = [o for o in bpy.data.objects if "seamless_comp" in o]
    main_ob = max(terr, key=lambda o: o["n_verts"])
    mat = bpy.data.materials.new("preview")
    mat.use_nodes = True
    nt = mat.node_tree
    bsdf = nt.nodes.get("Principled BSDF")
    attr = nt.nodes.new("ShaderNodeAttribute")
    attr.attribute_name = a.colour
    nt.links.new(attr.outputs["Color"], bsdf.inputs["Base Color"])
    bsdf.inputs["Roughness"].default_value = 0.9
    for o in terr:
        o.data.materials.clear()
        o.data.materials.append(mat)
    wmat = bpy.data.materials.new("preview-water")
    wmat.use_nodes = True
    wb = wmat.node_tree.nodes.get("Principled BSDF")
    wb.inputs["Base Color"].default_value = (0.12, 0.3, 0.75, 1)
    wb.inputs["Roughness"].default_value = 0.3
    for o in bpy.data.objects:
        if o.name.startswith("water."):
            o.data.materials.clear()
            o.data.materials.append(wmat)
        if o.name.startswith("label.") and (a.hide_labels or not a.focus):
            o.hide_render = True
    # frame
    if a.focus:
        maps = json.loads(sc["seamless_maps"])
        lab = bpy.data.objects.get("label." + a.focus)
        if lab is None:
            raise SystemExit("no map %s" % a.focus)
        c = Vector((lab.location.x, lab.location.y, lab.location.z - 25))
        r = a.radius or 420.0
        _ = maps
    else:
        bb = [main_ob.matrix_world @ Vector(v) for v in main_ob.bound_box]
        lo = Vector((min(v.x for v in bb), min(v.y for v in bb), min(v.z for v in bb)))
        hi = Vector((max(v.x for v in bb), max(v.y for v in bb), max(v.z for v in bb)))
        c = (lo + hi) / 2
        c.z = 0
        r = a.radius or max(hi.x - lo.x, hi.y - lo.y) * 0.62
    cam_d = bpy.data.cameras.new("preview")
    cam_d.lens = 35
    cam_d.clip_start = 1
    cam_d.clip_end = 200000
    cam = bpy.data.objects.new("preview-camera", cam_d)
    sc.collection.objects.link(cam)
    tilt = math.radians(50)
    cam.location = c + Vector((0, -r * math.sin(tilt), r * math.cos(tilt) * 1.25))
    cam.rotation_euler = (tilt, 0, 0)
    sc.camera = cam
    sun_d = bpy.data.lights.new("preview-sun", "SUN")
    sun_d.energy = 3.0
    sun = bpy.data.objects.new("preview-sun", sun_d)
    sun.rotation_euler = (math.radians(50), math.radians(15), math.radians(30))
    sc.collection.objects.link(sun)
    if sc.world is None:
        sc.world = bpy.data.worlds.new("preview")
    sc.world.use_nodes = True
    bg = sc.world.node_tree.nodes.get("Background")
    if bg:
        bg.inputs["Color"].default_value = (0.55, 0.62, 0.72, 1)
        bg.inputs["Strength"].default_value = 0.6
    w, h = (int(v) for v in a.size.split("x"))
    sc.render.resolution_x, sc.render.resolution_y = w, h
    sc.render.resolution_percentage = 100
    sc.render.engine = a.engine
    if a.engine == "CYCLES":
        sc.cycles.samples = a.samples
        sc.cycles.use_denoising = False
        sc.cycles.device = "CPU"
    else:
        sc.display.shading.light = "STUDIO"
        sc.display.shading.color_type = "VERTEX"
    sc.render.filepath = a.out
    bpy.ops.render.render(write_still=True)
    print("[render_preview] wrote", a.out, flush=True)


main()
