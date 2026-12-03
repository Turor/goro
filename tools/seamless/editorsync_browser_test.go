package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The draft store module (stdlib python, called by design-doc's app.py) has its own unit tests.
func TestDraftServerPython(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	cmd := exec.Command(py, "-W", "error", "test_seamless_draft.py")
	cmd.Dir = "draftserver"
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("draft store tests: %v\n%s", err, out)
	}
}

// The browser layer of sync.js (localStorage, BroadcastChannel, the server store) driven in node:
// simulated devices with several tabs each, the real store module behind a real http server.
func TestSyncBrowserLayerTabsAndDevices(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	store := t.TempDir()
	srv := exec.Command(py, "dev_server.py", store, ".", "0")
	srv.Dir = "draftserver"
	srv.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	stdout, err := srv.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srv.Process.Kill(); _ = srv.Wait() }()
	line := make(chan string, 1)
	go func() { s, _ := bufio.NewReader(stdout).ReadString('\n'); line <- s }()
	var port string
	select {
	case s := <-line:
		port = strings.TrimSpace(strings.TrimPrefix(s, "PORT"))
	case <-time.After(10 * time.Second):
		t.Fatal("draft dev server did not start")
	}
	syncJS, err := filepath.Abs(filepath.Join("viewer", "editor", "sync.js"))
	if err != nil {
		t.Fatal(err)
	}
	prog := `
const vm = require('vm'), fs = require('fs');
const [syncPath, port, world, storeDir] = process.argv.slice(1);
const syncSrc = fs.readFileSync(syncPath, 'utf8');
const sleep = ms => new Promise(r => setTimeout(r, ms));
const devices = {};
function device(id) {
  if (devices[id]) return devices[id];
  const mem = new Map(), tabs = [];
  return devices[id] = { id, mem, tabs };
}
function tab(devId, opts = {}) {
  const dev = device(devId), net = { up: true };
  const handlers = {};
  const ls = {
    getItem: k => dev.mem.has(k) ? dev.mem.get(k) : null,
    removeItem: k => { dev.mem.delete(k); },
    setItem: (k, v) => { dev.mem.set(k, String(v)); for (const o of dev.tabs) if (o.net !== net) (o.handlers.storage || []).forEach(h => h({ key: k, newValue: String(v) })); },
  };
  const mount = { _q: {}, innerHTML: '', querySelector(s) { return this._q[s] = this._q[s] || { innerHTML: '', textContent: '', onclick: null }; } };
  const BC = class extends BroadcastChannel { constructor(n) { super(devId + ':' + n); } };
  const sbx = {
    window: { addEventListener: (e, h) => (handlers[e] = handlers[e] || []).push(h) },
    document: { title: 'Seamless', hidden: false, addEventListener() {} },
    location: { protocol: 'http:', pathname: '/static/seamless-viewer/height.html' },
    localStorage: ls, BroadcastChannel: BC, confirm: () => true,
    fetch: (p, o) => net.up ? fetch('http://127.0.0.1:' + port + p, o) : Promise.reject(new Error('offline')),
    setTimeout, clearTimeout, setInterval: () => 0, console,
  };
  const ctx = vm.createContext(sbx);
  vm.runInContext(syncSrc, ctx); vm.runInContext(world, ctx);
  const run = c => vm.runInContext(c, ctx);
  const T = { run, net, handlers, mount, ls, dev };
  dev.tabs.push(T);
  T.start = () => run('var maps = mkMaps(); var removed = 0; var ctl = seamSyncStart({ idx, data: "data/", maps, apply(e) { show(maps, e); }, mount: __mount__, onRemote() { removed++; }, server: ' + (opts.server === false ? 'false' : 'true') + ' });');
  sbx.__mount__ = mount;
  T.start();
  return T;
}
const R = {};
const ok = (name, v) => { R[name] = !!v; };
const val = (T, e) => T.run(e);
(async () => {
  // two tabs on the laptop, one phone
  const a = tab('laptop'), b = tab('laptop'), p = tab('phone');
  await sleep(300);
  ok('starts clean', val(a, 'ctl.count().total') === 0 && /No drafted edits/.test(a.mount._q['.svds-badge'].innerHTML));
  ok('server store found', val(a, 'ctl.status().state') === 'ok');
  // 1. a move in tab a shows up in tab b without any export
  a.run("by(maps, 'um_fild03').dx = 4; by(maps, 'um_fild03').dy = -1; ctl.changed();");
  await sleep(200);
  ok('tab b sees the move live', val(b, "by(maps, 'um_fild03').dx") === 4 && val(b, "by(maps, 'um_fild03').dy") === -1);
  ok('tab b told its editor (undo cleared)', val(b, 'removed') >= 1);
  ok('badge counts it', /1 drafted edit/.test(a.mount._q['.svds-badge'].innerHTML) && /1 drafted edit/.test(b.mount._q['.svds-badge'].innerHTML));
  ok('persisted in the browser', JSON.parse(device('laptop').mem.get('sv-draft-v1:data/')).mv.um_fild03.v.join() === '105,205');
  // 2. it reaches the phone through the server (push is debounced, the phone polls)
  await sleep(1200);
  await p.run('ctl.pull()');
  ok('phone sees the move via the server', val(p, "by(maps, 'um_fild03').dx") === 4);
  ok('phone stored it locally too', !!device('phone').mem.get('sv-draft-v1:data/'));
  // 3. the phone raises a map; the laptop gets it, keeps its own move
  p.run("by(maps, 'cmd_fild01').dz = 2; ctl.changed();");
  await sleep(1300);
  await a.run('ctl.pull()');
  await sleep(100);
  ok('laptop sees the height', val(a, "by(maps, 'cmd_fild01').dz") === 2 && val(b, "by(maps, 'cmd_fild01').dz") === 2);
  ok('laptop kept its move', val(a, "by(maps, 'um_fild03').dx") === 4);
  // 4. both export the same file
  ok('same file everywhere', val(a, 'ctl.exportText("t")') === val(p, 'ctl.exportText("t")') && val(a, 'lxExport(mapsToFile(maps, idx).moves, mapsToFile(maps, idx).z, "t")') === val(p, 'ctl.exportText("t")'));
  // 5. a tab opened later (reload) shows the edits from the browser store, even with no server
  const c = tab('laptop', { server: false });
  ok('reload keeps edits', val(c, "by(maps, 'um_fild03').dx") === 4 && val(c, "by(maps, 'cmd_fild01').dz") === 2);
  // 6. a new device gets them from the server alone
  const q = tab('tablet'); await sleep(400);
  ok('new device pulls the draft', val(q, "by(maps, 'um_fild03').dx") === 4 && val(q, "by(maps, 'cmd_fild01').dz") === 2);
  // 7. offline edits are kept and merged later
  q.net.up = false;
  q.run("by(maps, 'ra_fild01').dx = 3; ctl.changed();");
  await sleep(1000); await q.run('ctl.pull()');
  ok('offline is reported', val(q, 'ctl.status().state') === 'offline' && /unreachable/.test(q.mount._q['.svds-status'].textContent));
  ok('offline edit kept locally', val(q, "by(maps, 'ra_fild01').dx") === 3 && val(q, 'ctl.count().total') === 3);
  q.net.up = true;
  await q.run('ctl.push()'); await sleep(300);
  await a.run('ctl.pull()'); await sleep(100);
  ok('offline edit reaches the others once online', val(a, "by(maps, 'ra_fild01').dx") === 3);
  // 8. reset to published empties every tab and device, and the server keeps a backup
  b.run('ctl.reset(false)');
  await sleep(200);
  ok('reset clears the other tab', val(a, 'ctl.count().total') === 0 && val(a, "by(maps, 'um_fild03').dx") === 0 && val(a, "by(maps, 'cmd_fild01').dz") === 0);
  ok('reset badge', /No drafted edits/.test(a.mount._q['.svds-badge'].innerHTML));
  await sleep(1300);
  await p.run('ctl.pull()'); await q.run('ctl.pull()'); await sleep(100);
  ok('reset reaches other devices', val(p, 'ctl.count().total') === 0 && val(q, 'ctl.count().total') === 0 && val(p, "by(maps, 'um_fild03').dx") === 0);
  const bk = fs.readdirSync(storeDir + '/backups').filter(f => f.startsWith('draft-'));
  ok('server kept a backup of the state before the reset', bk.length >= 1 && bk.some(f => /um_fild03/.test(fs.readFileSync(storeDir + '/backups/' + f, 'utf8'))));
  // 9. an edit made after the reset is not lost
  p.run("by(maps, 'um_fild03').dx = 1; ctl.changed();"); await sleep(1300); await a.run('ctl.pull()'); await sleep(100);
  ok('edits after a reset sync again', val(a, "by(maps, 'um_fild03').dx") === 1);
  // 10. edits an older editor build kept as deltas are picked up once
  device('old').mem.set('sv-height-/static/seamless-viewer/height.html', JSON.stringify([['um_fild03', 0, 3, -2], ['cmd_fild01', 1.25, 0, 0]]));
  device('old').mem.set('sv-editor-/static/seamless-viewer/editor.html', JSON.stringify([['ra_fild01', 0, 6]]));
  const o = tab('old', { server: false });
  ok('legacy edits migrate', val(o, "by(maps, 'um_fild03').dx") === 3 && val(o, "by(maps, 'um_fild03').dy") === -2 && val(o, "by(maps, 'cmd_fild01').dz") === 1.25 && val(o, "by(maps, 'ra_fild01').dy") === 6);
  ok('legacy keys retired', !device('old').mem.has('sv-height-/static/seamless-viewer/height.html') && !device('old').mem.has('sv-editor-/static/seamless-viewer/editor.html') && device('old').mem.has('sv-legacy-backup:sv-draft-v1:data/'));
  console.log(JSON.stringify(R)); process.exit(0);
})().catch(e => { console.log('ERR ' + e.stack); process.exit(1); });
`
	cmd := exec.Command(node, "-e", prog, syncJS, port, syncWorld, store)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	s := string(out)
	i := strings.LastIndex(s, "{")
	var res map[string]bool
	if err := json.Unmarshal([]byte(s[i:]), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(res) < 20 {
		t.Fatalf("only %d checks ran:\n%s", len(res), out)
	}
	for k, v := range res {
		if !v {
			t.Errorf("check failed: %s", k)
		}
	}
	if _, err := os.Stat(filepath.Join(store, "draft.json")); err != nil {
		t.Errorf("no draft.json in the store: %v", err)
	}
}

