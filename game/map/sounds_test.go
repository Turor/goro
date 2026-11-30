package maps

import (
	"math"
	"testing"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/res"
	worldstate "github.com/kivutar/goro/world"
)

type scheduledMapSound struct {
	at     time.Time
	volume float64
	x, y   float64
	paths  []string
}

type updatedMapSound struct {
	file   string
	volume float64
	x, y   float64
}

func testMapWorld(playerX, playerY, width, height int, sounds []res.RSWSound) (*worldstate.World, client.Context) {
	world := worldstate.New()
	world.Player = worldstate.Actor{ID: 2000000, X: playerX, Y: playerY}
	world.GND = &res.GND{Width: width, Height: height}
	world.RSW = &res.RSW{Sounds: sounds}
	return world, client.Context{World: world}
}

func TestProcessMapSoundsDedupesSharedFileToNearestEmitter(t *testing.T) {
	now := time.Unix(20, 0)
	_, ctx := testMapWorld(110, 220, 100, 200, []res.RSWSound{
		{
			File:     "wav\\water.wav",
			Position: res.RSWVector3{X: 12, Z: 20},
			Volume:   1,
			Range:    50,
			Height:   20,
			Cycle:    2,
		},
		{
			File:     "WATER.WAV",
			Position: res.RSWVector3{X: 10, Z: 20},
			Volume:   0.4,
			Range:    50,
			Height:   20,
			Cycle:    2,
		},
		{
			File:     "birds.wav",
			Position: res.RSWVector3{X: 10, Z: 20},
			Volume:   0.8,
			Range:    50,
			Height:   20,
			Cycle:    2,
		},
	})
	var scheduled []scheduledMapSound
	sys := &System{}
	sys.ProcessMapSounds(ctx, now, func(at time.Time, volume, x, y float64, paths ...string) {
		scheduled = append(scheduled, scheduledMapSound{at: at, volume: volume, x: x, y: y, paths: append([]string(nil), paths...)})
	})
	if len(scheduled) != 2 {
		t.Fatalf("scheduled sounds = %+v, want one water voice and one birds voice", scheduled)
	}
	var water *scheduledMapSound
	var birds *scheduledMapSound
	for i := range scheduled {
		switch scheduled[i].paths[0] {
		case "WATER.WAV":
			water = &scheduled[i]
		case "water.wav":
			if water == nil {
				water = &scheduled[i]
			}
		case "birds.wav":
			birds = &scheduled[i]
		}
	}
	if water == nil || birds == nil {
		t.Fatalf("scheduled sounds = %+v, missing a file", scheduled)
	}
	if math.Abs(water.volume-0.4) > 0.0001 || water.x != 110 || water.y != 220 {
		t.Fatalf("water voice = %+v, want nearest emitter volume 0.4 at 110,220", *water)
	}
	if math.Abs(birds.volume-0.8) > 0.0001 {
		t.Fatalf("birds voice = %+v, want volume 0.8", *birds)
	}
	if _, ok := sys.MapSoundNext[0]; !ok {
		t.Fatal("farther water emitter cycle was not advanced")
	}
	if _, ok := sys.MapSoundNext[1]; !ok {
		t.Fatal("nearest water emitter cycle was not advanced")
	}
}

func TestProcessMapSoundsUpdatesNearestEmitterVolumeWhilePlaying(t *testing.T) {
	now := time.Unix(20, 0)
	world, ctx := testMapWorld(110, 220, 100, 200, []res.RSWSound{
		{
			File:     "water.wav",
			Position: res.RSWVector3{X: 10, Z: 20},
			Volume:   0.4,
			Range:    50,
			Height:   20,
			Cycle:    2,
		},
		{
			File:     "water.wav",
			Position: res.RSWVector3{X: 16, Z: 20},
			Volume:   1,
			Range:    50,
			Height:   20,
			Cycle:    2,
		},
	})
	sys := &System{}
	var scheduled int
	playing := false
	var updates []updatedMapSound
	playback := MapSoundPlayback{
		Playing: func(string) bool { return playing },
		Update: func(file string, volume, x, y float64) {
			updates = append(updates, updatedMapSound{file: file, volume: volume, x: x, y: y})
		},
	}
	sys.ProcessMapSoundsWith(ctx, now, func(time.Time, float64, float64, float64, ...string) {
		scheduled++
		playing = true
	}, playback)
	if scheduled != 1 {
		t.Fatalf("scheduled = %d, want 1", scheduled)
	}
	if len(updates) != 0 {
		t.Fatalf("updates during first start = %+v, want none", updates)
	}

	world.Player.X = 116
	world.Player.Y = 220
	sys.ProcessMapSoundsWith(ctx, now.Add(time.Second), func(time.Time, float64, float64, float64, ...string) {
		scheduled++
	}, playback)
	if scheduled != 1 {
		t.Fatalf("a second water voice was scheduled while the first was playing: %d", scheduled)
	}
	if len(updates) != 1 {
		t.Fatalf("updates = %+v, want one nearest-emitter update", updates)
	}
	if math.Abs(updates[0].volume-1) > 0.0001 || updates[0].x != 116 || updates[0].y != 220 {
		t.Fatalf("update = %+v, want nearer second emitter at 116,220 volume 1", updates[0])
	}
}

func TestProcessMapSoundsRetriggersAfterVoiceFinishes(t *testing.T) {
	now := time.Unix(20, 0)
	_, ctx := testMapWorld(110, 220, 100, 200, []res.RSWSound{
		{
			File:     "water.wav",
			Position: res.RSWVector3{X: 10, Z: 20},
			Volume:   1,
			Range:    50,
			Height:   20,
			Cycle:    0.1,
		},
	})
	sys := &System{}
	playing := false
	var scheduled int
	playback := MapSoundPlayback{
		Playing: func(string) bool { return playing },
	}
	sys.ProcessMapSoundsWith(ctx, now, func(time.Time, float64, float64, float64, ...string) {
		scheduled++
		playing = true
	}, playback)
	sys.ProcessMapSoundsWith(ctx, now.Add(100*time.Millisecond), func(time.Time, float64, float64, float64, ...string) {
		scheduled++
	}, playback)
	if scheduled != 1 {
		t.Fatalf("scheduled = %d while playing, want 1", scheduled)
	}
	playing = false
	sys.ProcessMapSoundsWith(ctx, now.Add(200*time.Millisecond), func(time.Time, float64, float64, float64, ...string) {
		scheduled++
	}, playback)
	if scheduled != 2 {
		t.Fatalf("scheduled = %d after finish, want 2 (re-trigger once the voice ends and the cycle elapses)", scheduled)
	}
}

func TestProcessMapSoundsSilencesVoiceWhenEmittersLeaveRange(t *testing.T) {
	now := time.Unix(20, 0)
	world, ctx := testMapWorld(110, 220, 100, 200, []res.RSWSound{
		{
			File:     "water.wav",
			Position: res.RSWVector3{X: 10, Z: 20},
			Volume:   1,
			Range:    5,
			Cycle:    2,
		},
	})
	sys := &System{}
	playing := true
	var updates []updatedMapSound
	world.Player.X = 200
	world.Player.Y = 200
	sys.ProcessMapSoundsWith(ctx, now, nil, MapSoundPlayback{
		Playing: func(string) bool { return playing },
		Update: func(file string, volume, x, y float64) {
			updates = append(updates, updatedMapSound{file: file, volume: volume, x: x, y: y})
		},
	})
	if len(updates) != 1 || updates[0].volume != 0 || updates[0].file != "water.wav" {
		t.Fatalf("out-of-range update = %+v, want volume 0 for water.wav", updates)
	}
}
