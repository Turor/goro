package login

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/game/scene"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/session"
	gameui "github.com/kivutar/goro/ui"
)

// theme:ok protocol name length and hair style range
const (
	charCreateNameMinBytes = 4
	charCreateNameMaxBytes = 23
	charCreateMinHairStyle = 2
	charCreateMaxHairStyle = 23
)

type charCreateState struct {
	slot      int
	name      string
	stats     [6]uint8
	hairStyle int
	hairColor int
	direction int

	previewImage    image.Image
	previewImageKey charCreatePreviewKey
}

type charCreatePreviewKey struct {
	sex       byte
	hairStyle int
	hairColor int
}

const (
	createStatStr = iota
	createStatAgi
	createStatVit
	createStatInt
	createStatDex
	createStatLuk
	createStatCount
)

func (m *Screen) updateCharacterCreateInput(ctx client.Context) {
	m.showCharacterCreateWindow(ctx)
	if m.charCreateWindow != nil {
		m.charCreateWindow.Update(ctx)
		m.charCreateWindow.Publish(ctx)
	}
}

func (m *Screen) openCharacterCreate(ctx client.Context, slot int, now time.Time) {
	slot = clampCharacterSlot(slot, m.maxSlots)
	if _, occupied := characterBySlot(ctx.Session.Characters, slot); occupied {
		empty, ok := firstEmptyCharacterSlot(ctx.Session.Characters, m.maxSlots)
		if !ok {
			m.status = "no empty character slots"
			return
		}
		slot = empty
	}
	m.create = defaultCharCreateState(slot)
	m.charCreateWindow = nil
	m.status = "create a character"
	m.playConfirmSFX(ctx)
	m.startPhaseFade(loginPhaseCreate, now)
}

func defaultCharCreateState(slot int) charCreateState {
	return charCreateState{
		slot:      slot,
		stats:     [6]uint8{5, 5, 5, 5, 5, 5},
		hairStyle: 2,
		hairColor: 0,
		direction: charSelectPreviewDirection,
	}
}

func (m *Screen) cancelCharacterCreate(now time.Time) {
	m.create = charCreateState{}
	m.charCreateWindow = nil
	m.status = "select a character"
	m.startPhaseFade(loginPhaseCharacter, now)
}

func makeCharacterRequest(name string, create charCreateState, sex byte) network.MakeCharacter {
	return network.MakeCharacter{
		Name:      name,
		Str:       create.stats[createStatStr],
		Agi:       create.stats[createStatAgi],
		Vit:       create.stats[createStatVit],
		Int:       create.stats[createStatInt],
		Dex:       create.stats[createStatDex],
		Luk:       create.stats[createStatLuk],
		Slot:      uint8(create.slot),
		HairColor: uint16(create.hairColor),
		HairStyle: uint16(create.hairStyle),
		Job:       network.MakeCharJobNovice,
		Sex:       sex,
	}
}

func (m *Screen) submitCharacterCreate(ctx client.Context) {
	name := strings.TrimSpace(m.create.name)
	if name == "" {
		m.status = "enter a character name"
		return
	}
	if len([]byte(name)) < charCreateNameMinBytes {
		m.status = "name must be at least 4 characters"
		return
	}
	packet := makeCharacterRequest(name, m.create, ctx.Session.Sex)
	if err := ctx.Network.SendMakeCharacter(packet); err != nil {
		m.status = "create character failed: " + err.Error()
		return
	}
	m.playConfirmSFX(ctx)
	m.status = "creating character..."
}

func (m *Screen) changeCreateHairStyle(delta int) {
	m.create.hairStyle += delta
	if m.create.hairStyle < charCreateMinHairStyle {
		m.create.hairStyle = charCreateMaxHairStyle
	}
	if m.create.hairStyle > charCreateMaxHairStyle {
		m.create.hairStyle = charCreateMinHairStyle
	}

	m.create.previewImage = nil
}

func (m *Screen) changeCreateHairColor() {
	m.create.hairColor = (m.create.hairColor + 1) % 10

	m.create.previewImage = nil
}

func (m *Screen) showCharacterCreateWindow(ctx client.Context) {
	m.updateCharacterCreateWindow(ctx)
	if m.charCreateWindow != nil {
		m.charCreateWindow.Publish(ctx)
	}
}

