'use strict';
// Projected (3D) view helpers of the height editor (t509u). Pure: no DOM, no GL, so the
// tests run this file under node (see heighteditor3d_test.go) and height.html loads it as a
// plain script before proj-gl.js.
//
// A viewer map file (maps/<name>.swm, see export.go) holds the heightfield every `step`
// cells: heights are int16 in quarter cells, row 0 is the SOUTH row, column 0 the west one,
// so sample (c, r) sits at local cell (c*step, r*step) of the map (x east, y north).

const SWM_MAGIC = 0x324d5753; // "SWM2"

// swmParse reads the parts of a map file the projected view needs.
function swmParse(buf) {
  const v = new DataView(buf);
  if (v.byteLength < 12 || v.getUint32(0, true) !== SWM_MAGIC) return null;
  const w = v.getUint16(4, true), h = v.getUint16(6, true), step = v.getUint16(8, true), fl = v.getUint16(10, true);
  const n = w * h;
  if (!w || !h || !step || v.byteLength < 12 + n * 3 + 4) return null;
  const hts = new Float32Array(n);
  for (let i = 0; i < n; i++) hts[i] = v.getInt16(12 + i * 2, true) / 4;
  const walk = new Uint8Array(n);
  for (let i = 0; i < n; i++) walk[i] = v.getUint8(12 + n * 2 + i);
  const lvl = v.getFloat32(12 + n * 3 + (fl & 1 ? n * 2 : 0), true);
  return { w, h, step, hts, walk, lvl: Number.isNaN(lvl) ? null : lvl };
}

function clampv(v, lo, hi) { return v < lo ? lo : v > hi ? hi : v; }

// heightAt is the bilinear local height at local cell (lx, ly), clamped to the grid.
function heightAt(g, lx, ly) {
  const fx = clampv(lx / g.step, 0, g.w - 1), fy = clampv(ly / g.step, 0, g.h - 1);
  const c0 = Math.floor(fx), r0 = Math.floor(fy), c1 = Math.min(c0 + 1, g.w - 1), r1 = Math.min(r0 + 1, g.h - 1);
  const tx = fx - c0, ty = fy - r0;
  const a = g.hts[r0 * g.w + c0], b = g.hts[r0 * g.w + c1], c = g.hts[r1 * g.w + c0], d = g.hts[r1 * g.w + c1];
  return (a * (1 - tx) + b * tx) * (1 - ty) + (c * (1 - tx) + d * tx) * ty;
}
// walkAt is whether the nearest sample is walkable (bit 0 of the walk byte).
function walkAt(g, lx, ly) {
  const c = clampv(Math.round(lx / g.step), 0, g.w - 1), r = clampv(Math.round(ly / g.step), 0, g.h - 1);
  return (g.walk[r * g.w + c] & 1) === 1;
}

// hiddenAt is whether the nearest sample is hidden (bit 1 of the walk byte: past a blended seam).
function hiddenAt(g, lx, ly) {
  const c = clampv(Math.round(lx / g.step), 0, g.w - 1), r = clampv(Math.round(ly / g.step), 0, g.h - 1);
  return (g.walk[r * g.w + c] & 2) === 2;
}

// meshIndices lists the triangles of the heightfield inside the drawn box (local cells
// [west, south, east, north], inclusive); a quad is dropped when two or more of its corners
// are hidden (bit 1: past a blended seam, the neighbour draws that surface).
function meshIndices(g, drawn) {
  const d = drawn || [0, 0, g.w * g.step - 1, g.h * g.step - 1];
  const c0 = clampv(Math.floor(d[0] / g.step), 0, g.w - 1), c1 = clampv(Math.ceil((d[2] + 1) / g.step), 0, g.w - 1);
  const r0 = clampv(Math.floor(d[1] / g.step), 0, g.h - 1), r1 = clampv(Math.ceil((d[3] + 1) / g.step), 0, g.h - 1);
  const out = [];
  for (let r = r0; r < r1; r++) for (let c = c0; c < c1; c++) {
    const i00 = r * g.w + c, i10 = i00 + 1, i01 = i00 + g.w, i11 = i01 + 1;
    const hid = ((g.walk[i00] >> 1) & 1) + ((g.walk[i10] >> 1) & 1) + ((g.walk[i01] >> 1) & 1) + ((g.walk[i11] >> 1) & 1);
    if (hid >= 2) continue;
    out.push(i00, i10, i11, i00, i11, i01);
  }
  return out;
}

