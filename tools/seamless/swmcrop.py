#!/usr/bin/env python3
"""Top-down crop of a seamless viewer export: swmcrop.py <vd dir> <x0> <y0> <x1> <y1> <out.png> [scale]
world coords (cells, +y north). Ground albedo shaded by height, with the water plane in blue; walkable cells tinted; hidden cells skipped."""
import sys, json, struct, io
import numpy as np
from PIL import Image
vd, x0, y0, x1, y1, out = sys.argv[1], *map(int, sys.argv[2:6]), sys.argv[6]
scale = int(sys.argv[7]) if len(sys.argv) > 7 else 2
ix = json.load(open(vd + '/index.json'))
W, H = x1 - x0, y1 - y0
img = np.zeros((H * scale, W * scale, 3), np.float32) + 20
def load(f):
    b = open(vd + '/' + f, 'rb').read()
    assert b[:4] == b'SWM2'
    w, h, step, flags = struct.unpack('<HHHH', b[4:12])
    o = 12
    hh = np.frombuffer(b, '<i2', w * h, o).reshape(h, w) / 4.0; o += w * h * 2
    fl = np.frombuffer(b, 'u1', w * h, o).reshape(h, w); o += w * h
    if flags & 1: o += w * h * 2
    wat = struct.unpack_from('<f', b, o)[0]; o += 4
    n = struct.unpack('<I', b[o:o + 4])[0]; o += 4 + n * 28
    ln = struct.unpack('<I', b[o:o + 4])[0]; o += 4
    tex = Image.open(io.BytesIO(b[o:o + ln])).convert('RGB') if ln else None
    o += ln
    gl = struct.unpack('<I', b[o:o + 4])[0]; o += 4
    grid = Image.open(io.BytesIO(b[o:o + gl])).convert('RGBA') if gl else None
    return w, h, step, hh, fl, tex, wat, grid
for m in ix['maps']:
    mx, my, w, h = m['x'], m['y'], m['w'], m['h']
    if mx >= x1 or my >= y1 or mx + w <= x0 or my + h <= y0: continue
    cw, ch, step, hh, fl, tex, wat, grid = load(m['file'])
    pw, ph = w * scale, h * scale
    t = np.asarray(tex.resize((pw, ph), Image.BILINEAR), np.float32) if tex is not None else np.full((ph, pw, 3), 90, np.float32)
    k = np.ones((step * scale, step * scale))
    hz = np.kron(hh[::-1], k)[:ph, :pw]            # row 0 = north now
    fz = np.kron(fl[::-1], np.ones((step * scale, step * scale), 'u1'))[:ph, :pw]
    gy, gx = np.gradient(hz)
    sh = np.clip(1.0 + 0.9 * (gx - gy) / scale, 0.5, 1.5)
    col = t * sh[..., None]
    wk = (fz & 1) > 0
    col[wk] = col[wk] * 0.85 + 12
    # water: GAT water cells (grid overlay, already north-up) and cells
    # under the local water plane (SWM row 0 is south, so flip like hh)
    wet = np.zeros((ph, pw), bool)
    if grid is not None:
        g = np.asarray(grid.resize((pw, ph), Image.NEAREST))
        wet |= (g[..., 2] > 180) & (g[..., 1] < 160) & (g[..., 0] < 90) & (g[..., 3] > 80)
    if wat == wat:  # not NaN
        wet |= hz < wat
    if wet.any():
        col[wet] = col[wet] * 0.35 + np.array([20, 90, 200], np.float32) * 0.65
    hd = (fz & 2) > 0
    px0, py0 = (mx - x0) * scale, (y1 - (my + h)) * scale
    ys, xs = max(py0, 0), max(px0, 0)
    ye, xe = min(py0 + ph, H * scale), min(px0 + pw, W * scale)
    if ye <= ys or xe <= xs: continue
    sub = col[ys - py0:ye - py0, xs - px0:xe - px0]
    hm = hd[ys - py0:ye - py0, xs - px0:xe - px0]
    dst = img[ys:ye, xs:xe]
    dst[~hm] = sub[~hm]
Image.fromarray(np.clip(img, 0, 255).astype('u1')).save(out)
print(out, img.shape)
