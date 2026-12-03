'use strict';
// Projected (3D) view of the height editor (t509u): WebGL2, no libraries. It draws the real
// heightfields (the per-map .swm files the 2D view already streams) of the selected map and
// the maps that touch it, at their live offsets, so an edit moves the map and the seam lines
// and curtains recolour at once. The maths lives in proj-lib.js; this file needs height.html's
// globals (maps, sel, byName, zeff, box, inGroup, tex, swm, loadTex, stepClass, STEP_COLOR).
const P3 = (() => {
  const $ = id => document.getElementById(id);
  const cv = $('c3'), prof = $('prof'), labelHost = $('labels'), pcx = prof.getContext('2d');
  const FOV = 0.7;
  let gl = null, vis = false, pending = false, failed = '';
  const res = {};            // map name -> GL terrain resources
  const cam = { tx: 0, ty: 0, tz: 0, yaw: 0.55, pitch: 0.6, dist: 300 };
  let anchor = { x: 0, y: 0, z: 0 };
  const opt = { exag: 2, ortho: false, mode: 0, contour: true, cstep: 2, water: true, curtain: true, ring2: false, prof: true, pt: 0.5, span: 40 };
  let focus = null, wantFocus = false, fitKey = '', cts = [], progs = {}, dyn = null, lastSet = [];
  const lab = {};            // label divs
  let setNames = [];
  try { Object.assign(opt, JSON.parse(localStorage.getItem('sv-h3d') || '{}')); } catch (e) { /* defaults */ }
  const saveOpt = () => { try { localStorage.setItem('sv-h3d', JSON.stringify(opt)); } catch (e) { /* private mode */ } };

  const rgb = hex => [parseInt(hex.slice(1, 3), 16) / 255, parseInt(hex.slice(3, 5), 16) / 255, parseInt(hex.slice(5, 7), 16) / 255];
  const stepRGB = st => rgb(STEP_COLOR[stepClass(st)]);

  // ---- GL
  const TERRAIN_VS = `#version 300 es
in vec3 aPos; in vec2 aUV;
uniform mat4 uVP; uniform vec3 uOrg; uniform float uExag; uniform float uAnchor;
uniform vec2 uTilt; uniform vec2 uCen; uniform vec2 uWl;
out vec2 vUV; out float vZ; out vec3 vP;
void main(){ float td = dot(uTilt, aPos.xy - uCen); if (uWl.y > 0.5) td *= clamp((aPos.z - uWl.x) / (abs(td) + 1.0), 0.0, 1.0);
  float wz = aPos.z + td + uOrg.z; vec3 p = vec3(uOrg.xy + aPos.xy, (wz - uAnchor) * uExag);
  vUV = aUV; vZ = wz; vP = p; gl_Position = uVP * vec4(p, 1.0); }`;
  const TERRAIN_FS = `#version 300 es
precision highp float;
in vec2 vUV; in float vZ; in vec3 vP;
uniform sampler2D uTex; uniform float uUseTex; uniform int uMode; uniform vec2 uZr; uniform float uContour; uniform float uContourOn;
uniform vec3 uEye; uniform vec3 uTint; uniform float uTintA;
out vec4 o;
vec3 hsv(float h, float s, float v){ vec3 k = clamp(abs(mod(h*6.0 + vec3(0.0,4.0,2.0), 6.0) - 3.0) - 1.0, 0.0, 1.0); return v * mix(vec3(1.0), k, s); }
void main(){
  vec3 n = normalize(cross(dFdx(vP), dFdy(vP))); if (dot(n, uEye - vP) < 0.0) n = -n;
  float l = 0.5 + 0.5 * max(dot(n, normalize(vec3(-0.45, -0.55, 0.75))), 0.0);
  vec3 c;
  if (uMode == 0 && uUseTex > 0.5) c = texture(uTex, vUV).rgb;
  else if (uMode == 1 || uMode == 0) c = hsv((1.0 - clamp((vZ - uZr.x) / max(uZr.y - uZr.x, 0.5), 0.0, 1.0)) * 0.66, 0.65, 0.85);
  else c = vec3(0.62);
  c *= l;
  if (uContourOn > 0.5) { float zc = vZ / uContour; float fw = max(fwidth(zc), 1e-4); float ln = 1.0 - clamp(abs(fract(zc + 0.5) - 0.5) / fw, 0.0, 1.0);
    c = mix(c, vec3(0.04), ln * 0.55); }
  c = mix(c, uTint, uTintA);
  o = vec4(c, 1.0);
}`;
  const FLAT_VS = `#version 300 es
in vec3 aPos; in vec4 aCol;
uniform mat4 uVP; uniform float uExag; uniform float uAnchor; uniform float uBias;
out vec4 vC;
void main(){ vec3 p = vec3(aPos.xy, (aPos.z - uAnchor) * uExag); vC = aCol; gl_Position = uVP * vec4(p, 1.0); gl_Position.z -= uBias * gl_Position.w; }`;
  const FLAT_FS = `#version 300 es
precision highp float; in vec4 vC; out vec4 o; void main(){ o = vC; }`;

  function compile(type, src) {
    const s = gl.createShader(type); gl.shaderSource(s, src); gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s));
    return s;
  }
  function program(vs, fs, attrs, uniforms) {
    const p = gl.createProgram(); gl.attachShader(p, compile(gl.VERTEX_SHADER, vs)); gl.attachShader(p, compile(gl.FRAGMENT_SHADER, fs));
    attrs.forEach((a, i) => gl.bindAttribLocation(p, i, a));
    gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(p));
    const u = {}; for (const n of uniforms) u[n] = gl.getUniformLocation(p, n);
    return { p, u };
  }
  function init() {
    if (gl || failed) return !!gl;
    try {
      gl = cv.getContext('webgl2', { antialias: true, alpha: false });
      if (!gl) throw new Error('WebGL2 is not available in this browser');
      progs.t = program(TERRAIN_VS, TERRAIN_FS, ['aPos', 'aUV'], ['uVP', 'uOrg', 'uExag', 'uAnchor', 'uTilt', 'uCen', 'uWl', 'uTex', 'uUseTex', 'uMode', 'uZr', 'uContour', 'uContourOn', 'uEye', 'uTint', 'uTintA']);
      progs.f = program(FLAT_VS, FLAT_FS, ['aPos', 'aCol'], ['uVP', 'uExag', 'uAnchor', 'uBias']);
      dyn = { vaoL: gl.createVertexArray(), bufL: gl.createBuffer(), vaoT: gl.createVertexArray(), bufT: gl.createBuffer(), vaoW: gl.createVertexArray(), bufW: gl.createBuffer() };
      for (const [v, b] of [[dyn.vaoL, dyn.bufL], [dyn.vaoT, dyn.bufT], [dyn.vaoW, dyn.bufW]]) {
        gl.bindVertexArray(v); gl.bindBuffer(gl.ARRAY_BUFFER, b);
        gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 28, 0);
        gl.enableVertexAttribArray(1); gl.vertexAttribPointer(1, 4, gl.FLOAT, false, 28, 12);
      }
      gl.bindVertexArray(null);
    } catch (e) { failed = String(e.message || e); gl = null; $('v3msg').textContent = '3D view unavailable: ' + failed; }
    return !!gl;
  }

  function terrainRes(m) {
    let r = res[m.name];
    const g = swm[m.name];
    if (!g) return null;
    if (!r) {
      const n = g.w * g.h, v = new Float32Array(n * 5);
      for (let rr = 0; rr < g.h; rr++) for (let c = 0; c < g.w; c++) {
        const i = rr * g.w + c, lx = c * g.step, ly = rr * g.step;
        v[i * 5] = lx; v[i * 5 + 1] = ly; v[i * 5 + 2] = g.hts[i]; v[i * 5 + 3] = lx / m.w; v[i * 5 + 4] = 1 - ly / m.h;
      }
      const d = idx.drawn && idx.drawn[m.name];
      const ind = new Uint32Array(meshIndices(g, d));
      r = res[m.name] = { vao: gl.createVertexArray(), vb: gl.createBuffer(), ib: gl.createBuffer(), n: ind.length, tex: null, texSrc: null };
      gl.bindVertexArray(r.vao);
      gl.bindBuffer(gl.ARRAY_BUFFER, r.vb); gl.bufferData(gl.ARRAY_BUFFER, v, gl.STATIC_DRAW);
      gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 20, 0);
      gl.enableVertexAttribArray(1); gl.vertexAttribPointer(1, 2, gl.FLOAT, false, 20, 12);
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, r.ib); gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, ind, gl.STATIC_DRAW);
      gl.bindVertexArray(null);
    }
    if (tex[m.name] && r.texSrc !== tex[m.name]) {
      if (!r.tex) r.tex = gl.createTexture();
      gl.bindTexture(gl.TEXTURE_2D, r.tex);
      gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, tex[m.name]);
      gl.generateMipmap(gl.TEXTURE_2D);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      r.texSrc = tex[m.name];
    }
    return r;
  }

  // ---- what to draw
  // the selection and the maps whose drawn edges touch it (and, optionally, theirs)
  function renderSet() {
    const sm = [...sel];
    if (!sm.length) return [];
    const out = new Set(sm), g = maps;
    let front = sm;
    for (let ring = 0; ring < (opt.ring2 ? 2 : 1); ring++) {
      const next = [];
      for (const m of g) if (!out.has(m) && front.some(f => contactOf(box(f), box(m)))) { out.add(m); next.push(m); }
      front = next;
    }
    return [...out].slice(0, 26);
  }
  function side(m) { return { g: swm[m.name], m: { x: m.x, y: m.y }, b: box(m), z: zeff(m), tl: tiltOf(m) }; }
  function contactsOf(set) {
    const out = [];
    for (let i = 0; i < set.length; i++) for (let j = i + 1; j < set.length; j++) {
      const A = set[i], B = set[j], ct = contactOf(box(A), box(B));
      if (ct && swm[A.name] && swm[B.name]) out.push({ A, B, ct });
    }
    return out;
  }
  function sameFocus(c, f) { return f && ((c.A.name === f.a && c.B.name === f.b) || (c.A.name === f.b && c.B.name === f.a)); }
  function focused() {
    let c = focus && cts.find(x => sameFocus(x, focus));
    if (!c) {
      // the longest contact of the selection
      const mine = cts.filter(x => sel.has(x.A) || sel.has(x.B)).sort((a, b) => b.ct.lat - a.ct.lat);
      c = mine[0] || cts[0] || null;
    }
    return c;
  }

  // ---- camera presets
  function focusPoint(c) {
    const p = seamPoint(c.ct, (c.ct.lo + c.ct.hi) / 2);
    const SA = side(c.A), SB = side(c.B);
    const ha = sideHeight(SA, ...sidePoint(SA, p[0], p[1])).h, hb = sideHeight(SB, ...sidePoint(SB, p[0], p[1])).h;
    return [p[0], p[1], (ha + hb) / 2];
  }
  function viewSeam(c, preset) {
    if (!c) return;
    const p = focusPoint(c);
    cam.tx = p[0]; cam.ty = p[1]; cam.tz = p[2];
    cam.dist = preset === "side" ? clampv(c.ct.lat * 2.5, 300, 900) : clampv(c.ct.lat * 1.0, 60, 700);
    // looking along the seam line shows the two sides as a profile; yaw to either side of it
    const along = c.ct.axis === 'x' ? 0 : -Math.PI / 2;
    if (preset === 'side') { cam.yaw = along; cam.pitch = 0.1; opt.ortho = false; }
    else { cam.yaw = along + 0.55; cam.pitch = 0.45; }
    sync(); request();
  }
  function viewAll(kind) {
    const set = lastSet.length ? lastSet : renderSet();
    if (!set.length) return;
    const bs = set.map(box);
    const x0 = Math.min(...bs.map(b => b.x0)), x1 = Math.max(...bs.map(b => b.x1 + 1)), y0 = Math.min(...bs.map(b => b.y0)), y1 = Math.max(...bs.map(b => b.y1 + 1));
    const zs = set.map(zeff);
    cam.tx = (x0 + x1) / 2; cam.ty = (y0 + y1) / 2; cam.tz = zs.reduce((a, b) => a + b, 0) / zs.length;
    anchor = { x: cam.tx, y: cam.ty, z: cam.tz };
    cam.dist = Math.max(80, Math.max(x1 - x0, y1 - y0) * 1.6);
    if (kind === 'top') { cam.yaw = 0; cam.pitch = 1.5; opt.ortho = true; }
    else if (kind === 'iso') { cam.yaw = Math.PI / 4; cam.pitch = 0.6155; opt.ortho = true; }
    else { cam.yaw = 0.55; cam.pitch = 0.6; opt.ortho = false; }
    sync(); saveOpt(); request();
  }

  // ---- frame
  function resize() {
    const dpr = window.devicePixelRatio || 1, w = Math.max(1, Math.round(cv.clientWidth * dpr)), h = Math.max(1, Math.round(cv.clientHeight * dpr));
    if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h; }
    return [w, h];
  }
  function push(arr, p, c) { arr.push(p[0], p[1], p[2], c[0], c[1], c[2], c[3]); }
  function upload(vao, buf, arr) {
    gl.bindVertexArray(vao); gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(arr), gl.DYNAMIC_DRAW); return arr.length / 7;
  }

  function frame() {
    pending = false;
    if (!vis || !idx) return;
    if (!init()) return;
    const [W, H] = resize();
    const set = renderSet(); lastSet = set;
    setNames = set.map(m => m.name);
    $('v3msg').textContent = '';
    for (const m of set) if (!swm[m.name]) loadTex(m);
    const ready = set.filter(m => swm[m.name]);
    cts = contactsOf(ready);
    const key = [...sel].map(m => m.name).join(',');
    if (key !== fitKey) { fitKey = key; if (set.length) { if (!wantFocus) focus = null; viewAll(); return; } }
    if (wantFocus && ready.length === set.length) { wantFocus = false; const fcw = focused(); if (fcw) { viewSeam(fcw); return; } }
    syncSeams();
    gl.viewport(0, 0, W, H);
    gl.clearColor(0.082, 0.09, 0.102, 1); gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
    if (!set.length) { $('v3msg').textContent = 'Select a map (in the plan view or the find box) to see it and its neighbours in 3D.'; clearOverlay(); return; }
    const exag = opt.exag;
    const c2 = { tx: cam.tx - anchor.x, ty: cam.ty - anchor.y, tz: (cam.tz - anchor.z) * exag, yaw: cam.yaw, pitch: cam.pitch, dist: cam.dist };
    const M = camMatrices(c2, W / H, opt.ortho, FOV);
    gl.enable(gl.DEPTH_TEST); gl.depthFunc(gl.LEQUAL); gl.disable(gl.CULL_FACE);
    // terrain
    const zs = ready.map(zeff), zr = [Math.min(...zs) - 4, Math.max(...zs) + 12];
    const T = progs.t; gl.useProgram(T.p);
    gl.uniformMatrix4fv(T.u.uVP, false, M.vp); gl.uniform1f(T.u.uExag, exag); gl.uniform1f(T.u.uAnchor, anchor.z);
    gl.uniform1i(T.u.uMode, opt.mode); gl.uniform2f(T.u.uZr, zr[0], zr[1]);
    gl.uniform1f(T.u.uContour, opt.cstep); gl.uniform1f(T.u.uContourOn, opt.contour ? 1 : 0);
    gl.uniform3f(T.u.uEye, M.eye[0], M.eye[1], M.eye[2]); gl.uniform1i(T.u.uTex, 0);
    for (const m of ready) {
      const r = terrainRes(m); if (!r) continue;
      gl.uniform3f(T.u.uOrg, m.x - anchor.x, m.y - anchor.y, zeff(m));
      { const tl = tiltOf(m); gl.uniform2f(T.u.uTilt, tl ? tl.ax : 0, tl ? tl.ay : 0); gl.uniform2f(T.u.uCen, tl ? tl.cx : 0, tl ? tl.cy : 0); gl.uniform2f(T.u.uWl, tl && tl.wl !== null ? tl.wl : 0, tl && tl.wl !== null ? 1 : 0); }
      gl.uniform1f(T.u.uUseTex, r.tex ? 1 : 0);
      const s = sel.has(m), e = edited(m);
      const tint = s ? [1, 0.82, 0.25] : e ? [1, 0.6, 0.95] : [0, 0, 0];
      gl.uniform3f(T.u.uTint, tint[0], tint[1], tint[2]); gl.uniform1f(T.u.uTintA, s ? 0.14 : e ? 0.12 : 0);
      if (r.tex) { gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, r.tex); }
      gl.bindVertexArray(r.vao); gl.drawElements(gl.TRIANGLES, r.n, gl.UNSIGNED_INT, 0);
    }
    // flat geometry in scene space (xy relative to the anchor)
    const F = progs.f; gl.useProgram(F.p);
    gl.uniformMatrix4fv(F.u.uVP, false, M.vp); gl.uniform1f(F.u.uExag, exag); gl.uniform1f(F.u.uAnchor, anchor.z);
    const rel = (x, y, z) => [x - anchor.x, y - anchor.y, z];
    gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false);
    // water planes: one plane per map at its water level, over the drawn box
    if (opt.water) {
      const w = [];
      for (const m of ready) {
        const wl = waterW(m); if (wl === null) continue;
        const b = box(m), col = [0.1, 0.42, 0.85, 0.42];
        const q = [rel(b.x0, b.y0, wl), rel(b.x1 + 1, b.y0, wl), rel(b.x1 + 1, b.y1 + 1, wl), rel(b.x0, b.y1 + 1, wl)];
        for (const i of [0, 1, 2, 0, 2, 3]) push(w, q[i], col);
      }
      if (w.length) { const n = upload(dyn.vaoW, dyn.bufW, w); gl.uniform1f(F.u.uBias, 0); gl.drawArrays(gl.TRIANGLES, 0, n); }
    }
    // seam curtains and lines
    const tri = [], lin = [];
    const fc = focused();
    let info = null;
    for (const c of cts) {
      const SA = side(c.A), SB = side(c.B), samp = edgeSamples(c.ct, SA, SB, 2);
      const isFocus = fc === c, mine = sel.has(c.A) || sel.has(c.B);
      for (let i = 0; i < samp.length; i++) {
        const s = samp[i], both = s.wa && s.wb;
        const col = stepRGB(s.step); // dimmer where an edge cell is not walkable
        const dim = both ? 1 : 0.5;
        const a = rel(s.pa[0], s.pa[1], s.ha), b = rel(s.pb[0], s.pb[1], s.hb);
        const lc = [col[0], col[1], col[2], (mine ? 1 : 0.6) * dim];
        if (i) {
          const q = samp[i - 1], qa = rel(q.pa[0], q.pa[1], q.ha), qb = rel(q.pb[0], q.pb[1], q.hb);
          const qc = stepRGB(q.step), qd = q.wa && q.wb ? 1 : 0.5;
          push(lin, qa, [qc[0], qc[1], qc[2], (mine ? 1 : 0.6) * qd]); push(lin, a, lc);
          push(lin, qb, [qc[0], qc[1], qc[2], (mine ? 1 : 0.6) * qd]); push(lin, b, lc);
          if (opt.curtain && (mine || isFocus)) {
            const al = (isFocus ? 0.8 : 0.45) * Math.max(dim, qd), c1 = [qc[0], qc[1], qc[2], al], c2c = [col[0], col[1], col[2], al];
            push(tri, qa, c1); push(tri, qb, c1); push(tri, b, c2c); push(tri, qa, c1); push(tri, b, c2c); push(tri, a, c2c);
          }
        }
      }
      if (isFocus) {
        const st = samp.filter(s => s.wa && s.wb).map(s => s.step);
        info = { c, med: median(st), worst: st.reduce((a, b) => Math.abs(b) > Math.abs(a) ? b : a, 0), n: st.length };
      }
    }
    // outlines of the drawn boxes (selected yellow, edited pink)
    for (const m of ready) {
      const b = box(m), g = swm[m.name], S = side(m), col = sel.has(m) ? [1, 0.82, 0.25, 1] : edited(m) ? [1, 0.6, 0.95, 1] : [1, 1, 1, 0.22];
      const pts = [];
      for (let x = b.x0; x <= b.x1 + 1; x += 4) pts.push([Math.min(x, b.x1 + 1), b.y0]);
      for (let y = b.y0; y <= b.y1 + 1; y += 4) pts.push([b.x1 + 1, Math.min(y, b.y1 + 1)]);
      for (let x = b.x1 + 1; x >= b.x0; x -= 4) pts.push([Math.max(x, b.x0), b.y1 + 1]);
      for (let y = b.y1 + 1; y >= b.y0; y -= 4) pts.push([b.x0, Math.max(y, b.y0)]);
      pts.push(pts[0]);
      for (let i = 1; i < pts.length; i++) for (const p of [pts[i - 1], pts[i]]) push(lin, rel(p[0], p[1], sideHeight(S, p[0], p[1]).h + 0.05), col);
    }
    // the section line the profile is cut along
    if (fc && opt.prof) {
      const ct = fc.ct, t = ct.lo + (ct.hi - ct.lo) * opt.pt, SA = side(fc.A), SB = side(fc.B), lowS = ct.lowIsA ? SA : SB, highS = ct.lowIsA ? SB : SA;
      const col = [1, 1, 1, 1], at = (S, q) => { const p = ct.axis === 'x' ? [q, t] : [t, q], pp = sidePoint(S, p[0], p[1]); return rel(pp[0], pp[1], sideHeight(S, pp[0], pp[1]).h + 0.1); };
      for (let d = -opt.span; d < opt.span; d += 2) {
        for (const S of [lowS, highS]) {
          const r = ct.axis === 'x' ? [S.b.x0, S.b.x1 + 1] : [S.b.y0, S.b.y1 + 1];
          const q0 = ct.pos + d, q1 = ct.pos + d + 2;
          if (q0 < r[0] || q1 > r[1]) continue;
          push(lin, at(S, q0), col); push(lin, at(S, q1), col);
        }
      }
    }
    gl.uniform1f(F.u.uBias, 0);
    if (tri.length) { const n = upload(dyn.vaoT, dyn.bufT, tri); gl.drawArrays(gl.TRIANGLES, 0, n); }
    gl.depthMask(true);
    if (lin.length) { gl.uniform1f(F.u.uBias, 0.0006); const n = upload(dyn.vaoL, dyn.bufL, lin); gl.drawArrays(gl.LINES, 0, n); }
    gl.bindVertexArray(null); gl.disable(gl.BLEND);
    overlay(ready, M, W, H);
    profile(fc, info);
  }

  // ---- 2D overlays: map labels, seam caption, elevation profile
  function clearOverlay() { for (const d of Object.values(lab)) d.style.display = 'none'; pcx.clearRect(0, 0, prof.width, prof.height); prof.style.display = 'none'; $('v3info').textContent = ''; }
  function overlay(ready, M, W, H) {
    const used = new Set();
    for (const m of ready) {
      const b = box(m), S = side(m), cxm = (b.x0 + b.x1 + 1) / 2, cym = (b.y0 + b.y1 + 1) / 2;
      const z = sideHeight(S, cxm, cym).h;
      const p = project(M.vp, [cxm - anchor.x, cym - anchor.y, (z - anchor.z) * opt.exag]);
      let d = lab[m.name];
      if (!d) { d = lab[m.name] = document.createElement('div'); d.className = 'lab'; labelHost.appendChild(d); }
      used.add(m.name);
      if (p.w <= 0 || Math.abs(p.x) > 1.2 || Math.abs(p.y) > 1.2) { d.style.display = 'none'; continue; }
      d.style.display = 'block';
      d.style.left = ((p.x * 0.5 + 0.5) * cv.clientWidth) + 'px'; d.style.top = ((0.5 - p.y * 0.5) * cv.clientHeight) + 'px';
      d.className = 'lab' + (sel.has(m) ? ' sel' : m.gen ? ' gen' : '');
      d.textContent = `${m.name}  z ${zfmt(zeff(m))}${editTag(m)}`;
    }
    for (const n of Object.keys(lab)) if (!used.has(n)) lab[n].style.display = 'none';
  }
  const niceTicks = (lo, hi) => { const span = hi - lo, raw = span / 5, mag = Math.pow(10, Math.floor(Math.log10(raw || 1))), f = raw / mag, st = (f < 1.5 ? 1 : f < 3 ? 2 : f < 7 ? 5 : 10) * mag; const t = []; for (let v = Math.ceil(lo / st) * st; v <= hi; v += st) t.push(v); return t; };
  function profile(fc, info) {
    if (!fc || !opt.prof) { prof.style.display = 'none'; $('v3info').textContent = info ? '' : ''; if (!fc) $('v3info').textContent = 'No seam touches the selected map in this view.'; return; }
    const ct = fc.ct, t = ct.lo + (ct.hi - ct.lo) * opt.pt, SA = side(fc.A), SB = side(fc.B);
    const pr = profileAt(ct, SA, SB, t, opt.span, 80);
    const low = ct.lowIsA ? fc.A : fc.B, high = ct.lowIsA ? fc.B : fc.A;
    const e = edgeSamples(ct, SA, SB, 2), here = e.reduce((b, s) => Math.abs(s.t - t) < Math.abs(b.t - t) ? s : b, e[0]);
    const st = here.step, stAB = st;
    const dpr = window.devicePixelRatio || 1, cw = prof.clientWidth, ch = prof.clientHeight;
    prof.style.display = 'block';
    if (prof.width !== Math.round(cw * dpr) || prof.height !== Math.round(ch * dpr)) { prof.width = Math.round(cw * dpr); prof.height = Math.round(ch * dpr); }
    pcx.setTransform(dpr, 0, 0, dpr, 0, 0);
    pcx.fillStyle = 'rgba(21,23,26,0.92)'; pcx.fillRect(0, 0, cw, ch);
    const vals = [...pr.low, ...pr.high].filter(v => v !== null);
    const waters = [low, high].map(waterW).filter(v => v !== null);
    let lo = Math.min(...vals, ...waters), hi = Math.max(...vals, ...waters);
    if (!Number.isFinite(lo)) { lo = 0; hi = 1; }
    const pad = Math.max(1, (hi - lo) * 0.08); lo -= pad; hi += pad;
    const L = 38, R = 8, T = 18, B = 16, pw = cw - L - R, ph = ch - T - B;
    const X = d => L + (d + opt.span) / (2 * opt.span) * pw, Y = v => T + (1 - (v - lo) / (hi - lo)) * ph;
    pcx.font = '11px system-ui'; pcx.strokeStyle = '#2b3036'; pcx.fillStyle = '#888'; pcx.lineWidth = 1;
    for (const v of niceTicks(lo, hi)) { pcx.beginPath(); pcx.moveTo(L, Y(v)); pcx.lineTo(cw - R, Y(v)); pcx.stroke(); pcx.fillText(zfmt(v), 3, Y(v) + 4); }
    pcx.strokeStyle = STEP_COLOR[stepClass(st)]; pcx.lineWidth = 2; pcx.beginPath(); pcx.moveTo(X(0), T); pcx.lineTo(X(0), T + ph); pcx.stroke();
    const line = (vals2, color, w) => { pcx.strokeStyle = color; pcx.lineWidth = w; pcx.beginPath(); let pen = false; vals2.forEach((v, i) => { if (v === null) { pen = false; return; } const x = X(pr.d[i]), y = Y(v); pen ? pcx.lineTo(x, y) : pcx.moveTo(x, y); pen = true; }); pcx.stroke(); };
    line(pr.low, '#5cc8ff', 2); line(pr.high, '#ffb347', 2);
    pcx.setLineDash([5, 4]);
    const wl = waterW(low), wh = waterW(high);
    if (wl !== null) { pcx.strokeStyle = '#3d86ff'; pcx.lineWidth = 1.5; pcx.beginPath(); pcx.moveTo(L, Y(wl)); pcx.lineTo(X(0), Y(wl)); pcx.stroke(); }
    if (wh !== null) { pcx.strokeStyle = '#7fb0ff'; pcx.lineWidth = 1.5; pcx.beginPath(); pcx.moveTo(X(0), Y(wh)); pcx.lineTo(cw - R, Y(wh)); pcx.stroke(); }
    pcx.setLineDash([]);
    pcx.fillStyle = '#5cc8ff'; pcx.fillText(`${low.name} z ${zfmt(zeff(low))}`, L + 4, 12);
    pcx.fillStyle = '#ffb347'; pcx.textAlign = 'right'; pcx.fillText(`${high.name} z ${zfmt(zeff(high))}`, cw - R - 2, 12); pcx.textAlign = 'left';
    pcx.fillStyle = '#888'; pcx.fillText(`${-opt.span}`, L, ch - 3); pcx.textAlign = 'right'; pcx.fillText(`+${opt.span} cells`, cw - R, ch - 3); pcx.textAlign = 'left';
    $('v3info').innerHTML = `<b>${fc.A.name}</b> &rarr; <b>${fc.B.name}</b> at ${Math.round(opt.pt * 100)}% along the seam: step <b class="${stepClass(stAB)}">${stAB > 0 ? '+' : ''}${zfmt(stAB)}</b>; whole seam median <b class="${stepClass(info ? info.med : 0)}">${info ? (info.med > 0 ? '+' : '') + zfmt(info.med) : '-'}</b>, worst <b class="${stepClass(info ? info.worst : 0)}">${info ? (info.worst > 0 ? '+' : '') + zfmt(info.worst) : '-'}</b> (edge cells, both walkable)`;
  }

  // ---- UI wiring
  function sync() {
    $('v3exag').value = opt.exag; $('v3exagv').textContent = opt.exag + 'x';
    $('v3mode').value = opt.mode; $('v3ortho').checked = opt.ortho; $('v3cont').checked = opt.contour; $('v3cstep').value = opt.cstep;
    $('v3water').checked = opt.water; $('v3curt').checked = opt.curtain; $('v3ring').checked = opt.ring2; $('v3prof').checked = opt.prof;
    $('v3pt').value = opt.pt; $('v3span').value = opt.span;
  }
  function syncSeams() {
    const mine = cts.filter(x => sel.has(x.A) || sel.has(x.B));
    const fc = focused();
    const s = $('v3seam');
    const html = mine.map((c, i) => {
      const e = edgeSamples(c.ct, side(c.A), side(c.B), 4).filter(q => q.wa && q.wb).map(q => q.step), md = median(e);
      return `<option value="${i}" ${c === fc ? 'selected' : ''}>${c.A.name} → ${c.B.name} (${md > 0 ? '+' : ''}${zfmt(md)})</option>`;
    }).join('');
    if (s.dataset.k !== html) { s.innerHTML = html || '<option>no seams</option>'; s.dataset.k = html; }
  }
  function request() { if (!vis || pending) return; pending = true; requestAnimationFrame(frame); }
  function setVisible(v) { vis = v; if (v) request(); }

  const on = (id, ev, fn) => $(id).addEventListener(ev, fn);
  on('v3exag', 'input', e => { opt.exag = +e.target.value; $('v3exagv').textContent = opt.exag + 'x'; saveOpt(); request(); });
  on('v3mode', 'change', e => { opt.mode = +e.target.value; saveOpt(); request(); });
  on('v3ortho', 'change', e => { opt.ortho = e.target.checked; saveOpt(); request(); });
  on('v3cont', 'change', e => { opt.contour = e.target.checked; saveOpt(); request(); });
  on('v3cstep', 'change', e => { opt.cstep = +e.target.value; saveOpt(); request(); });
  on('v3water', 'change', e => { opt.water = e.target.checked; saveOpt(); request(); });
  on('v3curt', 'change', e => { opt.curtain = e.target.checked; saveOpt(); request(); });
  on('v3ring', 'change', e => { opt.ring2 = e.target.checked; saveOpt(); request(); });
  on('v3prof', 'change', e => { opt.prof = e.target.checked; saveOpt(); request(); });
  on('v3pt', 'input', e => { opt.pt = +e.target.value; saveOpt(); request(); });
  on('v3span', 'change', e => { opt.span = +e.target.value; saveOpt(); request(); });
  on('v3seam', 'change', e => { const mine = cts.filter(x => sel.has(x.A) || sel.has(x.B)), c = mine[+e.target.value]; if (c) { focus = { a: c.A.name, b: c.B.name }; viewSeam(c); } });
  on('v3oblique', 'click', () => viewAll('oblique'));
  on('v3iso', 'click', () => viewAll('iso'));
  on('v3top', 'click', () => viewAll('top'));
  on('v3side', 'click', () => viewSeam(focused(), 'side'));
  on('v3focus', 'click', () => viewSeam(focused()));

  // orbit / pan / zoom / alt-drag to edit
  let drag = null;
  cv.addEventListener('contextmenu', e => e.preventDefault());
  cv.addEventListener('pointerdown', e => {
    cv.setPointerCapture(e.pointerId);
    const pan = e.button === 1 || e.button === 2 || e.shiftKey;
    drag = { x: e.clientX, y: e.clientY, pan, edit: e.altKey && e.button === 0 && sel.size > 0, py: e.clientY, done: 0, recorded: false };
    cv.style.cursor = drag.edit ? 'ns-resize' : pan ? 'grabbing' : 'move';
  });
  cv.addEventListener('pointermove', e => {
    if (!drag) return;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y; drag.x = e.clientX; drag.y = e.clientY;
    if (drag.edit) {
      const s = +$('step').value * (e.shiftKey ? 10 : 1), n = Math.round((drag.py - e.clientY) / 8);
      if (n !== drag.done) { if (!drag.recorded) { pushUndo(); drag.recorded = true; } for (const m of sel) m.dz = zround(m.dz + (n - drag.done) * s); drag.done = n; draw(); }
    } else if (drag.pan) { panTarget(cam, dx, dy, 2 * cam.dist * Math.tan(FOV / 2) / Math.max(1, cv.clientHeight)); request(); }
    else { cam.yaw -= dx * 0.006; cam.pitch = clampv(cam.pitch + dy * 0.006, 0.02, 1.55); request(); }
  });
  const end = () => { if (drag && drag.edit && drag.recorded) save(); drag = null; cv.style.cursor = 'move'; };
  cv.addEventListener('pointerup', end); cv.addEventListener('pointercancel', end);
  cv.addEventListener('wheel', e => { e.preventDefault(); cam.dist = clampv(cam.dist * Math.exp(e.deltaY * 0.0012), 5, 6000); request(); }, { passive: false });
  cv.addEventListener('dblclick', () => viewSeam(focused()));
  new ResizeObserver(() => request()).observe(cv);

  sync();
  function focusSeam(a, b) { focus = { a, b }; wantFocus = true; request(); }
  return { setVisible, request, cam, opt, viewAll, viewSeam, focused, focusSeam, set: () => setNames, frame, ready: () => !!gl, err: () => failed };
})();
