"""Pure-numpy core of the seamless Blender sculpt round trip (t471u).

No bpy here, so the logic is testable with a plain python3 + numpy:

- read_dump / write_dump: the world dump `seamless plan -sculpt-dump` writes
  (one grid per placement group: world height, owner map, flags).
- grid_mesh: one vertex per covered sample, quads between covered 2x2
  blocks, plus the per-vertex layers the .blend carries.
- compute_override: compares sculpted vertex positions with the export and
  returns the override (changed samples, deltas, original heights), with
  XY-drift rejection and locked-vertex reverts.
- write_override / read_override: the override .npz plan.yaml `sculpt:`
  references (read by tools/seamless/sculpt.go).

Units: 1 Blender unit = 1 GAT cell; x east, y north, z up (heights in cells).
"""

import json
import time

import numpy as np

VERSION = 1

# flag bits, as in sculpt.go
F_WALK = 1
F_WATER = 2
F_TOWN = 4
F_LOCKED = 8
F_RIM = 16
F_PORTAL = 32
F_FILL = 64
F_DOUBLE = 128

# a delta smaller than this is float noise, not an edit
EPS = 1e-4


def read_dump(path):
    """Returns (meta, groups); groups[i] = dict(h, owner, flags) for meta['comps'][i]."""
    z = np.load(path)
    meta = json.loads(bytes(z["meta"]).decode())
    if meta.get("kind") != "seamless-sculpt-dump":
        raise ValueError("%s is not a seamless sculpt dump" % path)
    if meta.get("version") != VERSION:
        raise ValueError("dump version %s, expected %d" % (meta.get("version"), VERSION))
    groups = []
    for c in meta["comps"]:
        p = "c%d_" % c["index"]
        groups.append({"h": z[p + "h"], "owner": z[p + "owner"], "flags": z[p + "flags"]})
    return meta, groups


def write_dump(path, meta, groups):
    """Writes a dump in the format sculpt.go does (used by the tests)."""
    arrs = {}
    for c, g in zip(meta["comps"], groups):
        p = "c%d_" % c["index"]
        arrs[p + "h"] = np.asarray(g["h"], dtype="<f4")
        arrs[p + "owner"] = np.asarray(g["owner"], dtype="<i2")
        arrs[p + "flags"] = np.asarray(g["flags"], dtype="u1")
    arrs["meta"] = np.frombuffer(json.dumps(meta).encode(), dtype="u1")
    np.savez_compressed(path, **arrs)


def grid_mesh(comp, g):
    """One vertex per covered sample of a group grid.

    Returns dict with:
      co      (n, 3) float32 world positions (display shift applied)
      quads   (f, 4) int32 vertex indices, counter-clockwise seen from +z
      cell    (n,) int32 flat grid index (row * w + col)
      orig_z  (n,) float32 height at export
      flags   (n,) int32
      owner   (n,) int32 owner map index
      face_owner (f,) int32 owner of each quad's first corner
    """
    h, owner, flags = g["h"], g["owner"], g["flags"]
    H, W = owner.shape
    cov = owner >= 0
    vid = np.full(owner.shape, -1, dtype=np.int64)
    n = int(cov.sum())
    vid[cov] = np.arange(n)
    rows, cols = np.nonzero(cov)  # row-major order == vid order
    co = np.empty((n, 3), dtype=np.float32)
    co[:, 0] = cols + comp["x0"] + comp["shift_x"]
    co[:, 1] = rows + comp["y0"] + comp["shift_y"]
    co[:, 2] = h[cov]
    a = vid[:-1, :-1]
    b = vid[:-1, 1:]
    c = vid[1:, 1:]
    d = vid[1:, :-1]
    ok = (a >= 0) & (b >= 0) & (c >= 0) & (d >= 0)
    quads = np.stack([a[ok], b[ok], c[ok], d[ok]], axis=1).astype(np.int32)
    return {
        "co": co,
        "quads": quads,
        "cell": (rows * W + cols).astype(np.int32),
        "orig_z": h[cov].astype(np.float32),
        "flags": flags[cov].astype(np.int32),
        "owner": owner[cov].astype(np.int32),
        "face_owner": owner[:-1, :-1][ok].astype(np.int32),
    }


class RoundTripError(Exception):
    pass


def expected_xy(comp, cell):
    W = comp["w"]
    x = cell % W + comp["x0"] + comp["shift_x"]
    y = cell // W + comp["y0"] + comp["shift_y"]
    return x.astype(np.float64), y.astype(np.float64)