// contactOf is where two maps' drawn boxes (world cells, inclusive {x0,y0,x1,y1}) face each
// other: across a gap of at most 3 cells, or overlapping by any amount (deliberate overlaps push
// one map's bad cells past the other's edge, t512u), with 6 or more cells shared along the seam
// (the tooling's boxesContact / drawnTouch). The facing axis is the one with the smaller
// penetration. axis 'x': a vertical seam line x = pos from y = lo to hi, the low (west) box on
// one side; axis 'y': a horizontal one, the low (south) box below. lowIsA says whether the
// first argument is the low side.
function contactOf(a, b) {
  const gx = Math.max(b.x0 - a.x1, a.x0 - b.x1) - 1, gy = Math.max(b.y0 - a.y1, a.y0 - b.y1) - 1;
  if (gx >= gy) {
    const lo = Math.max(a.y0, b.y0), hi = Math.min(a.y1, b.y1) + 1;
    if (gx > 3 || hi - lo < 6) return null;
    const lowIsA = a.x0 <= b.x0, L = lowIsA ? a : b, H = lowIsA ? b : a;
    return { axis: 'x', pos: (L.x1 + 1 + H.x0) / 2, lo, hi, gap: gx, lat: hi - lo, lowIsA };
  }
  const lo = Math.max(a.x0, b.x0), hi = Math.min(a.x1, b.x1) + 1;
  if (gy > 3 || hi - lo < 6) return null;
  const lowIsA = a.y0 <= b.y0, L = lowIsA ? a : b, H = lowIsA ? b : a;
  return { axis: 'y', pos: (L.y1 + 1 + H.y0) / 2, lo, hi, gap: gy, lat: hi - lo, lowIsA };
}

// contactPairs: every pair of items ({name, b: drawn box}) whose drawn boxes touch or overlap,
// whatever group they are in. This is the one definition of "neighbour" the editor uses.
function contactPairs(items) {
  const out = [];
  for (let i = 0; i < items.length; i++) for (let j = i + 1; j < items.length; j++) {
    const ct = contactOf(items[i].b, items[j].b);
    if (ct) out.push({ a: items[i].name, b: items[j].name, ct });
  }
  return out;
}
// joinRows is what the editor lists as joins: one row per touching pair (carrying the measured
// seam from the build, or null when the build has no walkable floor to measure there), plus a
// row for every measured join that runs through a generated map (via), which is a bridge and
// not a touching pair.
function joinRows(items, seams) {
  const have = new Set(items.map(i => i.name)), key = (a, b) => (a < b ? a + '|' + b : b + '|' + a);
  const meas = new Map();
  for (const s of seams || []) if (!s.via && have.has(s.a) && have.has(s.b)) meas.set(key(s.a, s.b), s);
  const rows = [];
  for (const c of contactPairs(items)) {
    const s = meas.get(key(c.a, c.b));
    rows.push(s ? { ...s, ct: c.ct, u: false } : { a: c.a, b: c.b, n: 0, ct: c.ct, u: true });
  }
  for (const s of seams || []) if (s.via && have.has(s.a) && have.has(s.b)) rows.push({ ...s, ct: null, u: false });
  return rows;
}
// neighbourSets: map name -> sorted names of the maps it touches (via rows are not neighbours)
function neighbourSets(items, seams) {
  const out = {};
  for (const i of items) out[i.name] = [];
  for (const r of joinRows(items, seams)) if (!r.via) { out[r.a].push(r.b); out[r.b].push(r.a); }
  for (const k in out) out[k].sort();
  return out;
}

// untiltFit is "auto-untilt": the edit tilt (slopes in height per cell) that cancels the map-wide grade of what
// is displayed, starting from the tilt tl0 already shown (null for none). A dry map is exact in one pass; under a
// water plane the tilt is scaled down near the water, so a pass cancels only part of the grade and the fit is
// repeated (at most 8 passes, until under 0.1 cell of rise is left). first / last are the fits before and after.
function untiltFit(g, tl0, wet, w, h) {
  const cx = (w - 1) / 2, cy = (h - 1) / 2, wl = g.lvl === null || g.lvl === undefined ? null : g.lvl;
  const first = fitTrendPlane(g, tl0, wet);
  if (!first.ok) return { ok: false, ax: tl0 ? tl0.ax : 0, ay: tl0 ? tl0.ay : 0, first, last: first, passes: 0 };
  let ax = tl0 ? tl0.ax : 0, ay = tl0 ? tl0.ay : 0, last = first, passes = 0;
  for (; passes < 8; passes++) {
    if (Math.hypot(last.ax * (w - 1), last.ay * (h - 1)) < 0.1) break;
    ax -= last.ax; ay -= last.ay;
    const nx = fitTrendPlane(g, { ax, ay, cx, cy, wl }, wet);
    if (!nx.ok) break;
    last = nx;
  }
  return { ok: true, ax, ay, first, last, passes };
}
// A side of a seam: {g: parsed swm, m: {x, y}, b: drawn box in world cells, z: world offset, tl: tilt edit (below) or null}.
function sidePoint(S, wx, wy) { // the nearest point of the side's drawn box
  return [clampv(wx, S.b.x0, S.b.x1 + 1), clampv(wy, S.b.y0, S.b.y1 + 1)];
}
function sideHeight(S, wx, wy) { // world height and walkability at a world point
  const lx = wx - S.m.x, ly = wy - S.m.y, h0 = heightAt(S.g, lx, ly);
  return { h: h0 + tiltDelta(S.tl, lx, ly, h0) + S.z, walk: walkAt(S.g, lx, ly) };
}

