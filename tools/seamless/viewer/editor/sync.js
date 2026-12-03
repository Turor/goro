'use strict';
// Shared working state of the tile editor (editor.html) and the height editor (height.html), t515u.
//
// One state, the "draft": whole-map moves and whole-map vertical offsets, ABSOLUTE (the values the
// combined export file holds), each entry stamped with a logical time. Both editors read the published
// index, put the draft on top of it, and write every change back. The draft lives in localStorage
// (shared by every tab of the browser, live through BroadcastChannel) and, on the design-doc origin,
// in a small server store so a phone and a laptop see the same edits. Entries merge per map and per
// field, newest stamp wins, so merging is order independent and repeatable.
//
// Everything above "browser layer" is pure (no DOM) and is what the node tests run.

// ---- file format (shared by both editors' export / import, and read by the pipeline) ----
function zround(v) { return Math.round(v * 100) / 100; }
function zfmt(v) { let s = (Math.round(v * 100) / 100).toFixed(2).replace(/0+$/, '').replace(/\.$/, ''); return (s === '' || s === '-' || s === '-0') ? '0' : s; }
// planar tilt (t524u): per map two slopes (height change per cell, +x east, +y north) about the map centre,
// ABSOLUTE like the offsets: tilts: {map: {x: <slope>, y: <slope>}}. Six decimals (1e-6 per cell is 0.0004 over a map).
function tround(v) { return Math.round(v * 1e6) / 1e6; }
function tfmt(v) { const s = tround(v).toFixed(6).replace(/0+$/, '').replace(/\.$/, ''); return (s === '' || s === '-' || s === '-0') ? '0' : s; }
function tiltNZ(t) { return !!t && (Math.abs(t.x || 0) >= 5e-7 || Math.abs(t.y || 0) >= 5e-7); }
function tiltLines(tilts) {
  const names = Object.keys(tilts || {}).filter(n => tiltNZ(tilts[n])).sort();
  if (!names.length) return [];
  const lines = ['tilts:'];
  for (const n of names) lines.push('  ' + n + ': {x: ' + tfmt(tilts[n].x || 0) + ', y: ' + tfmt(tilts[n].y || 0) + '}');
  return lines;
}
function tImport(text) {
  const out = {};
  let inT = false;
  for (const ln of text.split('\n')) {
    if (/^\S/.test(ln)) { inT = /^tilts:\s*(#.*)?$/.test(ln); continue; }
    if (!inT) continue;
    const num = '(-?\\d+(?:\\.\\d+)?(?:[eE][-+]?\\d+)?)';
    const k = ln.match(new RegExp('^\\s+([A-Za-z0-9_@\\-]+):\\s*\\{\\s*x:\\s*' + num + ',\\s*y:\\s*' + num + '\\s*\\}'));
    if (k) out[k[1]] = { x: tround(parseFloat(k[2])), y: tround(parseFloat(k[3])) };
  }
  return out;
}
function zExport(off, tilts) {
  const lines = ['# seamless height editor export: whole-map vertical offsets (cells),', '# added to the solved offset of each map; cumulative, safe to apply twice', 'version: 1', 'z_offsets:'];
  for (const n of Object.keys(off).sort()) { if (Math.abs(off[n]) >= 0.005) lines.push('  ' + n + ': ' + zfmt(off[n])); }
  lines.push(...tiltLines(tilts));
  return lines.join('\n') + '\n';
}
function zImport(text) {
  const out = {};
  let inZ = false;
  for (const ln of text.split('\n')) {
    if (/^\S/.test(ln)) { inZ = /^z_offsets:\s*(#.*)?$/.test(ln); continue; }
    if (!inZ) continue;
    const k = ln.match(/^\s+([A-Za-z0-9_@\-]+):\s*(-?\d+(?:\.\d+)?)\s*(#.*)?$/);
    if (k) out[k[1]] = parseFloat(k[2]);
  }
  return out;
}
// layout + height file (t510u). moves are the layout_override moves (cells, +x east, +y north,
// relative to the solved layout), z_offsets the whole-map vertical offsets; both cumulative and
// absolute, so the file is safe to apply twice. layout_snaps is a separate plan file the plan adds
// again, so the moves written here are the displayed ones minus the snaps.
function fileMoves(override, snaps, edits) {
  const out = {}, names = new Set([...Object.keys(override || {}), ...Object.keys(edits || {})]);
  for (const n of names) {
    const o = (override || {})[n] || [0, 0], s = (snaps || {})[n] || [0, 0], e = (edits || {})[n] || [0, 0];
    const v = [o[0] - s[0] + e[0], o[1] - s[1] + e[1]];
    if (v[0] || v[1]) out[n] = v;
  }
  return out;
}
// the editor edits that make the displayed layout equal a file's moves (inverse of fileMoves)
function editsFromMoves(moves, override, snaps) {
  const out = {}, names = new Set([...Object.keys(override || {}), ...Object.keys(moves || {})]);
  for (const n of names) {
    const o = (override || {})[n] || [0, 0], s = (snaps || {})[n] || [0, 0], v = (moves || {})[n] || [0, 0];
    const e = [v[0] - (o[0] - s[0]), v[1] - (o[1] - s[1])];
    if (e[0] || e[1]) out[n] = e;
  }
  return out;
}
function lxExport(moves, off, when, tilts) {
  const lines = ['# seamless editor export (' + (when || 'layout + height') + '): whole-map world moves (cells, +x east, +y north,', '# relative to the solved layout; strips named <map>_* move with their map) and whole-map vertical offsets', '# (cells, added to the solved offset) and optional whole-map planar tilts (height per cell, about the map centre).', '# Cumulative and absolute: safe to apply twice.', 'version: 1', 'moves:'];
  for (const n of Object.keys(moves).sort()) lines.push('  ' + n + ': {x: ' + moves[n][0] + ', y: ' + moves[n][1] + '}');
  lines.push('z_offsets:');
  for (const n of Object.keys(off).sort()) { if (Math.abs(off[n]) >= 0.005) lines.push('  ' + n + ': ' + zfmt(off[n])); }
  lines.push(...tiltLines(tilts));
  return lines.join('\n') + '\n';
}
function lxImport(text) {
  const moves = {}, z = zImport(text), tilts = tImport(text);
  let inM = false, hasMoves = false, hasZ = false, hasTilts = false;
  for (const ln of text.split('\n')) {
    if (/^\S/.test(ln)) { inM = /^moves:\s*(#.*)?$/.test(ln); if (inM) hasMoves = true; if (/^z_offsets:/.test(ln)) hasZ = true; if (/^tilts:/.test(ln)) hasTilts = true; continue; }
    if (!inM) continue;
    const k = ln.match(/^\s+([A-Za-z0-9_@\-]+):\s*\{\s*x:\s*(-?\d+),\s*y:\s*(-?\d+)\s*\}/);
    if (k) moves[k[1]] = [+k[2], +k[3]];
  }
  return { moves, z, tilts, hasMoves, hasZ, hasTilts };
}

// ---- the editors' maps <-> the file ----
// a generated map (extension, strip, connector) follows its real map unless the layout moves it itself
function isGenMap(m) { return /^(ext|new|fill|valley|lake)/.test(m.class || m.cls || '') || m.name.startsWith('trans_') || /_(ext|south|north|east|west)(_|$)/.test(m.name); }
function hasOverride(idx, n) { return !!(idx.override && idx.override[n]); }
function mapChildren(maps, m) { return maps.filter(o => o !== m && o.name.startsWith(m.name + '_') && o.gen); }
// maps carry dx, dy (cells) and dz (height) as edits on top of the published index; this is the
// file those edits make (what both editors export)
function mapsToFile(maps, idx) {
  const edits = {};
  for (const m of maps) {
    if (!m.dx && !m.dy) continue;
    // a strip that follows its moved parent is not listed (the pipeline moves it with the parent)
    if (m.gen && maps.some(p => !p.gen && m.name.startsWith(p.name + '_') && (p.dx || p.dy)) && !hasOverride(idx, m.name)) continue;
    edits[m.name] = [m.dx, m.dy];
  }
  const z = {}, zov = idx.z_override || {};
  for (const n of Object.keys(zov)) z[n] = zov[n];
  for (const m of maps) if (m.dz) z[m.name] = zround((zov[m.name] || 0) + m.dz);
  const tilts = {}, tov = idx.tilt_override || {};
  for (const n of Object.keys(tov)) tilts[n] = { x: tov[n].x || 0, y: tov[n].y || 0 };
  for (const m of maps) {
    if (m.gen || (!m.dtx && !m.dty)) continue; // a generated map follows its neighbours
    const b = tov[m.name] || {};
    tilts[m.name] = { x: tround((b.x || 0) + (m.dtx || 0)), y: tround((b.y || 0) + (m.dty || 0)) };
  }
  return { moves: fileMoves(idx.override, idx.layout_snaps, edits), z, tilts };
}
// the edits {name: {dx, dy, dz, dtx, dty}} that make the published index plus them equal `file` (inverse of mapsToFile)
function fileToEdits(file, maps, idx) {
  const out = {}, zov = idx.z_override || {}, tov = idx.tilt_override || {}, by = {}, ft = file.tilts;
  for (const m of maps) {
    by[m.name] = m;
    const f = (ft && ft[m.name]) || {}, b = tov[m.name] || {};
    out[m.name] = { dx: 0, dy: 0, dz: m.gen ? 0 : zround(((file.z || {})[m.name] || 0) - (zov[m.name] || 0)), dtx: (!ft || m.gen) ? 0 : tround((f.x || 0) - (b.x || 0)), dty: (!ft || m.gen) ? 0 : tround((f.y || 0) - (b.y || 0)) };
  }
  const ed = editsFromMoves(file.moves, idx.override, idx.layout_snaps);
  for (const n of Object.keys(ed)) {
    const m = by[n]; if (!m) continue;
    out[n].dx += ed[n][0]; out[n].dy += ed[n][1];
    for (const c of mapChildren(maps, m)) if (!hasOverride(idx, c.name)) { out[c.name].dx += ed[n][0]; out[c.name].dy += ed[n][1]; }
  }
  return out;
}

// ---- the draft ----
// draft = { v: 1, base: <key of the published world it was made on>, mv: {map: {v: [x, y] | null, t}}, z: {map: {v: number | null, t}},
//           tx / ty (t524u): {map: {v: slope | null, t}}, the absolute tilt slopes (older drafts have neither: read as empty) }
// v null = "no edit, the published value". t = logical time (ms, kept above everything seen).
var DRAFT_MAX = 1000, NAME_RE = /^[A-Za-z0-9_@-]{1,48}$/, DKEYS = ['mv', 'z', 'tx', 'ty'], TILT_MAX = 1;
function dNew(base) { return { v: 1, base: base || '', mv: {}, z: {}, tx: {}, ty: {} }; }
function dClone(d) { return JSON.parse(JSON.stringify(d)); }
function dBaseKey(idx) { // fingerprint of what the published index says about layout and heights
  const parts = [sortObj(idx.override), sortObj(idx.layout_snaps), sortObj(idx.z_override)];
  if (Object.keys(idx.tilt_override || {}).length) parts.push(sortObj(idx.tilt_override)); // absent = the key older drafts carry
  const s = JSON.stringify(parts);
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 0x01000193) >>> 0; }
  return h.toString(16).padStart(8, '0');
}
function sortObj(o) { const r = {}; for (const k of Object.keys(o || {}).sort()) r[k] = o[k]; return r; }
function dMaxT(d) {
  let t = 0;
  for (const k of DKEYS) for (const n in (d[k] || {})) if (d[k][n].t > t) t = d[k][n].t;
  return t;
}
function dTick(d, now) { return Math.max(now, dMaxT(d) + 1); }
function eqMv(a, b) { return (a === null && b === null) || (!!a && !!b && a[0] === b[0] && a[1] === b[1]); }
function eqZ(a, b) { return (a === null && b === null) || (a !== null && b !== null && zround(a) === zround(b)); }
function eqT(a, b) { return (a === null && b === null) || (a !== null && b !== null && tround(a) === tround(b)); }
function pickEntry(x, y) {
  if (!x) return y; if (!y) return x;
  if (x.t !== y.t) return x.t > y.t ? x : y;
  return JSON.stringify(x.v) >= JSON.stringify(y.v) ? x : y; // deterministic tie break
}
// commutative, associative, idempotent
function dMerge(a, b) {
  const out = dNew(dMaxT(b) >= dMaxT(a) ? b.base : a.base);
  for (const k of DKEYS) {
    const ak = a[k] || {}, bk = b[k] || {};
    for (const n of new Set([...Object.keys(ak), ...Object.keys(bk)])) out[k][n] = pickEntry(ak[n], bk[n]);
  }
  return out;
}
function dEqual(a, b) { return JSON.stringify([a.base, ...DKEYS.map(k => sortObj(a[k]))]) === JSON.stringify([b.base, ...DKEYS.map(k => sortObj(b[k]))]); }
function baseMoves(idx) { return fileMoves(idx.override, idx.layout_snaps, {}); }
// the file the draft makes on the published index: published values with the draft's edits on top
function dEffective(d, idx) {
  const moves = baseMoves(idx), z = {}, zov = idx.z_override || {};
  for (const n of Object.keys(zov)) z[n] = zov[n];
  for (const n of Object.keys(d.mv)) { const v = d.mv[n].v; if (v === null) continue; if (v[0] || v[1]) moves[n] = [v[0], v[1]]; else delete moves[n]; }
  for (const n of Object.keys(d.z)) { const v = d.z[n].v; if (v === null) continue; if (Math.abs(v) >= 0.005) z[n] = zround(v); else delete z[n]; }
  const tilts = {}, tov = idx.tilt_override || {};
  for (const n of Object.keys(tov)) tilts[n] = { x: tov[n].x || 0, y: tov[n].y || 0 };
  for (const [k, f] of [['tx', 'x'], ['ty', 'y']]) {
    for (const n of Object.keys(d[k] || {})) { const v = d[k][n].v; if (v === null) continue; (tilts[n] = tilts[n] || { x: 0, y: 0 })[f] = tround(v); }
  }
  for (const n of Object.keys(tilts)) if (!tiltNZ(tilts[n])) delete tilts[n];
  return { moves, z, tilts };
}
// record a file (what an editor shows now) into the draft; true when anything changed
function dDiff(d, idx, file, t) {
  let changed = false;
  const bm = baseMoves(idx), zov = idx.z_override || {};
  for (const n of new Set([...Object.keys(file.moves || {}), ...Object.keys(bm), ...Object.keys(d.mv)])) {
    const want = (file.moves || {})[n] || [0, 0], base = bm[n] || [0, 0];
    const val = (want[0] === base[0] && want[1] === base[1]) ? null : [want[0], want[1]];
    const cur = d.mv[n] ? d.mv[n].v : null;
    if (!eqMv(val, cur)) { d.mv[n] = { v: val, t }; changed = true; }
  }
  for (const n of new Set([...Object.keys(file.z || {}), ...Object.keys(zov), ...Object.keys(d.z)])) {
    const want = Math.abs((file.z || {})[n] || 0) < 0.005 ? 0 : zround(file.z[n]), base = Math.abs(zov[n] || 0) < 0.005 ? 0 : zround(zov[n]);
    const val = want === base ? null : want;
    const cur = d.z[n] ? d.z[n].v : null;
    if (!eqZ(val, cur)) { d.z[n] = { v: val, t }; changed = true; }
  }
  if (file.tilts) { // a file from an older caller has no tilts: leave the tilt entries alone
    const tov = idx.tilt_override || {};
    for (const [k, f] of [['tx', 'x'], ['ty', 'y']]) {
      d[k] = d[k] || {};
      for (const n of new Set([...Object.keys(file.tilts), ...Object.keys(tov), ...Object.keys(d[k])])) {
        const want = tround((file.tilts[n] || {})[f] || 0), base = tround((tov[n] || {})[f] || 0);
        const val = want === base ? null : want;
        const cur = d[k][n] ? d[k][n].v : null;
        if (!eqT(val, cur)) { d[k][n] = { v: val, t }; changed = true; }
      }
    }
  }
  return changed;
}
// edits in the draft that differ from the published world: {moved, height, tilted, total}
function dCount(d, idx) {
  const bm = baseMoves(idx), zov = idx.z_override || {};
  let moved = 0, height = 0;
  for (const n of Object.keys(d.mv)) { const v = d.mv[n].v, b = bm[n] || [0, 0]; if (v !== null && (v[0] !== b[0] || v[1] !== b[1])) moved++; }
  for (const n of Object.keys(d.z)) { const v = d.z[n].v; if (v !== null && Math.abs(zround(v) - zround(zov[n] || 0)) >= 0.005) height++; }
  const tov = idx.tilt_override || {}, tn = new Set();
  for (const [k, f] of [['tx', 'x'], ['ty', 'y']]) for (const n of Object.keys(d[k] || {})) { const v = d[k][n].v; if (v !== null && tround(v) !== tround((tov[n] || {})[f] || 0)) tn.add(n); }
  const tilted = tn.size;
  return { moved, height, tilted, total: moved + height + tilted };
}
// back to the published values: every drafted entry becomes "no edit"
function dReset(d, t) {
  let changed = false;
  for (const k of DKEYS) for (const n of Object.keys(d[k] || {})) if (d[k][n].v !== null) { d[k][n] = { v: null, t }; changed = true; }
  return changed;
}
// drop old "no edit" entries (a bounded store); never drops an edit
function dPrune(d, now, maxAgeMs) {
  for (const k of DKEYS) for (const n of Object.keys(d[k] || {})) if (d[k][n].v === null && now - d[k][n].t > (maxAgeMs || 30 * 86400000)) delete d[k][n];
}
// validate untrusted input (a stored or received draft); returns a clean draft or throws Error
function dSanitize(o) {
  if (!o || typeof o !== 'object' || Array.isArray(o) || o.v !== 1) throw new Error('not a draft');
  const out = dNew(typeof o.base === 'string' && /^[0-9a-f]{0,16}$/.test(o.base) ? o.base : '');
  for (const k of DKEYS) {
    let src = o[k];
    if ((k === 'tx' || k === 'ty') && src === undefined) src = {}; // drafts from before t524u
    if (!src || typeof src !== 'object' || Array.isArray(src)) throw new Error(k + ' missing');
    const names = Object.keys(src);
    if (names.length > DRAFT_MAX) throw new Error(k + ' too large');
    for (const n of names) {
      const e = src[n];
      if (!NAME_RE.test(n)) throw new Error('bad map name');
      if (!e || typeof e !== 'object' || !Number.isSafeInteger(e.t) || e.t < 0) throw new Error('bad stamp');
      let v = e.v;
      if (v !== null) {
        if (k === 'mv') {
          if (!Array.isArray(v) || v.length !== 2 || !v.every(c => Number.isInteger(c) && Math.abs(c) <= 100000)) throw new Error('bad move');
          v = [v[0], v[1]];
        } else if (k === 'z') {
          if (typeof v !== 'number' || !isFinite(v) || Math.abs(v) > 10000) throw new Error('bad height');
          v = zround(v);
        } else {
          if (typeof v !== 'number' || !isFinite(v) || Math.abs(v) > TILT_MAX) throw new Error('bad tilt');
          v = tround(v);
        }
      }
      out[k][n] = { v, t: e.t };
    }
  }
  return out;
}
// the draft as a combined file on a published index (the same text both editors export)
function dExportText(d, idx, when) { const f = dEffective(d, idx); return lxExport(f.moves, f.z, when, f.tilts); }
// edits an older build of the editors kept in localStorage as deltas on the published index
// (tile editor: [[map, dx, dy]], height editor: [[map, dz, dx, dy]]); the draft stores them absolute
function legacyToFile(tile, height, maps, idx) {
  const by = {};
  for (const m of maps) by[m.name] = { name: m.name, gen: m.gen, dx: 0, dy: 0, dz: 0 };
  const ms = Object.values(by);
  for (const [n, dx, dy] of tile || []) if (by[n]) { by[n].dx = dx | 0; by[n].dy = dy | 0; }
  for (const [n, dz, dx, dy] of height || []) if (by[n]) { if ((dx | 0) || (dy | 0)) { by[n].dx = dx | 0; by[n].dy = dy | 0; } if (!by[n].gen && typeof dz === 'number') by[n].dz = dz; }
  return mapsToFile(ms, idx);
}

// ---- browser layer ----
// o = { idx, data, maps (array, read at call time), apply(edits) sets dx/dy/dz on the maps and redraws,
//       mount (element for the "drafted edits" box), onRemote() (another tab or device changed things),
//       onLocalReset() (called before a reset, e.g. to push an undo step), server (false to skip the store) }
function seamSyncStart(o) {
  const idx = o.idx, data = o.data || 'data/', key = 'sv-draft-v1:' + data, baseKey = dBaseKey(idx);
  const S = { d: dNew(baseKey), srv: null, etag: null, state: data === 'data/' && o.server !== false && /^https?:$/.test(location.protocol) ? 'connecting' : 'off', lastSync: 0, applying: false, pushT: 0, pushing: false, again: false, resetFlag: false, retryMs: 5000 };
  const ls = { get(k) { try { return localStorage.getItem(k); } catch (e) { return null; } }, set(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* full or private mode */ } }, del(k) { try { localStorage.removeItem(k); } catch (e) { /* ignore */ } } };
  const raw = ls.get(key);
  if (raw) { try { S.d = dSanitize(JSON.parse(raw)); } catch (e) { ls.set(key + ':bad', raw); } }
  // edits an older build of the editors kept as deltas (per page) move into the shared draft once
  if (dCount(S.d, idx).total === 0) {
    const dir = location.pathname.replace(/[^/]*$/, ''), kt = 'sv-editor-' + dir + 'editor.html', kh = 'sv-height-' + dir + 'height.html';
    let tile = null, height = null;
    try { tile = JSON.parse(ls.get(kt) || 'null'); height = JSON.parse(ls.get(kh) || 'null'); } catch (e) { tile = height = null; }
    if ((tile && tile.length) || (height && height.length)) {
      ls.set('sv-legacy-backup:' + key, JSON.stringify({ tile, height }));
      if (dDiff(S.d, idx, legacyToFile(tile, height, o.maps, idx), dTick(S.d, Date.now()))) S.d.base = baseKey;
      ls.del(kt); ls.del(kh);
    }
  }
  const bc = typeof BroadcastChannel !== 'undefined' ? new BroadcastChannel(key) : null;
  const persist = () => ls.set(key, JSON.stringify(S.d));
  const say = () => { if (bc) bc.postMessage(S.d); };
  function applyDraft(remote) {
    S.applying = true;
    try { o.apply(fileToEdits(dEffective(S.d, idx), o.maps, idx)); if (remote && o.onRemote) o.onRemote(); } finally { S.applying = false; }
  }
  function absorb(raw2, src) { // merge a draft from another tab or the server
    let d2; try { d2 = dSanitize(raw2); } catch (e) { return; }
    if (src === 'server') S.srv = d2;
    const m = dMerge(S.d, d2), grew = !dEqual(m, S.d);
    if (grew) { S.d = m; persist(); applyDraft(true); ui(); }
    if (src === 'tab' && !dEqual(m, d2)) say();
    if (src === 'server' && S.state === 'ok' && !dEqual(S.d, S.srv)) schedulePush();
  }
  function changed() { // an editor changed something: record it
    if (S.applying) return;
    if (!dDiff(S.d, idx, mapsToFile(o.maps, idx), dTick(S.d, Date.now()))) return;
    S.d.base = baseKey; persist(); say(); schedulePush(); ui();
  }
  function reset(force) {
    const n = dCount(S.d, idx).total;
    if (n && !force && typeof confirm === 'function' && !confirm('Reset ' + n + ' drafted edit' + (n === 1 ? '' : 's') + ' to the published world? Undo works until you reload; the server keeps a backup.')) return false;
    if (o.onLocalReset) o.onLocalReset();
    if (dReset(S.d, dTick(S.d, Date.now()))) { S.d.base = baseKey; persist(); say(); S.resetFlag = true; schedulePush(); }
    applyDraft(false); ui(); return true;
  }
  // ---- server store (same origin, GET / PUT /api/seamless/draft) ----
  const API = '/api/seamless/draft';
  function schedulePush() { if (S.state === 'off' || S.state === 'none') return; clearTimeout(S.pushT); S.pushT = setTimeout(push, 700); }
  async function push() {
    if (S.pushing) { S.again = true; return; }
    S.pushing = true;
    try {
      const body = JSON.stringify({ draft: S.d, reset: S.resetFlag }); S.resetFlag = false;
      const r = await fetch(API, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body, cache: 'no-store' });
      if (!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json(); S.etag = '"' + j.rev + '"'; S.state = 'ok'; S.lastSync = Date.now(); S.retryMs = 5000;
      absorb(j.draft, 'server');
    } catch (e) { S.state = 'offline'; S.retryMs = Math.min(60000, S.retryMs * 2); S.again = false; S.pushT = setTimeout(push, S.retryMs); }
    S.pushing = false; ui();
    if (S.again) { S.again = false; schedulePush(); }
  }
  async function pull() {
    if (S.state === 'off' || S.state === 'none') return;
    try {
      const r = await fetch(API, { headers: S.etag ? { 'If-None-Match': S.etag } : {}, cache: 'no-store' });
      if (r.status === 404 || r.status === 405) { S.state = 'none'; ui(); return; }
      if (r.status === 304) { S.state = 'ok'; S.lastSync = Date.now(); ui(); return; }
      if (!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json(); S.etag = '"' + j.rev + '"'; S.state = 'ok'; S.lastSync = Date.now();
      absorb(j.draft, 'server');
    } catch (e) { S.state = 'offline'; }
    ui();
  }
  // ---- the box ----
  const title0 = document.title;
  function ui() {
    const c = dCount(S.d, idx);
    document.title = (c.total ? '(' + c.total + ') ' : '') + title0;
    if (!o.mount) return;
    const when = S.lastSync ? new Date(S.lastSync).toLocaleTimeString() : '';
    const srv = { off: 'this browser only (tabs sync live)', none: 'this browser only (no server store on this page)', connecting: 'connecting to the server store...', ok: 'server store, synced ' + when + ' (other devices follow within a few seconds)', offline: 'server store unreachable, will retry; this browser keeps the edits' }[S.state];
    const stale = c.total && S.d.base && S.d.base !== baseKey;
    o.mount.querySelector('.svds-badge').innerHTML = c.total
      ? '<b class="warn">' + c.total + ' drafted edit' + (c.total === 1 ? '' : 's') + '</b>: ' + c.moved + ' map' + (c.moved === 1 ? '' : 's') + ' moved, ' + c.height + ' height' + (c.height === 1 ? '' : 's') + ' changed, ' + c.tilted + ' tilted. Not published until exported and applied.' + (stale ? '<br><span class="warn">The published world changed after these edits were started; they sit on top of the new one. Reset if that is not what you want.</span>' : '')
      : '<span class="ok">No drafted edits</span>: showing the published world.';
    o.mount.querySelector('.svds-status').textContent = 'Sync: ' + srv;
  }
  if (o.mount) {
    o.mount.innerHTML = '<h2>Drafted edits</h2><div class="svds-badge"></div><div class="row"><button class="svds-reset" title="drop every drafted move and height in all open tabs and devices">Reset to published</button></div><div class="dim svds-status"></div>';
    o.mount.querySelector('.svds-reset').onclick = () => reset(false);
  }
  if (bc) bc.onmessage = e => absorb(e.data, 'tab');
  window.addEventListener('storage', e => { if (e.key === key && e.newValue) { try { absorb(JSON.parse(e.newValue), 'tab'); } catch (err) { /* ignore */ } } });
  if (S.state !== 'off') {
    setInterval(() => { if (!document.hidden) pull(); }, 5000);
    document.addEventListener('visibilitychange', () => { if (!document.hidden) pull(); });
  }
  applyDraft(false); ui();
  if (S.state !== 'off') pull();
  const ctl = {
    changed, reset, pull, push, ui, state: () => S.d, status: () => ({ state: S.state, lastSync: S.lastSync }), count: () => dCount(S.d, idx),
    effective: () => dEffective(S.d, idx), exportText: when => dExportText(S.d, idx, when),
    // an imported file replaces the editors' state (the editor applied it already): record it
    imported: () => changed(),
  };
  return ctl;
}
