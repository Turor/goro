#!/usr/bin/env bash
# Export the whole stitched seamless world to one .blend for hand sculpting.
#
#   tools/seamless/blender/export_world.sh <out.blend>
#
# env: SEAMLESS_HERC, SEAMLESS_DATA (client dir with DATA.INI), optional
# SEAMLESS_LOOSE, BLENDER (default: blender on PATH; 4.2 or newer, 5.x
# preferred), WORK (scratch dir, default a temp dir). Run from the repo root.
set -euo pipefail
out=${1:?usage: export_world.sh <out.blend>}
: "${SEAMLESS_HERC:?set SEAMLESS_HERC}" "${SEAMLESS_DATA:?set SEAMLESS_DATA}"
BLENDER=${BLENDER:-blender}
WORK=${WORK:-$(mktemp -d)}
here=$(cd "$(dirname "$0")" && pwd)
loose=()
[ -n "${SEAMLESS_LOOSE:-}" ] && loose=(-loose "$SEAMLESS_LOOSE")
go run -tags nofakecgo ./tools/seamless plan -herc "$SEAMLESS_HERC" -data "$SEAMLESS_DATA" "${loose[@]}" \
	-plan tools/seamless/plan.yaml -out "$WORK/plan" -sculpt-dump "$WORK/world-dump.npz"
"$BLENDER" -b --factory-startup --app-template Sculpting --python "$here/export_blend.py" -- \
	--dump "$WORK/world-dump.npz" --out "$out"
echo "wrote $out (stats in $out.json, dump in $WORK/world-dump.npz)"