// ---- planar tilt (t524u) ----
// A side may carry tl = {ax, ay, cx, cy, wl}: the map's tilt edit on top of the baked heights, slopes in
// height per cell (+x east, +y north) about the cell (cx, cy) = ((W-1)/2, (H-1)/2), and wl the local water
// plane (null when dry). The same plane tilt.go adds in the build: a map with a water plane keeps it level, so
// the plane is scaled by the land's height over the water divided by |plane|+1, clamped to [0, 1] (the shore and the
// sea floor stay put, land never sinks under the water). The 3D vertex shader computes the same thing.
function tiltDelta(tl, lx, ly, h) {
  if (!tl || (!tl.ax && !tl.ay)) return 0;
  const d = tl.ax * (lx - tl.cx) + tl.ay * (ly - tl.cy);
  if (tl.wl === null || tl.wl === undefined) return d;
  return d * clampv((h - tl.wl) / (Math.abs(d) + 1), 0, 1);
}
function percentileOf(v, p) { // level.go percentile: nearest rank of the sorted values
  const s = v.slice().sort((a, b) => a - b), k = Math.round(p / 100 * (s.length - 1));
  return s[clampv(k, 0, s.length - 1)];
}
// fitTrendPlane is level.go fitTrendPlane on the map file's grid: z = ax x + ay y + c through the low floor
// (p10 of the walkable dry cells) of each 20-cell tile, dropping tiles more than max(3, 2.5 MAD) off the fit for
// three rounds. tl is a tilt edit already shown (the fit is of what is displayed); wet(lx, ly) is painted water.
// ax, ay are slopes in height per cell; ok is false when fewer than 6 tiles have a floor.
function fitTrendPlane(g, tl, wet) {
  const ts = 20, W = g.w * g.step, H = g.h * g.step, need = Math.max(3, Math.ceil(20 / (g.step * g.step)));
  const xs = [], ys = [], zs = [];
  for (let ty = 0; ty < H; ty += ts) for (let tx = 0; tx < W; tx += ts) {
    const v = [];
    for (let r = Math.ceil(ty / g.step); r < Math.min(g.h, Math.ceil(Math.min(H, ty + ts) / g.step)); r++) {
      for (let c = Math.ceil(tx / g.step); c < Math.min(g.w, Math.ceil(Math.min(W, tx + ts) / g.step)); c++) {
        const i = r * g.w + c, lx = c * g.step, ly = r * g.step;
        if (!(g.walk[i] & 1)) continue;
        const h = g.hts[i] + tiltDelta(tl, lx, ly, g.hts[i]);
        if (g.lvl !== null && g.lvl !== undefined && h <= g.lvl) continue;
        if (wet && wet(lx, ly)) continue;
        v.push(h);
      }
    }
    if (v.length < need) continue;
    xs.push(tx + ts / 2); ys.push(ty + ts / 2); zs.push(percentileOf(v, 10));
  }
  const out = { ax: 0, ay: 0, c: 0, n: zs.length, ok: false, r2: 0, med: 0 };
  if (zs.length < 6) return out;
  out.med = median(zs);
  let use = zs.map(() => true);
  for (let round = 0; round < 3; round++) {
    let sx = 0, sy = 0, sz = 0, sxx = 0, syy = 0, sxy = 0, sxz = 0, syz = 0, n = 0;
    for (let t = 0; t < zs.length; t++) if (use[t]) { sx += xs[t]; sy += ys[t]; sz += zs[t]; sxx += xs[t] * xs[t]; syy += ys[t] * ys[t]; sxy += xs[t] * ys[t]; sxz += xs[t] * zs[t]; syz += ys[t] * zs[t]; n++; }
    const det = (a, b, c, d, e, f, g2, h, i) => a * (e * i - f * h) - b * (d * i - f * g2) + c * (d * h - e * g2);
    const D = det(sxx, sxy, sx, sxy, syy, sy, sx, sy, n);
    if (Math.abs(D) < 1e-9) break;
    const ax = det(sxz, sxy, sx, syz, syy, sy, sz, sy, n) / D, ay = det(sxx, sxz, sx, sxy, syz, sy, sx, sz, n) / D, c = det(sxx, sxy, sxz, sxy, syy, syz, sx, sy, sz) / D;
    out.ax = ax; out.ay = ay; out.c = c; out.ok = true;
    const res = zs.map((z, t) => Math.abs(z - (ax * xs[t] + ay * ys[t] + c))), cut = Math.max(3, 2.5 * median(res));
    use = res.map(r => r <= cut);
  }
  let ss = 0, st = 0;
  for (let t = 0; t < zs.length; t++) { const r = zs[t] - (out.ax * xs[t] + out.ay * ys[t] + out.c); ss += r * r; st += (zs[t] - out.med) * (zs[t] - out.med); }
  out.r2 = st > 0 ? 1 - ss / st : 0;
  return out;
}
function seamPoint(ct, t) { return ct.axis === 'x' ? [ct.pos, t] : [t, ct.pos]; }

