# tools/seamless

Analysis tooling for a loading-screen-free overworld. It reads a Hercules
NPC tree (warps) and the client GRFs (GAT/GND/RSW), and works out how the
overworld towns and fields can be stitched together so that the warp portals
between neighbouring maps sit on the same spot. It never writes to the
Hercules tree or to a GRF.

```
go run -tags nofakecgo ./tools/seamless scan -herc <hercules root> -data <client dir with DATA.INI> -out <dir>
go run -tags nofakecgo ./tools/seamless seam -herc <hercules root> -data <client dir> -a prontera -b prt_fild08 -out <dir>
go run -tags nofakecgo ./tools/seamless plan -herc <hercules root> -data <client dir> -plan tools/seamless/plan.yaml -out <dir> -export tools/seamless/viewer/data
```

`scan` writes:

| File | What |
|---|---|
| `summary.json` | headline numbers |
| `layout.json` | map -> world offset (x, y in cells, z height offset), class, connected group |
| `crossings.json` | every matched portal pair: portal cells, sides, offset, best seam cut, height offset, placement error split into axial (pad/trim) and lateral (move the road) |
| `keep-portals.json` | warps that stay portals and why (interior, dungeon, one-way, deep inside a map, ...) |
| `local-frames.json` | conflicts seen from each map when its neighbours are placed by their own pair offsets |
| `scores.json`, `conflicts.md` | maps ranked by how much editing they need |
| `overview.png` | the stitched world, conflicts highlighted |

`seam` prototypes the edit for one pair: it picks the best straight cut,
trims each GAT to its own side, blends heights over the seam and writes the
edited GATs plus before/after images and a report to `-out`.

How it works:

1. NPC files are collected from the load list (`-conf`, default the renewal
   `npc/re/scripts_main.conf`), following `@include`. `warp`, `warp2`,
   `duplicate(...)` and `OnTouch` scripts with a single `warp "map",x,y` are
   parsed.
2. Maps are classified as town (`mapflag town`), field (`*fild*`, Mjolnir,
   ...), interior, dungeon, instance or variant. Only towns and fields take
   part. `classes_default.txt` (built in) fixes towns the renewal NPC tree
   does not flag (renewal `morocc` has no `mapflag town`) and the
   dimensional-rift maps; `-classes` overrides both.
3. Portals between two overworld maps are matched with their return portal.
   The offset that puts both portals on the same cell is the edge constraint.
4. A BFS spanning tree gives each loop-closing edge its closure error, then a
   weighted least-squares solve places every map. The leftover error per
   crossing is split into axial (fixable by padding or trimming a border)
   and lateral (needs the road or portal moved).
5. Each seam searches the lines around the portal for the cut with the
   fewest hard edges and the smoothest height step, and solves a per-map
   height offset.
6. Local frames: each map with its neighbours placed only by pair offsets,
   which is what a player can actually see. Corner loops and neighbour
   overlaps found there are the edits that really have to be made.

## Edit plan (`plan`)

`plan.yaml` is the designer's list of requested edits in machine-readable
form. Each entry has an id, the request in the designer's words, a type and
the maps (real map names). Types:

