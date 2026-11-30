package maps

import (
	"math"
	"strings"
	"time"

	"github.com/kivutar/goro/audio"
	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/glog"
	"github.com/kivutar/goro/res"
)

func SoundLoadTasks(ctx client.Context) []func() {
	if ctx.Audio == nil || ctx.World == nil || ctx.World.RSW == nil {
		return nil
	}
	var tasks []func()
	for _, sound := range ctx.World.RSW.Sounds {
		if sound.Volume <= 0 {
			continue
		}
		tasks = append(tasks, func() {
			if err := ctx.Audio.PreloadSFX(sound.File); err != nil {
				glog.Debugf("preload map sound %s: %v", sound.File, err)
			}
		})
	}
	return tasks
}

// MapSoundPlayback lets the game layer report which files are already playing
// and follow the nearest emitter's volume and position.
type MapSoundPlayback struct {
	Playing func(file string) bool
	Update  func(file string, volume, x, y float64)
}

type mapSoundCandidate struct {
	index int
	sound res.RSWSound
	x, y  float64
	dist  float64
	due   bool
}

func (m *System) ProcessMapSounds(ctx client.Context, now time.Time, schedule func(time.Time, float64, float64, float64, ...string)) {
	m.ProcessMapSoundsWith(ctx, now, schedule, MapSoundPlayback{})
}

func (m *System) ProcessMapSoundsWith(ctx client.Context, now time.Time, schedule func(time.Time, float64, float64, float64, ...string), playback MapSoundPlayback) {
	if ctx.World == nil || ctx.World.RSW == nil || ctx.World.GND == nil || len(ctx.World.RSW.Sounds) == 0 {
		return
	}
	playerX, playerY := scene.ActorRenderPosition(ctx.World.Player, now)
	width := float64(ctx.World.GND.Width)
	height := float64(ctx.World.GND.Height)
	if m.MapSoundNext == nil {
		m.MapSoundNext = make(map[int]time.Time)
	}

	groups := map[string][]mapSoundCandidate{}
	for index, sound := range ctx.World.RSW.Sounds {
		if strings.TrimSpace(sound.File) == "" {
			continue
		}
		if sound.Volume <= 0 {
			continue
		}
		soundX := float64(sound.Position.X) + width
		soundY := float64(sound.Position.Z) + height
		maxDistance := float64(sound.Range)*0.2 + float64(sound.Height)
		dist := math.Hypot(soundX-playerX, soundY-playerY)
		if dist > maxDistance {
			continue
		}
		due := true
		if next := m.MapSoundNext[index]; !next.IsZero() && now.Before(next) {
			due = false
		}
		key := mapSoundFileKey(sound.File)
		groups[key] = append(groups[key], mapSoundCandidate{
			index: index,
			sound: sound,
			x:     soundX,
			y:     soundY,
			dist:  dist,
			due:   due,
		})
	}

	handled := map[string]struct{}{}
	for key, emitters := range groups {
		nearest, ok := nearestMapSound(emitters)
		if !ok {
			continue
		}
		handled[key] = struct{}{}
		playing := playback.Playing != nil && playback.Playing(nearest.sound.File)
		if playing {
			if playback.Update != nil {
				playback.Update(nearest.sound.File, float64(nearest.sound.Volume), nearest.x, nearest.y)
			}
			continue
		}
		if !hasDueMapSound(emitters) {
			continue
		}
		if schedule != nil {
			schedule(now, float64(nearest.sound.Volume), nearest.x, nearest.y, nearest.sound.File)
		}
		advanceDueMapSounds(m, now, emitters)
	}
	if playback.Update == nil || playback.Playing == nil {
		return
	}
	seen := map[string]struct{}{}
	for _, sound := range ctx.World.RSW.Sounds {
		key := mapSoundFileKey(sound.File)
		if key == "" {
			continue
		}
		if _, ok := handled[key]; ok {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if !playback.Playing(sound.File) {
			continue
		}
		seen[key] = struct{}{}
		playback.Update(sound.File, 0, playerX, playerY)
	}
}

func nearestMapSound(emitters []mapSoundCandidate) (mapSoundCandidate, bool) {
	best := mapSoundCandidate{}
	found := false
	for _, emitter := range emitters {
		if !found || emitter.dist < best.dist {
			best = emitter
			found = true
		}
	}
	return best, found
}

func hasDueMapSound(emitters []mapSoundCandidate) bool {
	for _, emitter := range emitters {
		if emitter.due {
			return true
		}
	}
	return false
}

func advanceDueMapSounds(m *System, now time.Time, emitters []mapSoundCandidate) {
	for _, emitter := range emitters {
		if !emitter.due {
			continue
		}
		delay := time.Duration(float64(time.Second) * float64(emitter.sound.Cycle))
		if delay < 100*time.Millisecond {
			delay = 100 * time.Millisecond
		}
		m.MapSoundNext[emitter.index] = now.Add(delay)
	}
}

func mapSoundFileKey(file string) string {
	return audio.SFXKey(file)
}