// floorStep is the pipeline's seam measure (level.go seamFloors) done in the browser for a join the
// build has not measured, or that moved: per line across the seam the first walkable dry cell within
// 24 cells of each side's drawn edge (border hills keep the floor a few cells back), then the median
// of B's floors minus A's. A side may carry wet(lx, ly), true on painted water (maps whose water
// is a grid, not a plane). Null when either side has fewer than 6 lines with a floor.
function floorStep(ct, A, B) {
  const ha = [], hb = [];
  const take = (S, low, t, out) => {
    for (let d = 0; d < 24; d++) {
      const wx = ct.axis === 'x' ? (low ? S.b.x1 + 0.5 - d : S.b.x0 + 0.5 + d) : t + 0.5;
      const wy = ct.axis === 'x' ? t + 0.5 : (low ? S.b.y1 + 0.5 - d : S.b.y0 + 0.5 + d);
      const lx = wx - S.m.x, ly = wy - S.m.y;
      if (lx < 0 || ly < 0 || lx >= S.g.w * S.g.step || ly >= S.g.h * S.g.step) return;
      const h0 = heightAt(S.g, lx, ly), h = h0 + tiltDelta(S.tl, lx, ly, h0);
      if (walkAt(S.g, lx, ly) && !hiddenAt(S.g, lx, ly) && (S.g.lvl === null || h >= S.g.lvl) && !(S.wet && S.wet(lx, ly))) { out.push(h + S.z); return; }
    }
  };
  for (let t = Math.ceil(ct.lo); t < ct.hi; t++) { take(A, ct.lowIsA, t, ha); take(B, !ct.lowIsA, t, hb); }
  if (ha.length < 6 || hb.length < 6) return null;
  return { step: median(hb) - median(ha), n: Math.min(ha.length, hb.length) };
}

// edgeSamples walks the seam every `len` cells and reads each side's edge height. step is the
// climb walking from A to B (the editor's seam step is the same difference).
function edgeSamples(ct, A, B, len) {
  const out = [];
  const n = Math.max(1, Math.round((ct.hi - ct.lo) / len));
  for (let i = 0; i <= n; i++) {
    const t = ct.lo + (ct.hi - ct.lo) * i / n;
    const p = seamPoint(ct, t);
    const pa = sidePoint(A, p[0], p[1]), pb = sidePoint(B, p[0], p[1]);
    const a = sideHeight(A, pa[0], pa[1]), b = sideHeight(B, pb[0], pb[1]);
    out.push({ t, pa, pb, ha: a.h, hb: b.h, wa: a.walk, wb: b.walk, step: b.h - a.h });
  }
  return out;
}
function median(v) {
  if (!v.length) return 0;
  const s = v.slice().sort((x, y) => x - y), m = s.length >> 1;
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
}

