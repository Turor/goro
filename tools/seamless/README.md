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

`plan` writes `plan-report.md`/`.json` (per entry: offset source, anchors,
gap, regions in local cells, estimate; before/after metrics; loops the links
close; remaining corner loops; new overlaps), the full scan outputs for the
planned layout in `<out>/plan/`, and one close-up per `focus` entry
(`focus-<name>.png`: red = walkable cells claimed by two maps that are not
neighbours, magenta = crossings whose loop does not close, orange = plan
links and their regions). A link with `search` also gets `focus-<name>-best.png`.

## 3D pilot viewer (`viewer/`)

A Godot 4.3 project (GL Compatibility, so it also exports to the web).
`plan -export viewer/data` writes `index.json` plus one heightfield per
placed map (`maps/<name>.swm`: `SWM1`, u16 w, h, step, int16 heights x4,
walkable bytes). Groups that are not connected are laid side by side.

Open `viewer/project.godot` in Godot 4.3 and run it, or export the `Linux`
preset (`godot --headless --path viewer --export-release Linux build-linux/goro-seamless-viewer.x86_64`,
one self-contained binary) or the `Web` preset
(`godot --headless --path viewer --export-release Web build-web/index.html`).
`index.json` carries height presets (solved offsets, raw terrain, and per
`height_offset` entry: the first map lowered by its world drop, the set
flattened to its neighbours, raw terrain with the per-map terrain drops); the
top drop-down or Z switches between them. New maps from `new_map` are pink.
Controls: WASD move, Q/E down/up, right mouse drag to look, wheel for speed,
Shift fast, V toggles 3x height, F toggles full detail. The jump list on the
left lists numbered seams (plan entries first, then crossings; `[!]` = the
crossing has issues) and the focus groups from `plan.yaml`.
`godot --path viewer -- --shots <dir>` renders one PNG per group (needs a
display; `xvfb-run` works), plus every height preset for groups whose name
ends in `-height`.