func (m *Screen) updateCharacterCreateWindow(ctx client.Context) {
	if ctx.Config.Headless {
		return
	}
	opts := gameui.CharacterCreateWindowOptions{
		Name:    m.create.name,
		Stats:   m.create.stats,
		Preview: m.characterCreatePreviewImage(ctx),
	}
	callbacks := gameui.CharacterCreateWindowCallbacks{
		OnNameChange: func(value string) {
			m.create.name = appendCharacterNameInput("", value, charCreateNameMaxBytes)
		},
		OnSubmit: func() {
			m.submitCharacterCreate(ctx)
		},
		OnCancel: func() {
			m.cancelCharacterCreate(time.Now())
		},
		OnHairPrev: func() {
			m.changeCreateHairStyle(-1)
		},
		OnHairNext: func() {
			m.changeCreateHairStyle(1)
		},
		OnHairColor: func() {
			m.changeCreateHairColor()
		},
		OnStat: func(stat int) {
			if !bumpCreateStat(&m.create.stats, stat) {
				m.status = "stat limit reached"
			}
		},
	}
	if m.charCreateWindow == nil {
		m.charCreateWindow = gameui.NewCharacterCreateWindow(ctx, opts, callbacks)
		return
	}
	m.charCreateWindow.SetOptions(ctx, opts)
}

func (m *Screen) characterCreatePreviewImage(ctx client.Context) image.Image {
	previewW, previewH := gameui.CharacterCreatePreviewSize()
	key := charCreatePreviewKey{sex: ctx.Session.Sex, hairStyle: m.create.hairStyle, hairColor: m.create.hairColor}
	if m.create.previewImage != nil && m.create.previewImageKey == key {
		return m.create.previewImage
	}
	img := render.NewImage(previewW, previewH)
	var billboard *scene.Billboard
	if m.bindings.Preview != nil {
		character := session.Character{ID: 1, Name: m.create.name, Job: 0, Hair: int16(m.create.hairStyle), HairColor: uint8(m.create.hairColor)}
		billboard = m.bindings.Preview(ctx, character, m.create.direction)
	}
	if billboard == nil || billboard.Image == nil {
		m.create.previewImage = img.RGBA()
		m.create.previewImageKey = key
		return m.create.previewImage
	}
	scale := charCreatePreviewScale
	bounds := billboard.Image.Bounds()
	var opts render.DrawImageOptions
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(
		float64(previewW)/2-float64(bounds.Dx())*scale/2,
		float64(previewH)/2-float64(bounds.Dy())*scale/2,
	)
	opts.Filter = scene.SpriteDrawFilter()
	img.DrawImage(billboard.Image, &opts)
	m.create.previewImage = img.RGBA()
	m.create.previewImageKey = key
	return m.create.previewImage
}

func pairedCreateStat(stat int) int {
	switch stat {
	case createStatStr:
		return createStatInt
	case createStatInt:
		return createStatStr
	case createStatAgi:
		return createStatLuk
	case createStatLuk:
		return createStatAgi
	case createStatVit:
		return createStatDex
	case createStatDex:
		return createStatVit
	default:
		return -1
	}
}

func bumpCreateStat(stats *[createStatCount]uint8, stat int) bool {
	if stats == nil || stat < 0 || stat >= createStatCount {
		return false
	}
	pair := pairedCreateStat(stat)
	if pair < 0 || (*stats)[stat] >= 9 || (*stats)[pair] <= 1 {
		return false
	}
	(*stats)[stat]++
	(*stats)[pair]--
	return true
}

func appendCharacterNameInput(current, input string, maxBytes int) string {
	if maxBytes <= 0 {
		return current
	}
	out := current
	for _, r := range input {
		if r < 32 || r == 127 {
			continue
		}
		next := out + string(r)
		if len([]byte(next)) > maxBytes {
			break
		}
		out = next
	}
	return out
}

func describeMakeCharacterRefuse(code uint8) string {
	switch code {
	case 0:
		return "character name already exists"
	case 1:
		return "account is underaged"
	case 2:
		return "invalid character name"
	default:
		return fmt.Sprintf("character creation refused (%d)", code)
	}
}