// profileAt cuts across the seam at lateral position t: n+1 samples from -span to +span cells
// from the seam, the low side's map and the high side's map each only inside its own drawn box
// (null elsewhere, so a gap shows as a gap and an overlap as two lines).
function profileAt(ct, A, B, t, span, n) {
  const low = ct.lowIsA ? A : B, high = ct.lowIsA ? B : A;
  const d = [], lo = [], hi = [];
  const rng = S => ct.axis === 'x' ? [S.b.x0, S.b.x1 + 1] : [S.b.y0, S.b.y1 + 1];
  const lat = S => ct.axis === 'x' ? [S.b.y0, S.b.y1 + 1] : [S.b.x0, S.b.x1 + 1];
  const at = (S, q) => {
    const r = rng(S), l = lat(S);
    if (q < r[0] - 1e-6 || q > r[1] + 1e-6) return null;
    const tt = clampv(t, l[0], l[1]);
    return ct.axis === 'x' ? sideHeight(S, q, tt).h : sideHeight(S, tt, q).h;
  };
  for (let i = 0; i <= n; i++) {
    const dd = -span + 2 * span * i / n;
    d.push(dd); lo.push(at(low, ct.pos + dd)); hi.push(at(high, ct.pos + dd));
  }
  return { d, low: lo, high: hi, lowIsA: ct.lowIsA };
}

// ---- camera maths (column-major 4x4, like GL)
function m4mul(a, b) {
  const o = new Array(16).fill(0);
  for (let c = 0; c < 4; c++) for (let r = 0; r < 4; r++) { let s = 0; for (let k = 0; k < 4; k++) s += a[k * 4 + r] * b[c * 4 + k]; o[c * 4 + r] = s; }
  return o;
}
function m4persp(fovy, asp, n, f) {
  const t = 1 / Math.tan(fovy / 2);
  return [t / asp, 0, 0, 0, 0, t, 0, 0, 0, 0, (f + n) / (n - f), -1, 0, 0, 2 * f * n / (n - f), 0];
}
function m4ortho(hh, asp, n, f) { // half height hh
  const hw = hh * asp;
  return [1 / hw, 0, 0, 0, 0, 1 / hh, 0, 0, 0, 0, 2 / (n - f), 0, 0, 0, (f + n) / (n - f), 1];
}
function v3sub(a, b) { return [a[0] - b[0], a[1] - b[1], a[2] - b[2]]; }
function v3cross(a, b) { return [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]; }
function v3norm(a) { const l = Math.hypot(a[0], a[1], a[2]) || 1; return [a[0] / l, a[1] / l, a[2] / l]; }
function m4look(eye, tg, up) {
  const f = v3norm(v3sub(tg, eye)), s = v3norm(v3cross(f, up)), u = v3cross(s, f);
  return [s[0], u[0], -f[0], 0, s[1], u[1], -f[1], 0, s[2], u[2], -f[2], 0,
    -(s[0] * eye[0] + s[1] * eye[1] + s[2] * eye[2]), -(u[0] * eye[0] + u[1] * eye[1] + u[2] * eye[2]), f[0] * eye[0] + f[1] * eye[1] + f[2] * eye[2], 1];
}
// orbitEye: the eye of an orbit camera {tx,ty,tz,yaw,pitch,dist}; yaw 0 looks north from the
// south, positive yaw swings the eye east, pitch is the elevation angle.
function orbitEye(c) {
  const cp = Math.cos(c.pitch);
  return [c.tx + c.dist * cp * Math.sin(c.yaw), c.ty - c.dist * cp * Math.cos(c.yaw), c.tz + c.dist * Math.sin(c.pitch)];
}
function camMatrices(c, asp, ortho, fov) {
  const eye = orbitEye(c);
  const view = m4look(eye, [c.tx, c.ty, c.tz], [0, 0, 1]);
  const proj = ortho ? m4ortho(c.dist * Math.tan(fov / 2), asp, -c.dist * 20, c.dist * 20)
    : m4persp(fov, asp, Math.max(0.3, c.dist * 0.02), c.dist * 60 + 2000);
  return { eye, view, proj, vp: m4mul(proj, view) };
}
// project returns normalised device coordinates [x, y, w-divided z] and the clip w.
function project(vp, p) {
  const x = vp[0] * p[0] + vp[4] * p[1] + vp[8] * p[2] + vp[12], y = vp[1] * p[0] + vp[5] * p[1] + vp[9] * p[2] + vp[13];
  const z = vp[2] * p[0] + vp[6] * p[1] + vp[10] * p[2] + vp[14], w = vp[3] * p[0] + vp[7] * p[1] + vp[11] * p[2] + vp[15];
  return { x: x / w, y: y / w, z: z / w, w };
}
// panTarget moves an orbit camera's target over the ground by a drag of (dx, dy) pixels.
function panTarget(c, dx, dy, pxToCells) {
  const k = pxToCells;
  c.tx -= Math.cos(c.yaw) * dx * k + Math.sin(c.yaw) * dy * k / Math.max(0.25, Math.sin(c.pitch));
  c.ty -= Math.sin(c.yaw) * dx * k - Math.cos(c.yaw) * dy * k / Math.max(0.25, Math.sin(c.pitch));
}
