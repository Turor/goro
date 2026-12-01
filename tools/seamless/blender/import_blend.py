"""Read a sculpted seamless .blend back into a plan override (t471u).

    blender -b seamless-world-edited.blend \
        --python tools/seamless/blender/import_blend.py -- \
        --out tools/seamless/overrides/sculpt-<stamp>.npz [--report r.json]
        [--xy-tol 0.05] [--allow-xy]

Checks every terrain object: vertex count and the "cell" index layer
intact (else exit 3), no sideways moves beyond --xy-tol (else exit 2,
unless --allow-xy: their Z is kept, XY ignored), edits on locked vertices
reverted (warned). Writes the changed samples' deltas and export heights;
plan.yaml `sculpt:` applies them (tools/seamless/sculpt.go).
"""

import argparse
import json
import os
import sys

import bpy
import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import sculpt_core as sc  # noqa: E402


def parse():
    argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--report", default="")
    ap.add_argument("--xy-tol", type=float, default=0.05)
    ap.add_argument("--allow-xy", action="store_true")
    return ap.parse_args(argv)


def layer(me, name, n, dtype):
    a = me.attributes.get(name)
    if a is None or a.domain != "POINT":
        raise sc.RoundTripError("%s: layer %r missing" % (me.name, name))
    v = np.empty(n, dtype=dtype)
    a.data.foreach_get("value", v)
    return v


def read_objects():
    objs = []
    for ob in bpy.data.objects:
        if "seamless_comp" not in ob or ob.type != "MESH":
            continue
        me = ob.data
        if me.shape_keys is not None:
            raise sc.RoundTripError("%s: has shape keys; apply or remove them" % ob.name)
        if any(m.type in ("MULTIRES", "REMESH", "DECIMATE") for m in ob.modifiers):
            raise sc.RoundTripError("%s: has a multires/remesh/decimate modifier; remove it" % ob.name)
        n = len(me.vertices)
        co = np.empty(n * 3, dtype=np.float32)
        me.vertices.foreach_get("co", co)
        co = co.reshape(-1, 3).astype(np.float64)
        mw = np.array(ob.matrix_world, dtype=np.float64)
        if not np.allclose(mw, np.eye(4), atol=1e-6):
            co = co @ mw[:3, :3].T + mw[:3, 3]
        if len(me.polygons) != ob["n_faces"]:
            raise sc.RoundTripError("%s: %d faces, exported %d (topology changed)" % (ob.name, len(me.polygons), ob["n_faces"]))
        comp = {k: (ob[k] if k != "anchor" else str(ob[k])) for k in ("x0", "y0", "w", "h", "shift_x", "shift_y", "anchor")}
        comp["index"] = int(ob["seamless_comp"])
        objs.append({"name": ob.name, "comp": comp, "n_verts": int(ob["n_verts"]), "co": co,
                     "cell": layer(me, "cell", n, np.int32), "orig_z": layer(me, "orig_z", n, np.float32),
                     "flags": layer(me, "flags", n, np.int32), "owner": layer(me, "map", n, np.int32)})
    if not objs:
        raise sc.RoundTripError("no seamless terrain objects in this file")
    return objs


def main():
    a = parse()
    scene = bpy.context.scene
    maps = json.loads(scene.get("seamless_maps", "[]"))
    rep = {"file": bpy.data.filepath, "source_build": scene.get("seamless_build", ""),
           "source_commit": scene.get("seamless_commit", ""), "export": scene.get("seamless_export", "")}
    code = 0
    try:
        ov, r = sc.compute_override(read_objects(), xy_tol=a.xy_tol, allow_xy=a.allow_xy, maps=maps)
        rep.update(r)
        meta = sc.write_override(a.out, ov, rep["source_build"], rep["source_commit"])
        rep["override"] = a.out
        rep["override_groups"] = len(meta["comps"])
        print("[import_blend] %d samples changed (max |delta| %.3f), %d locked reverted, %d xy drift -> %s" % (
            rep["samples_changed"], rep["max_abs_delta"], rep["locked_reverted"], rep["xy_drift"], a.out), flush=True)
        for w in rep["warnings"]:
            print("[import_blend] WARNING " + w, flush=True)
    except sc.RoundTripError as e:
        msg = str(e)
        rep["errors"] = [msg]
        print("[import_blend] REJECTED: " + msg, flush=True)
        code = 2 if "sideways" in msg else 3
    if a.report:
        with open(a.report, "w") as fh:
            json.dump(rep, fh, indent=2)
    if code:
        sys.exit(code)


main()
