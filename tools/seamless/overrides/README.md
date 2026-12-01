# Hand-sculpt overrides

`sculpt-<yyyymmddhhmm>.npz` files written by `blender/import_blend.py`
(via `blender/sculpt_import.sh`) from a sculpted world `.blend`. `plan.yaml`
lists them under `sculpt:` (paths relative to `plan.yaml`); `seamless plan`
applies them in order right after the seam sync (see `sculpt.go`).

Format (NumPy `.npz`): `meta` (UTF-8 JSON bytes: `kind`
`seamless-sculpt-override`, `version`, `source_build`, `source_commit`,
`comps` = per placement group its anchor map, world rect `x0 y0 w h` and
display shift), then per group `k`: `c<k>_idx` (int32 flat sample index in
the group rect), `c<k>_delta` (float32 height change in cells),
`c<k>_orig` (float32 world height at export), `c<k>_fill` (uint8, 1 = the
sample belonged to a void fill patch). Only changed samples are stored.
