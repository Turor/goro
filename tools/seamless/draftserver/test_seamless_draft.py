import json, os, sys, tempfile, unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import seamless_draft as sd


def draft(mv=None, z=None, base="ab12", tx=None, ty=None):
    d = {"v": 1, "base": base, "mv": {n: {"v": v, "t": t} for n, (v, t) in (mv or {}).items()},
         "z": {n: {"v": v, "t": t} for n, (v, t) in (z or {}).items()}}
    if tx is not None:  # drafts written before tilts (t524u) carry neither key
        d["tx"] = {n: {"v": v, "t": t} for n, (v, t) in tx.items()}
    if ty is not None:
        d["ty"] = {n: {"v": v, "t": t} for n, (v, t) in ty.items()}
    return d


class Clock:
    def __init__(self):
        self.t = 10_000_000.0

    def __call__(self):
        return self.t


class Tests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.clock = Clock()
        self.store = sd.Store(self.tmp.name, clock=self.clock)

    def tearDown(self):
        self.tmp.cleanup()

    def put(self, d, reset=False, headers=None, raw=None):
        h = {"Content-Type": "application/json", "Host": "x.test"}
        h.update(headers or {})
        raw = raw if raw is not None else json.dumps({"draft": d, "reset": reset}).encode()
        code, body, _ = sd.put_response(self.store, h, raw)
        return code, json.loads(body)

    def test_empty_then_roundtrip(self):
        code, body, hdr = sd.get_response(self.store, {})
        self.assertEqual((code, json.loads(body)["rev"]), (200, 0))
        code, j = self.put(draft(mv={"um_fild03": ([101, 206], 5)}, z={"cmd_fild01": (1.25, 6)}))
        self.assertEqual((code, j["rev"]), (200, 1))
        _, body, hdr = sd.get_response(self.store, {})
        j = json.loads(body)
        self.assertEqual(j["draft"]["mv"]["um_fild03"], {"v": [101, 206], "t": 5})
        self.assertEqual(j["draft"]["z"]["cmd_fild01"]["v"], 1.25)
        self.assertEqual(sd.get_response(self.store, {"If-None-Match": hdr["ETag"]})[0], 304)

    def test_merge_keeps_the_newer_edit_per_field(self):
        self.put(draft(mv={"a": ([1, 1], 10), "b": ([2, 2], 20)}, z={"a": (3, 10)}))
        # a second device: older move of a, newer move of b, newer height of a
        code, j = self.put(draft(mv={"a": ([9, 9], 5), "b": ([7, 7], 30)}, z={"a": (4, 40)}, base="ff"))
        d = j["draft"]
        self.assertEqual(d["mv"]["a"]["v"], [1, 1])
        self.assertEqual(d["mv"]["b"]["v"], [7, 7])
        self.assertEqual(d["z"]["a"]["v"], 4)
        self.assertEqual(d["base"], "ff")  # base of the newest writer
        self.assertEqual(j["rev"], 2)

    def test_tilts_merge_per_map_and_per_field(self):
        self.put(draft(tx={"a": (0.01, 10)}, ty={"a": (0.02, 10), "b": (-0.5, 12)}))
        T = int(self.clock.t * 1000)  # a recent stamp: older tombstones are pruned
        # a second device: newer x of a, older y of a, a reset (tombstone) of b newer than its edit
        code, j = self.put(draft(tx={"a": (0.03, 20)}, ty={"a": (0.09, 5), "b": (None, T)}))
        d = j["draft"]
        self.assertEqual((code, d["tx"]["a"]["v"], d["ty"]["a"]["v"]), (200, 0.03, 0.02))
        self.assertEqual(d["ty"]["b"], {"v": None, "t": T})

    def test_old_drafts_without_tilts_still_load(self):
        code, j = self.put(draft(mv={"a": ([1, 1], 10)}))  # no tx / ty keys
        self.assertEqual(code, 200)
        self.assertEqual((j["draft"]["tx"], j["draft"]["ty"]), ({}, {}))
        self.assertEqual(j["draft"]["mv"]["a"]["v"], [1, 1])

    def test_tilt_validation_and_rounding(self):
        for bad in (3, -1.01, "x", [0.1]):
            code, _ = self.put(draft(tx={"a": (bad, 1)}))
            self.assertEqual(code, 400, bad)
        code, j = self.put(draft(tx={"a": (0.123456789, 1)}, ty={"a": (0.5, 1)}))
        self.assertEqual((code, j["draft"]["tx"]["a"]["v"], j["draft"]["ty"]["a"]["v"]), (200, 0.123457, 0.5))

    def test_identical_put_does_not_bump_rev_or_back_up(self):
        d = draft(mv={"a": ([1, 1], 10)})
        self.put(d)
        _, j = self.put(d)
        self.assertEqual(j["rev"], 1)
        self.assertEqual(os.listdir(self.store.bdir), [])

    def test_merge_laws(self):
        a = sd.sanitize(draft(mv={"a": ([1, 1], 1), "b": (None, 5)}, z={"a": (1, 3)}))
        b = sd.sanitize(draft(mv={"a": ([2, 2], 2), "b": ([4, 4], 5)}, z={"a": (2, 3), "c": (None, 1)}))
        c = sd.sanitize(draft(mv={"c": ([5, 5], 9)}))
        self.assertTrue(sd.same(sd.merge(a, b), sd.merge(b, a)))
        self.assertTrue(sd.same(sd.merge(sd.merge(a, b), c), sd.merge(a, sd.merge(b, c))))
        self.assertTrue(sd.same(sd.merge(a, a), a))

    def test_reset_is_a_newer_tombstone_and_forces_a_backup(self):
        T = int(self.clock.t * 1000)  # real stamps are wall-clock ms
        self.put(draft(mv={"a": ([1, 1], T + 10)}, z={"a": (1, T + 10)}))
        self.clock.t += 1  # inside the backup interval: a normal change would not back up
        self.put(draft(mv={"a": (None, T + 20)}, z={"a": (None, T + 20)}), reset=True)
        names = os.listdir(self.store.bdir)
        self.assertEqual(len(names), 1)
        with open(os.path.join(self.store.bdir, names[0])) as f:
            old = json.load(f)
        self.assertEqual(old["draft"]["mv"]["a"]["v"], [1, 1])
        # an edit from a device that was offline during the reset (older stamp) does not resurrect it
        _, j = self.put(draft(mv={"a": ([3, 3], T + 15)}))
        self.assertIsNone(j["draft"]["mv"]["a"]["v"])
        # a newer edit does
        _, j = self.put(draft(mv={"a": ([3, 3], T + 25)}))
        self.assertEqual(j["draft"]["mv"]["a"]["v"], [3, 3])

    def test_backups_are_rate_limited_and_capped(self):
        for i in range(5):
            self.put(draft(mv={"a": ([i, 0], 10 + i)}))
        self.assertEqual(len(os.listdir(self.store.bdir)), 1)  # first overwrite backed up, the rest within 60 s are not
        self.clock.t += 61
        self.put(draft(mv={"a": ([99, 0], 99)}))
        self.assertEqual(len(os.listdir(self.store.bdir)), 2)
        old, sd.BACKUP_KEEP = sd.BACKUP_KEEP, 2
        try:
            for i in range(4):
                self.clock.t += 61
                self.put(draft(mv={"a": ([100 + i, 0], 100 + i)}))
        finally:
            sd.BACKUP_KEEP = old
        self.assertLessEqual(len([f for f in os.listdir(self.store.bdir) if f.startswith("draft-")]), 2)

    def test_old_tombstones_are_pruned_edits_never(self):
        now_ms = int(self.clock.t * 1000)
        old = now_ms - sd.PRUNE_NULL_AFTER - 1
        self.put(draft(mv={"gone": (None, old), "kept": ([1, 1], old)}))
        _, j = self.put(draft())
        self.assertNotIn("gone", j["draft"]["mv"])
        self.assertEqual(j["draft"]["mv"]["kept"]["v"], [1, 1])

    def test_validation(self):
        bad = [
            {},  # not a draft
            {"v": 2, "base": "", "mv": {}, "z": {}},
            {"v": True, "base": "", "mv": {}, "z": {}},
            draft(mv={"../etc/passwd": ([1, 1], 1)}),
            draft(mv={"a" * 49: ([1, 1], 1)}),
            draft(mv={"a": ([1], 1)}),
            draft(mv={"a": ([1.5, 1], 1)}),
            draft(mv={"a": ([10 ** 9, 1], 1)}),
            draft(mv={"a": ([True, 1], 1)}),
            draft(mv={"a": ([1, 1], -1)}),
            draft(mv={"a": ([1, 1], 2 ** 60)}),
            draft(z={"a": ("1", 1)}),
            draft(z={"a": (1e9, 1)}),
            draft(z={"a": (float("nan"), 1)}),
        ]
        for d in bad:
            code, _ = self.put(d)
            self.assertEqual(code, 400, d)
        code, _ = self.put(draft(mv={("m%d" % i): ([1, 1], 1) for i in range(sd.DRAFT_MAX + 1)}))
        self.assertEqual(code, 400)
        self.assertEqual(self.store.get()[0], 0, "nothing stored by the rejected requests")

    def test_request_rules(self):
        d = draft(mv={"a": ([1, 1], 1)})
        raw = json.dumps({"draft": d}).encode()
        # not json
        self.assertEqual(sd.put_response(self.store, {"Content-Type": "text/plain"}, raw)[0], 415)
        # empty / oversize
        h = {"Content-Type": "application/json"}
        self.assertEqual(sd.put_response(self.store, h, b"")[0], 413)
        self.assertEqual(sd.put_response(self.store, h, b" " * (sd.MAX_BODY + 1))[0], 413)
        # garbage, wrong shape, unknown keys
        for r in (b"{", b"[]", b'{"draft": 1}', b'{"x": 1, "draft": {}}', json.dumps({"draft": d, "reset": "yes"}).encode(),
                  b"[" * 5000):
            self.assertEqual(sd.put_response(self.store, h, r)[0], 400, r[:20])
        # cross-site requests
        for extra in ({"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.test", "Host": "x.test"}, {"Origin": "null"}):
            hh = dict(h, **extra)
            self.assertEqual(sd.put_response(self.store, hh, raw)[0], 403, extra)
        # same origin, directly or through the reverse proxy
        self.assertEqual(sd.put_response(self.store, dict(h, Origin="https://x.test", Host="x.test"), raw)[0], 200)
        self.assertEqual(sd.put_response(self.store, dict(h, Origin="https://x.test", Host="10.0.0.5:8790", **{"X-Forwarded-Host": "x.test"}), raw)[0], 200)
        self.assertEqual(sd.put_response(self.store, dict(h, **{"Sec-Fetch-Site": "same-origin"}), raw)[0], 200)

    def test_damaged_file_is_kept_aside_not_overwritten_silently(self):
        with open(self.store.file, "w") as f:
            f.write("{not json")
        self.assertEqual(self.store.get()[0], 0)
        self.assertTrue(any(f.startswith("damaged-") for f in os.listdir(self.store.bdir)))
        code, j = self.put(draft(mv={"a": ([1, 1], 1)}))
        self.assertEqual(code, 200)

    def test_file_permissions(self):
        self.put(draft(mv={"a": ([1, 1], 1)}))
        self.assertEqual(os.stat(self.store.file).st_mode & 0o777, 0o600)


if __name__ == "__main__":
    unittest.main()
