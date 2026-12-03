"""Draft store for the seamless tile / height editors (t515u).

One small JSON document, the editors' shared working state (whole-map moves and whole-map vertical
offsets and whole-map planar tilts, absolute, each entry with a logical time), kept on the design-doc origin so a phone and a
laptop see the same edits. The editors merge per map and per field, newest time wins, and the server
merges the same way, so a PUT never loses a newer edit made elsewhere.

    GET /api/seamless/draft   -> 200 {"rev", "saved_at", "draft"}  (ETag "<rev>", 304 on If-None-Match)
    PUT /api/seamless/draft   {"draft": {...}, "reset": false} -> 200 {"rev", "saved_at", "draft"} (the merged draft)

This module is pure standard library and holds no HTTP server of its own: design-doc's app.py (and
dev_server.py for the tests) call get_response / put_response. Nothing else is exposed: one fixed
path, one file, size-limited, validated, backed up.
"""
import json, math, os, re, shutil, threading, time
from urllib.parse import urlparse

PATH = "/api/seamless/draft"
MAX_BODY = 64 * 1024
DRAFT_MAX = 1000           # entries per section (moves / heights); the world has ~150 maps
NAME_RE = re.compile(r"^[A-Za-z0-9_@-]{1,48}$")
BASE_RE = re.compile(r"^[0-9a-f]{0,16}$")
MAX_STAMP = 2 ** 53 - 1
KEYS = ("mv", "z", "tx", "ty")   # tx / ty (t524u): per-map tilt slopes; drafts from before have neither
TILT_MAX = 1
BACKUP_EVERY = 60          # seconds between backups of the previous state (a reset always backs up)
BACKUP_KEEP = 300
PRUNE_NULL_AFTER = 30 * 86400 * 1000   # ms: "no edit" tombstones older than this are dropped


def _is_int(v):
    return isinstance(v, int) and not isinstance(v, bool)


def _num(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)


def new_draft(base=""):
    return {"v": 1, "base": base, "mv": {}, "z": {}, "tx": {}, "ty": {}}


def sanitize(o):
    """Validate untrusted input; return a clean draft or raise ValueError (mirrors dSanitize in sync.js)."""
    if not isinstance(o, dict) or o.get("v") != 1 or isinstance(o.get("v"), bool):
        raise ValueError("not a draft")
    base = o.get("base")
    out = new_draft(base if isinstance(base, str) and BASE_RE.match(base) else "")
    for k in KEYS:
        src = o.get(k)
        if src is None and k in ("tx", "ty"):
            src = {}
        if not isinstance(src, dict):
            raise ValueError(k + " missing")
        if len(src) > DRAFT_MAX:
            raise ValueError(k + " too large")
        for n, e in src.items():
            if not NAME_RE.match(n):
                raise ValueError("bad map name")
            if not isinstance(e, dict) or not _is_int(e.get("t")) or e["t"] < 0 or e["t"] > MAX_STAMP:
                raise ValueError("bad stamp")
            v = e.get("v")
            if v is not None:
                if k == "mv":
                    if not (isinstance(v, list) and len(v) == 2 and all(_is_int(c) and abs(c) <= 100000 for c in v)):
                        raise ValueError("bad move")
                    v = [v[0], v[1]]
                elif k == "z":
                    if not _num(v) or abs(v) > 10000:
                        raise ValueError("bad height")
                    v = round(v * 100) / 100
                    if v == int(v):
                        v = int(v)
                else:
                    if not _num(v) or abs(v) > TILT_MAX:
                        raise ValueError("bad tilt")
                    v = round(v * 1e6) / 1e6
                    if v == int(v):
                        v = int(v)
            out[k][n] = {"v": v, "t": e["t"]}
    return out


def _key(v):
    return json.dumps(v, separators=(",", ":"))


def _pick(x, y):
    if x is None:
        return y
    if y is None:
        return x
    if x["t"] != y["t"]:
        return x if x["t"] > y["t"] else y
    return x if _key(x["v"]) >= _key(y["v"]) else y


def max_t(d):
    return max([e["t"] for k in KEYS for e in d.get(k, {}).values()] or [0])


def merge(a, b):
    out = new_draft(b["base"] if max_t(b) >= max_t(a) else a["base"])
    for k in KEYS:
        ak, bk = a.get(k, {}), b.get(k, {})
        for n in set(ak) | set(bk):
            out[k][n] = _pick(ak.get(n), bk.get(n))
    return out


def same(a, b):
    return a["base"] == b["base"] and all(a.get(k, {}) == b.get(k, {}) for k in KEYS)


def prune(d, now_ms):
    for k in KEYS:
        for n in [n for n, e in d.get(k, {}).items() if e["v"] is None and now_ms - e["t"] > PRUNE_NULL_AFTER]:
            del d[k][n]


