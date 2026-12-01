"""Round-trip tests for the seamless Blender sculpt tools (t471u).

    python3 tools/seamless/blender/test_roundtrip.py            # numpy core
    BLENDER=/path/to/blender python3 tools/seamless/blender/test_roundtrip.py
                                     # + export -> edit in Blender -> import

Cases: export -> no edit -> import gives zero diff; a smoothing edit gives
exactly the smoothed deltas; an XY move is rejected; a locked edit is
reverted; a broken topology is rejected.
"""

import json
import os
import subprocess
import sys
import tempfile
import unittest

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import sculpt_core as sc  # noqa: E402


def load_json(path):
    with open(path) as fh:
        return json.load(fh)


def synthetic_dump(path):
    """Two groups: a 40x30 hilly field pair with a locked city corner, rim
    and portal strip, and a small 12x10 island."""
    rng = np.random.default_rng(7)
    H, W = 30, 40
    yy, xx = np.mgrid[0:H, 0:W]
    h = (np.sin(xx / 5.0) * 3 + np.cos(yy / 4.0) * 2 + rng.normal(0, 0.3, (H, W))).astype(np.float32)
    owner = np.where(xx < 20, 0, 1).astype(np.int16)
    owner[25:, 35:] = -1  # a void corner
    h[owner < 0] = np.nan
    flags = np.full((H, W), sc.F_WALK, dtype=np.uint8)
    flags[(xx > 30) & (yy < 8)] = sc.F_WATER
    city = (xx < 8) & (yy < 8)
    owner[city] = 2
    flags[city] |= sc.F_TOWN | sc.F_LOCKED
    # rim (2 cells) next to the edge or the void
    cov = owner >= 0
    pad = np.pad(cov, 2, constant_values=False)
    rim = np.zeros_like(cov)
    for dy in range(-2, 3):
        for dx in range(-2, 3):
            rim |= ~pad[2 + dy:2 + dy + H, 2 + dx:2 + dx + W]
    rim &= cov
    flags[rim] |= sc.F_RIM | sc.F_LOCKED
    flags[(xx >= 18) & (xx <= 21) & (yy >= 10) & (yy <= 20)] |= sc.F_PORTAL | sc.F_LOCKED
    flags[owner < 0] = 0
    g0 = {"h": h, "owner": owner, "flags": flags}
    h1 = np.full((10, 12), 2.0, dtype=np.float32)
    g1 = {"h": h1, "owner": np.full((10, 12), 3, dtype=np.int16), "flags": np.full((10, 12), sc.F_WALK, dtype=np.uint8)}
    g1["flags"][:2, :] |= sc.F_RIM | sc.F_LOCKED
    meta = {"version": 1, "kind": "seamless-sculpt-dump", "build": "sculpt-test", "commit": "test", "plan": "plan.yaml",
            "cell_size": 1, "unit": "GAT cell", "rim": 2, "portal_pin": 10, "flags": {},
            "maps": [{"name": "a_fild01", "class": "field", "comp": 0, "x": 100, "y": 50, "w": 20, "h": 30, "z": 0, "water": 0.5},
                     {"name": "b_fild01", "class": "field", "comp": 0, "x": 120, "y": 50, "w": 20, "h": 30, "z": 0},
                     {"name": "c_town", "class": "town", "comp": 0, "x": 100, "y": 50, "w": 8, "h": 8, "z": 0, "town": True},
                     {"name": "d_isle", "class": "field", "comp": 1, "x": 0, "y": 0, "w": 12, "h": 10, "z": 0}],
            "comps": [{"index": 0, "anchor": "a_fild01", "x0": 100, "y0": 50, "w": W, "h": H, "shift_x": 0, "shift_y": 0},
                      {"index": 1, "anchor": "d_isle", "x0": 0, "y0": 0, "w": 12, "h": 10, "shift_x": 800, "shift_y": 50}]}
    sc.write_dump(path, meta, [g0, g1])
    return meta, [g0, g1]


def mesh_objs(meta, groups):
    objs = []
    for c, g in zip(meta["comps"], groups):
        m = sc.grid_mesh(c, g)
        objs.append({"comp": c, "n_verts": len(m["co"]), "co": m["co"].astype(np.float64).copy(), "cell": m["cell"],
                     "orig_z": m["orig_z"], "flags": m["flags"], "owner": m["owner"]})
    return objs


def smooth_z(obj, comp, g, rows, cols):
    """3x3 box blur of the unlocked samples in the window; returns the
    expected per-cell delta (cell -> delta)."""
    H, W = g["owner"].shape
    h = g["h"].astype(np.float64)
    want = {}
    for r in range(*rows):
        for c in range(*cols):
            if g["owner"][r, c] < 0 or g["flags"][r, c] & sc.F_LOCKED:
                continue
            win = h[max(0, r - 1):r + 2, max(0, c - 1):c + 2]
            v = np.nanmean(win)
            if abs(v - h[r, c]) >= sc.EPS:
                want[r * W + c] = v - h[r, c]
    pos = {int(cell): i for i, cell in enumerate(obj["cell"])}
    for cell, d in want.items():
        obj["co"][pos[cell], 2] += d
    return want


class CoreTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp()
        self.meta, self.groups = synthetic_dump(os.path.join(self.tmp, "d.npz"))

    def test_dump_read(self):
        meta, groups = sc.read_dump(os.path.join(self.tmp, "d.npz"))
        self.assertEqual(len(groups), 2)
        self.assertEqual(groups[0]["h"].shape, (30, 40))

    def test_mesh_counts(self):
        m = sc.grid_mesh(self.meta["comps"][0], self.groups[0])
        self.assertEqual(len(m["co"]), int((self.groups[0]["owner"] >= 0).sum()))
        # quads: every covered 2x2 block
        cov = self.groups[0]["owner"] >= 0
        q = cov[:-1, :-1] & cov[1:, :-1] & cov[:-1, 1:] & cov[1:, 1:]
        self.assertEqual(len(m["quads"]), int(q.sum()))
        # normals up: first quad corners CCW from +z
        a, b, c = m["co"][m["quads"][0][:3]]
        self.assertGreater(np.cross(b - a, c - a)[2], 0)

    def test_no_edit_zero_diff(self):
        ov, rep = sc.compute_override(mesh_objs(self.meta, self.groups))
        self.assertEqual(rep["samples_changed"], 0)
        self.assertEqual(ov["comps"], [])

    def test_smoothing_edit(self):
        objs = mesh_objs(self.meta, self.groups)
        want = smooth_z(objs[0], self.meta["comps"][0], self.groups[0], (5, 25), (5, 30))
        self.assertGreater(len(want), 100)
        ov, rep = sc.compute_override(objs)
        self.assertEqual(rep["samples_changed"], len(want))
        self.assertEqual(rep["locked_reverted"], 0)
        got = dict(zip(ov["arrays"][0]["idx"].tolist(), ov["arrays"][0]["delta"].tolist()))
        self.assertEqual(set(got), set(want))
        for k, d in want.items():
            self.assertAlmostEqual(got[k], d, places=4)
        p = os.path.join(self.tmp, "ov.npz")
        sc.write_override(p, ov, "sculpt-test", "test")
        meta, arrays = sc.read_override(p)
        self.assertEqual(meta["kind"], "seamless-sculpt-override")
        self.assertEqual(len(arrays[0]["idx"]), len(want))

    def test_xy_move_rejected(self):
        objs = mesh_objs(self.meta, self.groups)
        objs[0]["co"][100, 0] += 0.4
        with self.assertRaises(sc.RoundTripError):
            sc.compute_override(objs)
        ov, rep = sc.compute_override(objs, allow_xy=True)
        self.assertEqual(rep["xy_drift"], 1)
        self.assertTrue(rep["warnings"])

    def test_locked_edit_reverted(self):
        objs = mesh_objs(self.meta, self.groups)
        locked = np.nonzero(objs[0]["flags"] & sc.F_LOCKED)[0][:25]
        free = np.nonzero((objs[0]["flags"] & sc.F_LOCKED) == 0)[0][:5]
        objs[0]["co"][locked, 2] += 3.0
        objs[0]["co"][free, 2] += 1.0
        ov, rep = sc.compute_override(objs)
        self.assertEqual(rep["locked_reverted"], 25)
        self.assertEqual(rep["samples_changed"], 5)
        self.assertEqual(set(ov["arrays"][0]["idx"].tolist()), set(objs[0]["cell"][free].tolist()))

    def test_topology_rejected(self):
        objs = mesh_objs(self.meta, self.groups)
        objs[0]["co"] = objs[0]["co"][:-1]
        with self.assertRaises(sc.RoundTripError):
            sc.compute_override(objs)
        objs = mesh_objs(self.meta, self.groups)
        objs[0]["cell"] = objs[0]["cell"].copy()
        objs[0]["cell"][3] = objs[0]["cell"][4]
        with self.assertRaises(sc.RoundTripError):
            sc.compute_override(objs)


EDIT = r'''
import bpy, sys, json, numpy as np
mode = sys.argv[sys.argv.index("--") + 1]
out = sys.argv[sys.argv.index("--") + 2]
ob = bpy.data.objects["terrain.a_fild01"]
me = ob.data
n = len(me.vertices)
co = np.empty(n * 3, dtype=np.float32); me.vertices.foreach_get("co", co); co = co.reshape(-1, 3)
fl = np.empty(n, dtype=np.int32); me.attributes["flags"].data.foreach_get("value", fl)
cell = np.empty(n, dtype=np.int32); me.attributes["cell"].data.foreach_get("value", cell)
exp = {}
if mode == "smooth":
    W = ob["w"]
    pos = {int(c): i for i, c in enumerate(cell)}
    z = co[:, 2].copy()
    for i in range(n):
        if fl[i] & 8:
            continue
        c = int(cell[i]); r, k = divmod(c, W)
        if not (5 <= r < 25 and 5 <= k < 30):
            continue
        nb = [pos[(r + dr) * W + k + dk] for dr in (-1, 0, 1) for dk in (-1, 0, 1) if ((r + dr) * W + k + dk) in pos and 0 <= k + dk < W]
        v = float(np.mean(z[nb]))
        if abs(v - z[i]) >= 1e-4:
            exp[c] = v - float(z[i]); co[i, 2] = v
elif mode == "xy":
    i = int(np.nonzero((fl & 8) == 0)[0][50]); co[i, 0] += 0.5
elif mode == "locked":
    li = np.nonzero(fl & 8)[0][:30]; co[li, 2] += 2.0
    fi = np.nonzero((fl & 8) == 0)[0][:7]; co[fi, 2] -= 1.0
    exp = {int(cell[i]): -1.0 for i in fi}
me.vertices.foreach_set("co", co.ravel()); me.update()
bpy.ops.wm.save_as_mainfile(filepath=out)
json.dump({str(k): v for k, v in exp.items()}, open(out + ".expect.json", "w"))
'''


