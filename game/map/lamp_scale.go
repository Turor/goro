package maps

import (
	"path"
	"strings"

	"github.com/kivutar/goro/res"
)

// mapLampScales tones down the RSW point lights of maps that use them as
// dense decorative fill rather than as lamps. In Classic those lights only
// add the faint baked glow of the GND lightmap; at the Korangar intensity
// they light every bright surface to full albedo. Comodo (393 lights over
// pale sand around a purple dusk sun) washed out to about 1.5x its Classic
// brightness by day and ran hot at night.
//
// A general rule did not single these maps out: the baked lightmap glow is
// about 0.17 of the Korangar point-light sum on every map with lights, and
// light-density measures rank the sewers (already darker than Classic) above
// Comodo. So the scale is per map; maps not listed keep full-strength lamps.
var mapLampScales = map[string]float32{
	"comodo": comodoLampScale,
}

const comodoLampScale = 0.1

// mapLampScale returns the point-light scale for the map the RSW belongs to.
func mapLampScale(rsw *res.RSW) float32 {
	if rsw == nil {
		return 1
	}
	if scale, ok := mapLampScales[rswMapName(rsw)]; ok {
		return scale
	}
	return 1
}

// rswMapName is the map name from the RSW's ground file (data\comodo.gnd).
func rswMapName(rsw *res.RSW) string {
	name := strings.ToLower(strings.ReplaceAll(rsw.Files.GND, "\\", "/"))
	return strings.TrimSuffix(path.Base(name), ".gnd")
}
