package maps

import (
	"time"

	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

// WaterOpacityKorangar is the alpha Korangar uses for non-opaque water
// types (types 4 and 6 are fully opaque). Classic keeps 204/255.
const WaterOpacityKorangar = 144.0 / 255.0

// WaterTextureRepeat is the number of GND cells one water texture covers,
// as in Korangar's water_plane.rs: types 4 and 6 use 16, everything else 4.
func WaterTextureRepeat(waterType int32) float32 {
	if waterType == 4 || waterType == 6 {
		return 16
	}
	return 4
}

// WaterOpacity returns the surface alpha for a water type. enhanced uses
// Korangar's 144/255 (or 1 for types 4 and 6); Classic keeps 204/255 (or 1).
func WaterOpacity(waterType int32, enhanced bool) float32 {
	if waterType == 4 || waterType == 6 {
		return 1
	}
	if enhanced {
		return WaterOpacityKorangar
	}
	return 204.0 / 255.0
}

// WaterWaveUniforms maps RSW/GND wave parameters and the current time onto
// Korangar's WaterWaveUniforms (wave.slang). Phase is 60 Hz frames times
// WaveSpeed, in degrees; Frequency is WavePitch, in degrees per cell;
// RepeatRcp is 1/WaterTextureRepeat. A zero RepeatRcp means the Classic
// path (no shader waves).
func WaterWaveUniforms(water res.RSWWater, now time.Time) render.WaterWaveParams {
	repeat := WaterTextureRepeat(water.Type)
	frame := float32(now.UnixMilli()) * 60 / 1000
	return render.WaterWaveParams{
		PhaseShift: frame * water.WaveSpeed,
		Amplitude:  water.WaveHeight,
		Frequency:  water.WavePitch,
		RepeatRcp:  1 / repeat,
	}
}

// waterPlane is one drawable water surface, either the map-wide RSW/GND
// header or one cell of a 2025 GND 1.8/1.9 split-water grid.
type waterPlane struct {
	water          res.RSWWater
	x0, x1, y0, y1 int // inclusive cell bounds; x1 < x0 means the whole map
}

func (p waterPlane) covers(x, y int) bool {
	if p.x1 < p.x0 {
		return true
	}
	return x >= p.x0 && x <= p.x1 && y >= p.y0 && y <= p.y1
}

// mapWaterPlanes returns the water planes to draw. GND 1.8/1.9 split zones
// become one plane each; older maps have a single RSW or GND header plane.
func mapWaterPlanes(gnd *res.GND, rsw *res.RSW) []waterPlane {
	header, ok := mapWater(gnd, rsw)
	if !ok {
		return nil
	}
	if gnd == nil || !gnd.Water.Present || len(gnd.Water.Zones) == 0 {
		return []waterPlane{{water: header, x1: -1}}
	}
	sw, sh := int(gnd.Water.SplitWidth), int(gnd.Water.SplitHeight)
	if sw <= 0 || sh <= 0 {
		return []waterPlane{{water: header, x1: -1}}
	}
	planes := make([]waterPlane, 0, len(gnd.Water.Zones))
	for i, zone := range gnd.Water.Zones {
		x0, x1, y0, y1, ok := gndWaterZoneCells(gnd.Width, gnd.Height, sw, sh, i)
		if !ok {
			continue
		}
		planes = append(planes, waterPlane{
			water: zoneWater(header, zone),
			x0:    x0, x1: x1, y0: y0, y1: y1,
		})
	}
	if len(planes) == 0 {
		return []waterPlane{{water: header, x1: -1}}
	}
	return planes
}

func zoneWater(header res.RSWWater, zone res.GNDWaterZone) res.RSWWater {
	water := header
	water.Level = zone.Level
	if zone.Type != 0 {
		water.Type = zone.Type
	}
	// WaveHeight 0 is a real value (flat water). The other wave fields are
	// copied whenever the 1.9 record provided them; 1.8 zones already inherit
	// the header values at parse time.
	water.WaveHeight = zone.WaveHeight
	water.WaveSpeed = zone.WaveSpeed
	water.WavePitch = zone.WavePitch
	if zone.AnimSpeed != 0 {
		water.AnimSpeed = zone.AnimSpeed
	}
	return water
}

// gndWaterZoneCells returns the inclusive GND cell rectangle for split zone
// index, dividing the map into a SplitWidth × SplitHeight grid.
func gndWaterZoneCells(width, height, splitW, splitH, index int) (x0, x1, y0, y1 int, ok bool) {
	if width <= 0 || height <= 0 || splitW <= 0 || splitH <= 0 || index < 0 || index >= splitW*splitH {
		return 0, 0, 0, 0, false
	}
	zx := index % splitW
	zy := index / splitW
	x0 = zx * width / splitW
	x1 = (zx+1)*width/splitW - 1
	y0 = zy * height / splitH
	y1 = (zy+1)*height/splitH - 1
	if x1 < x0 || y1 < y0 {
		return 0, 0, 0, 0, false
	}
	return x0, x1, y0, y1, true
}