// draft_to_yaml.js turns a stored draft into the same combined file the editors download.
func TestDraftToYamlCLI(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	d := t.TempDir()
	idx := `{"override":{"um_fild02":[97,191],"um_fild03":[101,206]},"layout_snaps":{"um_fild02":[-4,0]},"z_override":{"prt_fild10":-3},"maps":[]}`
	draft := `{"rev":3,"saved_at":1,"draft":{"v":1,"base":"ab","mv":{"um_fild03":{"v":[104,204],"t":9},"ra_fild01":{"v":[0,7],"t":9},"um_fild02":{"v":null,"t":9}},"z":{"cmd_fild01":{"v":1.25,"t":9},"prt_fild10":{"v":null,"t":9}}}}`
	for n, s := range map[string]string{"index.json": idx, "draft.json": draft} {
		if err := os.WriteFile(filepath.Join(d, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(node, filepath.Join("draftserver", "draft_to_yaml.js"), filepath.Join(d, "index.json"), filepath.Join(d, "draft.json"))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v", err)
	}
	f := filepath.Join(d, "out.yaml")
	if err := os.WriteFile(f, out, 0o644); err != nil {
		t.Fatal(err)
	}
	mv, err := loadLayoutMoves(f)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	zo, err := loadZOffsetFile(f)
	if err != nil {
		t.Fatal(err)
	}
	// published: um_fild02 (file move 101,191), um_fild03 moved by the draft, ra_fild01 new, heights: prt_fild10 kept, cmd_fild01 added
	if mv["um_fild02"] != (Pt{101, 191}) || mv["um_fild03"] != (Pt{104, 204}) || mv["ra_fild01"] != (Pt{0, 7}) || len(mv) != 3 {
		t.Errorf("moves %v\n%s", mv, out)
	}
	if zo["prt_fild10"] != -3 || zo["cmd_fild01"] != 1.25 || len(zo) != 2 {
		t.Errorf("z_offsets %v", zo)
	}
}