@unittest.skipUnless(os.environ.get("BLENDER"), "set BLENDER=/path/to/blender for the .blend round trip")
class BlenderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        cls.blender = os.environ["BLENDER"]
        synthetic_dump(os.path.join(cls.tmp, "d.npz"))
        cls.blend = os.path.join(cls.tmp, "w.blend")
        subprocess.run([cls.blender, "-b", "--factory-startup", "--app-template", "Sculpting", "--python",
                        os.path.join(HERE, "export_blend.py"), "--", "--dump", os.path.join(cls.tmp, "d.npz"),
                        "--out", cls.blend], check=True, capture_output=True)
        with open(os.path.join(cls.tmp, "edit.py"), "w") as f:
            f.write(EDIT)

    def run_import(self, blend):
        ov = blend + ".ov.npz"
        rep = blend + ".rep.json"
        p = subprocess.run([self.blender, "-b", blend, "--python", os.path.join(HERE, "import_blend.py"), "--",
                            "--out", ov, "--report", rep], capture_output=True, text=True)
        return p.returncode, ov, load_json(rep)

    def edited(self, mode):
        out = os.path.join(self.tmp, "w-%s.blend" % mode)
        subprocess.run([self.blender, "-b", self.blend, "--python", os.path.join(self.tmp, "edit.py"), "--", mode, out],
                       check=True, capture_output=True)
        return out, {int(k): v for k, v in load_json(out + ".expect.json").items()}

    def test_file_setup(self):
        code = ("import bpy,json;ob=bpy.data.objects['terrain.a_fild01'];ts=bpy.context.scene.tool_settings.sculpt;"
                "m=ob.data.attributes['.sculpt_mask'];import numpy as np;v=np.empty(len(m.data),dtype=np.float32);m.data.foreach_get('value',v);"
                "print('SETUP'+json.dumps({'mode':ob.mode,'brush':ts.brush.name if ts.brush else None,'lx':ts.lock_x,'ly':ts.lock_y,"
                "'mask':int((v>0.5).sum()),'locked':ob['locked'],'readme':'README' in bpy.data.texts,'water':len([o for o in bpy.data.objects if o.name.startswith('water.')])}))")
        p = subprocess.run([self.blender, "-b", self.blend, "--python-expr", code], capture_output=True, text=True)
        line = [l for l in p.stdout.splitlines() if l.startswith("SETUP")][0]
        s = json.loads(line[5:])
        self.assertEqual(s["mode"], "SCULPT")
        self.assertEqual(s["brush"], "Smooth")
        self.assertTrue(s["lx"] and s["ly"] and s["readme"])
        self.assertEqual(s["mask"], s["locked"])
        self.assertGreater(s["mask"], 0)
        self.assertEqual(s["water"], 1)

    def test_no_edit(self):
        code, ov, rep = self.run_import(self.blend)
        self.assertEqual(code, 0)
        self.assertEqual(rep["samples_changed"], 0)

    def test_smooth(self):
        blend, want = self.edited("smooth")
        code, ov, rep = self.run_import(blend)
        self.assertEqual(code, 0)
        self.assertEqual(rep["samples_changed"], len(want))
        meta, arrays = sc.read_override(ov)
        got = dict(zip(arrays[0]["idx"].tolist(), arrays[0]["delta"].tolist()))
        self.assertEqual(set(got), set(want))
        for k, d in want.items():
            self.assertAlmostEqual(got[k], d, places=3)

    def test_xy_rejected(self):
        blend, _ = self.edited("xy")
        code, ov, rep = self.run_import(blend)
        self.assertEqual(code, 2)
        self.assertIn("sideways", rep["errors"][0])

    def test_locked_reverted(self):
        blend, want = self.edited("locked")
        code, ov, rep = self.run_import(blend)
        self.assertEqual(code, 0)
        self.assertEqual(rep["locked_reverted"], 30)
        self.assertEqual(rep["samples_changed"], 7)
        meta, arrays = sc.read_override(ov)
        self.assertEqual(set(arrays[0]["idx"].tolist()), set(want))


if __name__ == "__main__":
    unittest.main(verbosity=2)