| Type | Meaning |
|---|---|
| `link`, `extend_path`, `valley`, `plateau`, `beach`, `walkable_overlap` | make the two maps walkable into each other; the tool finds the closest walkable cells (hints: `facing`, `near` top/bottom/left/right of the walkable box, `anchor_portal`, `avoid_portals`, `band`), the gap, height step, tile regions and an estimate (gap x corridor width + overlapping cells to reconcile). Maps without a portal pair get a placement constraint: `offset`, `offset_from_warp` (a one-way warp), `place` (abut on a side) or the global layout. `search` scans other offsets for the one with the fewest doubly claimed cells. |
| `keep_portal` | the pair stays a classic portal and leaves the seam solve |
| `merge` | assess one combined map (size against Hercules `MAX_MAP_SIZE`, spawns, overlap) |
| `bridge_move` | maps[0]'s walkway at the shared crossing moves to line up with maps[1]'s |
| `extend_plain` | maps[0] gets a plain ring (growing the map when its walkable box reaches the edge); the other maps extend their plains toward it |
| `portal_move` | maps[0]'s portal toward maps[1] moves to `side`; maps[1] builds a path/bridge toward it |
| `reclassify` | reports the class and placement of the listed maps |
| `height_offset` | how far a set of maps (globs allowed, e.g. `"yuno_fild*"`) sits above the outside maps it meets: solved z per map, the *world drop* to the outside maps' median level, the *terrain drop* (edit to the stored heights, no runtime offsets) per map and for the whole set, and every seam's step before and after |
| `new_map` | a new field `maps[0]` between `maps[1]` and `maps[2]` (on `side` of `maps[1]`), replacing the link entry `replaces` (its `offset`): `search` adds 0..`dy` cells of spacing and +-`dx` sideways, keeping the spacing whose groups claim the fewest walkable cells twice; the field is as wide as the shared span, as deep as the gap plus `seam_overlap` rows into each neighbour, all walkable, with a linear height ramp between the two edges. The report compares the plan with the replaced link against the plan with the new field. |
| `new_maps` | several connector fields placed together (`connectors`: name, near map, far map, side of the near map, terrain `style`). Their near/far pairs leave the seam solve; when that splits the world in two, the far side moves as one block by the `search` shift with the fewest walkable cells claimed twice (between the two sides, plus other maps under the new fields; ties go to the smaller shift). Each field fills the gap between its pair (at least 20 cells, `seam_overlap` rows into each neighbour) with a height ramp between the two edges on the height baseline. `align: {a, b, offset, weight, why}` adds `weight` x cells of distance from `b` sitting at `offset` in `a`'s frame to the score (weight 0 only reports the distance). A connector with `extend: near` or `extend: far` folds its strip into that map instead of adding a field: the report gives the map's new size, the edge that grows, the shift every existing coordinate (warps, NPCs, spawns) needs when it grows west or south, how many edge rows are walkable there, and whether it stays within 512x512 cells. `valley: true` (with `width`, default 14) makes the field hills with one channel instead of a plain (see `carve_region`). `drawn: true` (drawn_edge layouts only) re-sizes the field after the solve to the gap between the two maps' drawn edges (it abuts both, spans the overlap of their drawn widths, and grades the road from the near seam height to the far seam height); the portal layout ignores it. `clear: {a, b, axis, margin}` fixes the shift on `axis` (x or y) to the width of the overlap of map `a` (far side) with map `b` (near side) in the restored layout plus `margin`, moving `a` away from `b`. `rect_weight` adds that many points per cell of a field's rectangle lying over other maps' rectangles. Later `new_maps` entries are resolved on the layout with the earlier ones' fields and links, so a block can be cut again inside a moved block; a far map that loses its only seam is moved on its own. |
| `carve_region` | the portal seams between the listed maps (globs allowed) and the valley fields touching them get a channel: a centre line is routed from one map's arrival cell to the other's over the joined maps (walkable cells cost 1, a valley field's hills 2, other blocked cells 8, cells another placed map walks on +40), and every blocked stretch becomes walkable `width` cells wide (default 8) with its height running linearly between the walkable ground at both ends. Only blocked cells change, never a cell another map walks on, and the height baseline ignores carved cells. Every join is then walked with A* (8-way, no corner cutting) over the joined maps' walkable cells; the report lists each join's path length, steepest height step and carved cells on the path, the seams before carving, and the non-neighbour overlap left in the region. `check_only: true` walks without carving. `plan -check-paths` fails when a join cannot be walked; `go test` does the same on real data with `SEAMLESS_HERC`, `SEAMLESS_DATA` (and `SEAMLESS_LOOSE`) set. |
| `carve_region` (more) | `paths: [{maps, from, to, width, road, wind}]` adds explicit joins (local cells on the first and last map; a three-map path runs through the middle map, carved like a valley field). `roads: true` also carves the region's plain connector fields from portal to portal and marks the centre line `width` cells wide as road (painted with road tiles); `wind` adds a smooth noise cost so the road meanders. |
| `new_map` (lake) | `lake: true` with `width` and `shore` makes the new field a lake crossed by a wooden-bridge deck (like a `new_maps` lake connector); `from`/`to` give the channel ends (local on maps[1] / maps[2]) when the pair has no portal crossing. |
| `drop` | the listed maps leave the seamless plan (not placed; their warps stay classic portals). |
| `crop` | `crops: [{map, overlap, rects, margin}]`: the map's cells under the `overlap` maps' rectangles (and `rects`, local x0 y0 x1 y1) become blocked and hidden (the other map's ground shows); carved path cells stay open. The report gives cells cut and the walkable overlap before/after. |
| `new_field` | `field: {name, link_to, offset, w, h, style}` places a new field at `offset` in `link_to`'s frame. `style: valley` gives it the surrounding maps' heights (harmonic blend) as hills for a carve_region `paths` entry to cut, then banks. |
| `fill_style` | `fill: {match, style, ...}` restyles the void fill patch bordering every `match` map (or, with `region: {map, rect}`, the uncovered cells of that rectangle). `water`: water below the rim with `shore` rows sloping down, plus a mountain (`mountain_near`, `mountain_radius`, `mountain_height`) rising out of it; `water_plateau`: a water band `band` cells wide, then a mountain plateau; `meadow`: walkable ground with hills faded in away from the rim, renamed `name`, with roads (`roads`, `road_width`) from the first entrance to every other and `trees`. |
| `walls` | `guards: [{map, npc, x, y, open}]`: a 2-cell blocked line with Morroc wall models every 6 cells across the narrowest cross-section of each guard's corridor to the nearest edge; a BFS from the guard checks the edge can no longer be reached (`open` leaves one with a reason). Region joins that leave a walled map and cannot be walked pass as "walled". |
| `decorate` | `decor: {map, style: village, models, count, path}`: a village path down the middle of the walkable floor (road tiles) and houses, trees, fences and props from `models` (RSM name and box size) on both sides, houses first; houses, trees and fences block their cells. |
| `bridge` | `bridge: {map, from, to, width}`: a walkable deck between two local cells (heights run between the ends) with wooden bridge models every 5.5 cells and viewer boxes (deck, rails, piers to the old ground). |
| `design` | `design: {map, hills, pond, trees, tree_models, ruins, edge}` shapes a connector field: relief faded in away from both joined edges, a pond (water, never carved), and after the carves tree clusters and a ring of ruin pillars off the road. |
| `paint_style` | `maps` are painted only from `sources` tiles. |

Every model a feature adds is in `<out>/decor.json` (map -> model, cell x/y, base height, rotation) for the client RSW edits, and in the viewer as boxes.

Cliff matching (`cliffs.go`, plan option `match_cliffs: true`): at every crossing, the walls that run toward the shared border on both maps are paired and joined. A profile row is read on each side of the seam, at a depth chosen per side from 4 to 36 cells. Walls on a row are the edges between walkable floor and blocked ground, plus the steep ramps inside either. Walls are sorted outward from the entrance on each side and paired in that order, so the nearest pairs with the nearest and the lower tier with the lower. A pair needs the same kind, the same facing and the same rise. The band between the rows is rebuilt as a 1D morph through the paired wall edges and the entrance. Every paired wall's step is then held at the value interpolated between its ends, so it never fades out mid-band. The entrance corridor stays walkable, and the crossing is A*-checked before and after; a seam whose walk gets worse tries the next depth and is put back after 4 tries. The plan report has a per-seam table (`## Cliff matching`) with pairs, continuity and unmatched walls.

Tile painting (`paint.go`): the export paints every new or opened tile with real GND tiles from the maps around it (see the comment at the top of `paint.go`); `paint/summary.json` and one record per painted map give the source map, tile and texture of each tile for the client GND edits.

`plan` writes `plan-report.md`/`.json` (per entry: offset source, anchors,
gap, regions in local cells, estimate; before/after metrics; loops the links
close; remaining corner loops; new overlaps), the full scan outputs for the
planned layout in `<out>/plan/`, and one close-up per `focus` entry
(`focus-<name>.png`: red = walkable cells claimed by two maps that are not
neighbours, magenta = crossings whose loop does not close, orange = plan
links and their regions). A link with `search` also gets `focus-<name>-best.png`.

Classes come from `classes_default.txt` (regex rules, first match wins, then
exact names; `-classes` overrides it). The scan lists dungeon/other maps with
two-way warps near their border into the overworld (`border_linked_non_overworld`
in `summary.json`, a table in `conflicts.md`): candidates for a wrong class.

Edge artifacts: `-edge-band 8 -edge-thresh 8` (defaults; `-edge-band 0` turns
it off) treats steep border walls and pits of overworld maps as artifacts:
every cell within the band of a map edge whose height differs by more than
the threshold from the cell `band` cells further in (along the nearest
edge's inward normal) takes that inner height, before seams, baselines and
offsets are computed. The viewer shows them flattened and flagged (magenta
in the grid), with the stored heights in the raw
preset. Carved valley cells are green in the grid and painted as a path on
the ground texture; valley fields get a baked hills texture, and seams whose
join A* walked are green markers (`[valley ok]` in the seam list). The counts are in `summary.json` (`edges`) and the plan report.

### Rule checklist, layout override, tile editor (t493u)

- `rules: rules-t493u.yaml` in the plan makes every `plan` run check a numbered
  rule checklist on the finished world (flush/align/no-overlap/square on the
  drawn-edge boxes, tilt as the median local slope, walk-smooth seams, wet-seam
  ridges, water-table list, 1-3 cell gaps, extension connections, portal
  corridors) and print PASS/FAIL per rule; the table is in plan-report.md/json
  (`rules`). Rule kinds are documented in `rules.go`.
- `layout_override: layout-override-t493u.yaml` moves whole maps by cells
  (`moves: {map: {x: dx, y: dy}}`, +y north) on the final solve; generated
  strips `<map>_*` follow their map, and the rebuilds after terrain edits keep
  that layout.
- `water_align_only: [...]` limits the water-table solve to the listed maps;
  `entrance_align: true` offsets every other map so seam floors meet (one
  offset per map, weighted least squares against the anchors) and then blends
  each seam line by line so entrances walk smoothly. Wet seams between listed
  maps lose the rim ridge at the seam.
- `extend_gaps: [{parent: a, to: b}]` makes `a` grow an `ext:a` strip over the
  whole drawn gap to `b`, even when the gap is wide, a third map is near, or the
  two maps share no portal (the side comes from the drawn boxes).
- `level: {mode: untilt, plane: local}` removes the median local slope (the
  tilt rule's measure) and keeps terraces.
- `viewer/editor/editor.html` is a standalone tile editor that reads the
  viewer's `data/index.json`: the map canvas fills the window (minus the side
  panel), starts zoomed to fit the group, and resizes with the window. Drag
  tiles (snap to cells), arrow-key nudges, wheel zoom, pan (empty space, right
  / middle button, or Space+drag), flush / gap / overlap indicators, a water
  overlay, and an export of the cumulative layout override yaml for the plan.
  Deployed next to the web viewer as `editor.html`.

### Height (vertical offset) editor (t508u)

- `viewer/editor/height.html` is the sibling of the tile editor (linked both ways,
  same `data/index.json`, same canvas, zoom, pan and group selector). Select a map and
  raise or lower it with PgUp / PgDn, Alt+Up/Down or Up/Down by the step (Shift = 10x),
  the number box, or by dragging the map up or down. Tiles are coloured by their height
  offset (z); each join shows the step a walker meets (median walkable floor on the far
  side minus ours over the shared drawn edge) in green / yellow / orange / red (red is
  over the walk limit of 3). Extension strips and connectors bridge two real maps and
  join them (dashed). "Match" snaps the selection to a neighbour (water tables for two
  maps on the water-table list, floors otherwise); entrance floors under a neighbour's
  water plane are flagged as drowned and steps over 3 as stranded.
- It reads `z_seams`, `z_override` and per-map `wl` / `wlist` from `index.json`.
- Export writes `z_offsets: {map: dz}` (cells, added to the solved offset of the map,
  cumulative, so the file already holds the offsets in the build). Point `z_override:`
  in plan.yaml at it (relative to the plan), or put `z_offsets:` in the layout override
  file; a `z_override` file wins per map. Applied once after the water / entrance
  alignment and the level / floor fixes and before the cliff matching and the strips,
  so generated maps follow. Offsets for generated maps, portal-only maps and unknown
  names are ignored and listed in `plan-report.json` (`z_offsets`).

### Projected view of the height editor (t509u)

- `height.html` has a Plan / Split / 3D switch (V cycles). The 3D pane (`proj-gl.js`, plain WebGL2, no
  libraries, no network) draws the selected map and the maps touching it from the per-map `.swm`
  heightfields the editor already streams (no new data): terrain draped with the baked albedo
  (or by height / plain, optional contours), a water plane per map at its live level, the drawn-box
  outlines, and every seam between drawn boxes as edge lines and curtains coloured by the step at each
  edge cell. Edits move the maps through a uniform, so nothing is rebuilt per edit.
- Orbit (left drag), pan (right / middle / Shift drag), zoom (wheel), Oblique / Iso / Top / Seam side /
  Focus seam presets, a seam picker, vertical exaggeration, and an elevation profile cut across the
  chosen seam (slider for the cut position, span 20-160 cells) with both water planes.
- `proj-lib.js` holds the pure parts (`.swm` parsing, bilinear sampling, mesh indices, seam contacts,
  edge samples, profile, camera maths); `heighteditor3d_test.go` runs it under node.

## 3D pilot viewer (`viewer/`)

A Godot 4.3 project (GL Compatibility, so it also exports to the web).
`plan -export viewer/data` writes `index.json` plus one heightfield per
placed map (`maps/<name>.swm`: `SWM2`, u16 w, h, step, flags; int16
heights x4 (edge-flattened); u8 walkable; int16 raw heights when flags&1;
f32 water level (NaN = none); u32 n + n x 7 f32 model boxes (centre x, y,
z, width, depth, height, rotation); u32 length + JPEG albedo baked from the
GND textures (`tex_px` pixels per cell in `index.json`); u32 length + PNG
grid overlay (one pixel per cell: walkable/blocked/water, owner colour, red =
claimed by two maps, yellow = seam cell walkable on both sides, orange = blocked seam (the neighbour blocks it),
plan region outline (white), magenta = flattened edge)). `-data <dir>` must hold the client
`data/` (GAT, GND, RSW, textures) for the terrain. Groups that are not
connected are laid side by side.

Open `viewer/project.godot` in Godot 4.3 and run it, or export the `Linux`
preset (`godot --headless --path viewer --export-release Linux build-linux/goro-seamless-viewer.x86_64`,
one self-contained binary with the data) or the `Web` preset
(`godot --headless --path viewer --export-release Web build-web/index.html`).
The web build does not pack `data/`: copy the exported `data/` folder next to
`index.html`; the viewer streams `data/index.json` and then each map's `.swm`
nearest first (4 requests at a time). The native build streams from the pack. GPU budget: the web build keeps at
most 40 maps built, the nearest to the point the camera looks at (`?maps=N`
in the URL changes it); farther maps are freed with their meshes and
textures and come back when the camera returns. Ground textures are decoded
at 1 px per cell (F: the exported resolution), the grid texture only while
the grid is shown, and materials are shared. When the browser drops the
WebGL context anyway, the page reloads itself with half the budget and says
so in the status line. `viewer/version-web.sh build-web` renames the exported
`index.*` files to a build stamp (`sv-<yyyymmddhhmm>.*`) so a browser that
cached an older build cannot mix it with the new one; serve the folder with
`Cache-Control: no-cache` so `index.html` and `data/` revalidate.

Heights: `plan -heights mean` (default; or `median`, `solved`) sets the
baseline. With mean/median every map's walkable GAT heights are moved by one
constant so they centre on world zero; that value is the map's render plane
(`heights.render_plane` in the report) and the server and client must apply
the same per-map offset. Nothing is rescaled inside a map. Height entries
(`height_offset`, `match`, the `new_map` ramp) are computed on that baseline
and become deliberate per-map deltas on top; the report gives the seam step
median/p90/max for raw terrain, the seam solve, the baseline and baseline +
plan. `height_offset` with `match: {map: target}` raises/lowers the set so
each matched map meets its target on their contact (world heights in the
final layout) and the other set maps settle between their contacts.

`index.json` carries height presets (solved offsets, raw terrain, and per
`height_offset` entry: the first map lowered by its world drop, the set
flattened to its neighbours, raw terrain with the per-map terrain drops); the
top drop-down or Z switches between them. New maps from `new_map` are pink.
Controls: WASD move, Q/E down/up, right mouse drag to look, wheel for speed,
Shift fast, V toggles 3x height, F toggles full detail, G cycles the GAT
grid (off / overlay on the terrain / cells only), M toggles model boxes, O
toggles water, H hides the panel. The drop-down or Z switches raw / normalized (baseline) /
normalized + plan and the `height_offset` presets. The jump list on the
left lists numbered seams (plan entries first, then crossings; `[!]` = the
crossing has issues) and the focus groups from `plan.yaml`.
`godot --path viewer -- --shots <dir>` renders one PNG per group (needs a
display; `xvfb-run` works), plus every height preset for groups whose name
ends in `-height`.

## Hand sculpting in Blender (`blender/`)

`plan -sculpt-dump <file.npz>` writes the finished world for
`blender/export_blend.py` (one .blend, one vertex per cell sample);
`blender/import_blend.py` turns a sculpted .blend into
`overrides/sculpt-*.npz`, which `plan.yaml` `sculpt:` applies (`sculpt.go`,
report in `<out>/sculpt-report.md`). See `blender/README.md`.

### Shared drafts between the two editors (t515u)

- The tile editor and the height editor share one working state, the *draft*: whole-map moves
  and whole-map vertical offsets, absolute (the values the combined export holds), each entry
  stamped with a logical time (`viewer/editor/sync.js`). Both editors read the published index,
  put the draft on top, and write every change back. Both export the same file
  (`seamless-edits.yaml`: `moves` plus `z_offsets`, `layout_snaps` left out so the plan adds
  them once) and both import it.
- Same browser: the draft lives in `localStorage` (`sv-draft-v1:<data dir>`) and every change is
  announced on a `BroadcastChannel` (plus the `storage` event), so a move in one tab shows up
  in the other at once and survives a reload. Edits from the older editor builds (per-page
  deltas) are migrated once.
- Other devices: on the design-doc origin the draft is also kept by a small server store,
  `GET` / `PUT /api/seamless/draft` (`draftserver/seamless_draft.py`, called by design-doc's
  `app.py`). Clients push after a change (debounced) and poll every 5 s. Entries merge per map
  and per field, newest stamp wins, on both sides, so a push never loses a newer edit made
  elsewhere and merging is order independent. The store is one JSON file, validated (map-name
  pattern, integer moves, bounded heights, at most 1000 entries per section, 64 KB body, JSON
  only, cross-site requests refused), written atomically, with a timestamped backup of the
  previous state at most once a minute (always before a reset), the newest 300 kept.
- *Reset to published* is a newer "no edit" stamp on every drafted entry, so it clears every tab
  and device and is not undone by an older edit from a device that was offline. *Drafted edits*
  shows how many maps are moved and how many heights changed, and the page title carries the
  count. Edits are absolute, so after an export is applied and republished the same draft does
  nothing twice; a draft started on an older build says so and offers the reset.
- `draftserver/draft_to_yaml.js <index.json> <draft.json>` writes the combined file from a
  stored draft with the editors' own code, so an export does not need the browser's Download.
- Tests: `editorsync_test.go` (node: file round trip, merge laws, two devices, reset, republish,
  sanitising, migration), `editorsync_browser_test.go` (the browser layer with simulated tabs and
  devices against the real store behind a real http server, the store's python unit tests, the
  CLI).