class Store:
    """The draft on disk: <dir>/draft.json and <dir>/backups/. Thread safe; writes are atomic."""

    def __init__(self, dirpath, clock=time.time):
        self.dir, self.clock = dirpath, clock
        self.file = os.path.join(dirpath, "draft.json")
        self.bdir = os.path.join(dirpath, "backups")
        self.lock = threading.Lock()
        self.last_backup = 0.0
        os.makedirs(self.bdir, mode=0o700, exist_ok=True)

    def _load(self):
        try:
            with open(self.file, encoding="utf-8") as f:
                j = json.load(f)
            return int(j["rev"]), float(j["saved_at"]), sanitize(j["draft"])
        except FileNotFoundError:
            return 0, 0.0, new_draft()
        except (ValueError, KeyError, TypeError):
            # a damaged file is kept aside, never overwritten silently
            shutil.copy2(self.file, os.path.join(self.bdir, "damaged-%d.json" % int(self.clock())))
            return 0, 0.0, new_draft()

    def get(self):
        with self.lock:
            return self._load()

    def _backup(self, force):
        now = self.clock()
        if not os.path.exists(self.file) or (not force and now - self.last_backup < BACKUP_EVERY):
            return
        stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime(now))
        shutil.copy2(self.file, os.path.join(self.bdir, "draft-%s-%d.json" % (stamp, int(now * 1000) % 1000)))
        self.last_backup = now
        files = sorted(f for f in os.listdir(self.bdir) if f.startswith("draft-"))
        for f in files[:-BACKUP_KEEP]:
            os.unlink(os.path.join(self.bdir, f))

    def put(self, incoming, reset=False):
        """Merge `incoming` (already sanitized) into the stored draft; returns (rev, saved_at, merged)."""
        with self.lock:
            rev, saved, cur = self._load()
            merged = merge(cur, incoming)
            prune(merged, int(self.clock() * 1000))
            if same(merged, cur) and rev:
                return rev, saved, cur
            self._backup(reset)
            rev, saved = rev + 1, self.clock()
            tmp = self.file + ".tmp-%d" % os.getpid()
            with open(tmp, "w", encoding="utf-8") as f:
                json.dump({"rev": rev, "saved_at": saved, "draft": merged}, f, separators=(",", ":"))
                f.flush()
                os.fsync(f.fileno())
            os.chmod(tmp, 0o600)
            os.replace(tmp, self.file)
            return rev, saved, merged


def _same_origin(headers):
    """Browsers send Sec-Fetch-Site / Origin on a cross-site request; refuse those."""
    sfs = headers.get("Sec-Fetch-Site")
    if sfs and sfs not in ("same-origin", "none"):
        return False
    origin = headers.get("Origin")
    if origin and origin != "null":
        host = (headers.get("X-Forwarded-Host") or headers.get("Host") or "").split(",")[0].strip()
        if urlparse(origin).netloc != host and sfs != "same-origin":
            return False
    elif origin == "null":
        return False
    return True


def _body(rev, saved, draft):
    return json.dumps({"rev": rev, "saved_at": saved, "draft": draft}, separators=(",", ":"))


def get_response(store, headers):
    """-> (status, body, extra headers)"""
    rev, saved, draft = store.get()
    etag = '"%d"' % rev
    inm = headers.get("If-None-Match")
    if inm and etag in [t.strip() for t in inm.split(",")]:
        return 304, "", {"ETag": etag}
    return 200, _body(rev, saved, draft), {"ETag": etag}


def put_response(store, headers, raw):
    """-> (status, body, extra headers). `raw` is the request body bytes (already read, at most MAX_BODY + 1)."""
    err = lambda code, msg: (code, json.dumps({"error": msg}), {})
    if not _same_origin(headers):
        return err(403, "cross-site request refused")
    if "application/json" not in (headers.get("Content-Type") or ""):
        return err(415, "json only")
    if not raw or len(raw) > MAX_BODY:
        return err(413, "body empty or larger than %d bytes" % MAX_BODY)
    try:
        req = json.loads(raw)
        if not isinstance(req, dict) or set(req) - {"draft", "reset"} or "draft" not in req:
            raise ValueError("expected {draft, reset?}")
        if "reset" in req and not isinstance(req["reset"], bool):
            raise ValueError("reset must be true or false")
        incoming = sanitize(req["draft"])
    except (ValueError, RecursionError) as e:
        return err(400, str(e)[:120])
    rev, saved, merged = store.put(incoming, bool(req.get("reset")))
    return 200, _body(rev, saved, merged), {"ETag": '"%d"' % rev}
