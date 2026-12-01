#!/usr/bin/env bash
# Import a hand-sculpted .blend as a plan override and run the pipeline.
#
#   tools/seamless/blender/sculpt_import.sh <edited.blend> [out dir]
#
# 1. import_blend.py checks the file (vertex count, cell index layer, no
#    sideways moves, locked edits reverted) and writes
#    tools/seamless/overrides/sculpt-<stamp>.npz
# 2. plan.yaml gets the file under `sculpt:`
# 3. the plan runs with the override and exports the viewer data
#    (tools/seamless/viewer/data); <out>/sculpt-report.md has the diff and
#    the checks (crossing walks, cliff continuity, slopes, water levels)
# Exit 2: sideways moves (resave with Lock X/Y on, or pass ALLOW_XY=1),
# 3: topology changed, 4: a pipeline check failed (override kept, review
# the report). env as export_world.sh. Run from the repo root.
set -euo pipefail
blend=${1:?usage: sculpt_import.sh <edited.blend> [out dir]}
: "${SEAMLESS_HERC:?set SEAMLESS_HERC}" "${SEAMLESS_DATA:?set SEAMLESS_DATA}"
BLENDER=${BLENDER:-blender}
stamp=$(date +%Y%m%d%H%M)
out=${2:-$(mktemp -d)}
mkdir -p "$out" tools/seamless/overrides
here=$(cd "$(dirname "$0")" && pwd)
ov=tools/seamless/overrides/sculpt-$stamp.npz
xy=()
[ "${ALLOW_XY:-}" = 1 ] && xy=(--allow-xy)
set +e
"$BLENDER" -b "$blend" --python "$here/import_blend.py" -- --out "$ov" --report "$out/import-report.json" "${xy[@]}"
rc=$?
set -e
[ $rc -ne 0 ] && { echo "import rejected (exit $rc), see $out/import-report.json"; exit $rc; }
python3 - "$ov" <<'PY'
import re, sys
p = "tools/seamless/plan.yaml"
rel = sys.argv[1].split("tools/seamless/", 1)[1]
s = open(p).read()
if re.search(r"(?m)^sculpt:\s*$", s):
    s = re.sub(r"(?m)^(sculpt:\s*\n(?:  - .*\n)*)", lambda m: m.group(1) + "  - %s\n" % rel, s, count=1)
elif re.search(r"(?m)^sculpt:\s*\[\]\s*$", s):
    s = re.sub(r"(?m)^sculpt:\s*\[\]\s*$", "sculpt:\n  - %s" % rel, s, count=1)
else:
    s = s.replace("\nentries:", "\n# t471u: hand-sculpt overrides (tools/seamless/blender), applied in order\nsculpt:\n  - %s\nentries:" % rel, 1)
open(p, "w").write(s)
print("plan.yaml: sculpt += %s" % rel)
PY
loose=()
[ -n "${SEAMLESS_LOOSE:-}" ] && loose=(-loose "$SEAMLESS_LOOSE")
go run -tags nofakecgo ./tools/seamless plan -herc "$SEAMLESS_HERC" -data "$SEAMLESS_DATA" "${loose[@]}" \
	-plan tools/seamless/plan.yaml -out "$out" -export tools/seamless/viewer/data -sculpt-dump "$out/world-dump.npz"
cat "$out/sculpt-report.md"
python3 -c 'import json,sys; sys.exit(4 if json.load(open(sys.argv[1])).get("failures") else 0)' "$out/sculpt-report.json"