def compute_override(objs, xy_tol=0.05, allow_xy=False, maps=None):
    """objs: list of dict(comp, n_verts, co (n,3) world, cell, orig_z, flags, owner?).

    Returns (override, report). Raises RoundTripError when the topology or
    the index layer is broken, or (unless allow_xy) when any vertex moved
    sideways more than xy_tol.
    """
    rep = {"groups": [], "samples_changed": 0, "max_abs_delta": 0.0, "xy_drift": 0,
           "max_xy_drift": 0.0, "locked_reverted": 0, "locked_reverted_by_reason": {},
           "per_map": {}, "errors": [], "warnings": []}
    out = {"comps": [], "arrays": []}
    for o in objs:
        comp = o["comp"]
        name = comp["anchor"]
        co = np.asarray(o["co"], dtype=np.float64)
        cell = np.asarray(o["cell"], dtype=np.int64)
        orig = np.asarray(o["orig_z"], dtype=np.float64)
        flags = np.asarray(o["flags"], dtype=np.int64)
        n = co.shape[0]
        if n != o["n_verts"]:
            raise RoundTripError("%s: %d vertices, exported %d (topology changed: dyntopo, remesh or delete?)" % (name, n, o["n_verts"]))
        if not (len(cell) == len(orig) == len(flags) == n):
            raise RoundTripError("%s: index layers missing or resized" % name)
        if n and (cell.min() < 0 or cell.max() >= comp["w"] * comp["h"]):
            raise RoundTripError("%s: index layer out of range" % name)
        if len(np.unique(cell)) != n:
            raise RoundTripError("%s: index layer has duplicates" % name)
        ex, ey = expected_xy(comp, cell)
        drift = np.maximum(np.abs(co[:, 0] - ex), np.abs(co[:, 1] - ey))
        bad = drift > xy_tol
        nbad = int(bad.sum())
        if nbad:
            rep["xy_drift"] += nbad
            rep["max_xy_drift"] = max(rep["max_xy_drift"], float(drift.max()))
            msg = "%s: %d vertices moved sideways (max %.3f cells, tolerance %.3f); keep sculpt Lock X/Y on" % (name, nbad, float(drift.max()), xy_tol)
            if not allow_xy:
                raise RoundTripError(msg)
            rep["warnings"].append(msg + " - their XY is ignored, Z kept")
        delta = co[:, 2] - orig
        delta[np.abs(delta) < EPS] = 0.0
        locked = (flags & F_LOCKED) != 0
        rev = locked & (delta != 0)
        if rev.any():
            rep["locked_reverted"] += int(rev.sum())
            for bit, why in ((F_TOWN, "city/vanilla"), (F_RIM, "world rim"), (F_PORTAL, "portal corridor")):
                k = int((rev & ((flags & bit) != 0)).sum())
                if k:
                    rep["locked_reverted_by_reason"][why] = rep["locked_reverted_by_reason"].get(why, 0) + k
            rep["warnings"].append("%s: %d locked vertices were edited and reverted" % (name, int(rev.sum())))
            delta[rev] = 0.0
        ch = delta != 0
        k = int(ch.sum())
        g = {"anchor": name, "index": comp["index"], "vertices": n, "samples_changed": k,
             "max_abs_delta": round(float(np.abs(delta).max()) if n else 0.0, 4),
             "raised": int((delta > 0).sum()), "lowered": int((delta < 0).sum())}
        rep["groups"].append(g)
        rep["samples_changed"] += k
        rep["max_abs_delta"] = max(rep["max_abs_delta"], g["max_abs_delta"])
        if k and maps is not None and "owner" in o:
            own = np.asarray(o["owner"])[ch]
            ids, cnt = np.unique(own, return_counts=True)
            for i, c in zip(ids, cnt):
                nm = maps[int(i)] if 0 <= int(i) < len(maps) else str(int(i))
                rep["per_map"][nm] = rep["per_map"].get(nm, 0) + int(c)
        if k == 0:
            continue
        out["comps"].append({kk: comp[kk] for kk in ("index", "anchor", "x0", "y0", "w", "h", "shift_x", "shift_y")})
        out["arrays"].append({
            "idx": cell[ch].astype("<i4"),
            "delta": delta[ch].astype("<f4"),
            "orig": orig[ch].astype("<f4"),
            "fill": ((flags[ch] & F_FILL) != 0).astype("u1"),
        })
    return out, rep


def write_override(path, ov, source_build, source_commit):
    meta = {"version": VERSION, "kind": "seamless-sculpt-override", "source_build": source_build,
            "source_commit": source_commit, "created": time.strftime("%Y-%m-%dT%H:%M:%S%z"), "comps": ov["comps"]}
    arrs = {"meta": np.frombuffer(json.dumps(meta).encode(), dtype="u1")}
    for k, a in enumerate(ov["arrays"]):
        for name, v in a.items():
            arrs["c%d_%s" % (k, name)] = v
    np.savez_compressed(path, **arrs)
    return meta


def read_override(path):
    z = np.load(path)
    meta = json.loads(bytes(z["meta"]).decode())
    arrays = []
    for k in range(len(meta["comps"])):
        arrays.append({n: z["c%d_%s" % (k, n)] for n in ("idx", "delta", "orig", "fill")})
    return meta, arrays
