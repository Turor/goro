# tools/seamless

Analysis tooling for a loading-screen-free overworld. It reads a Hercules
NPC tree (warps) and the client GRFs (GAT/GND/RSW), and works out how the
overworld towns and fields can be stitched together so that the warp portals
between neighbouring maps sit on the same spot. It never writes to the
Hercules tree or to a GRF.

```
go run -tags nofakecgo ./tools/seamless scan -herc <hercules root> -data <client dir with DATA.INI> -out <dir>
go run -tags nofakecgo ./tools/seamless seam -herc <hercules root> -data <client dir> -a prontera -b prt_fild08 -out <dir>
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
   part; `-classes` overrides the guess.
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
