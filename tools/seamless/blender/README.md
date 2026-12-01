# Hand sculpting the seamless world in Blender (t471u)

> "I wonder if theres a way where I could work on the surface in a program
> that allows me to smooth the surfaces with autosaving of my work with undo
> and redo. Would loading it into blender be something that would work? I
> could clean up all the vertexes and then you could transform it back into
> what it needs to be" / "Yes, build it and export the whole world in one file"

Round trip: `seamless plan -sculpt-dump` -> `export_blend.py` -> sculpt in
Blender -> `import_blend.py` -> `overrides/sculpt-*.npz` listed under
`sculpt:` in `plan.yaml` -> `seamless plan` (checks + viewer data).

| File | What |
|---|---|
| `export_world.sh <out.blend>` | plan run with `-sculpt-dump`, then the .blend |
| `export_blend.py` | dump -> .blend (`blender -b --factory-startup --app-template Sculpting --python export_blend.py -- --dump d.npz --out w.blend`) |
| `import_blend.py` | sculpted .blend -> override .npz (`blender -b w.blend --python import_blend.py -- --out o.npz --report r.json`) |
| `sculpt_import.sh <edited.blend>` | import, add to `plan.yaml`, run the plan with the viewer export, print the report |
| `sculpt_core.py` | the numpy logic both scripts share (no bpy) |
| `render_preview.py` | a Cycles/Workbench still of a .blend |
| `bench_open.py` | headless open / sculpt-mode timing |
| `test_roundtrip.py` | tests (`python3 test_roundtrip.py`; with `BLENDER=...` also the real .blend round trip) |

## The file

- One terrain mesh per placement group (`terrain.<first map>`), all in one
  .blend; the main continent is one object, so a brush runs across map
  seams. One vertex per GAT cell sample (the unit every plan pass edits; a
  GND tile is 2x2 of them), at the world height of the one visible surface
  (per-map height offsets and water alignment included, after the seam
  blend, cliffs, corridors and seam sync). 1 unit = 1 cell, x east, y north,
  z up. Groups sit side by side as in the viewer.
- Layers: `cell` (flat index, topology check), `orig_z`, `flags` (walk 1,
  water 2, city/vanilla 4, locked 8, rim 16, portal 32, fill 64, double 128),
  `map` (owner index into the scene property `seamless_maps`), colours
  `terrain` and `maps`, `.sculpt_mask` (1 = locked), one face set per map,
  vertex group `locked`. Object and scene custom properties: group rect,
  shift, vertex/face counts, source build and plan commit.
- Locked (masked, and reverted on import): cities, vanilla maps
  (gef_fild13), the world rim (2 cells) and the straight portal corridors
  (`seamPin` = 10 columns each side of every crossing, across the overlap).
- Water planes per map (locked, not selectable), map name labels, a README
  text block. Opens in Sculpt mode, Smooth brush, Lock X/Y on, solid
  shading by the `terrain` colour, clip 0.5 to 100000.

## Import rules

- Vertex count, face count and the `cell` layer must be intact (exit 3).
- Sideways moves beyond 0.05 cells are rejected (exit 2; `--allow-xy` keeps
  their Z and ignores XY).
- Edits on locked vertices are reverted and reported.
- The override stores only changed samples: delta and export height.

## Pipeline

`sculpt.go` applies the overrides after the seam sync, before the region
A* checks: each delta moves the owner cell and every other map cell under
the sample with the same surface (hidden cells past a blended seam), so a
seam stays one surface; fill-patch samples are set after the void fill;
locked samples are skipped again; samples whose owner height no longer
matches the export are counted as stale (the plan changed since). Checks,
before vs after on the same run: A* walk of every crossing (broken or
steeper than 3 per cell fails), joined cliff pair continuity, walkable
steps steeper than 3 next to the edits, flooded/dried samples, and water
of two levels meeting on the visible surface. `<out>/sculpt-report.md`.
