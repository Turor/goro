package game

import (
	"time"

	"github.com/kivutar/goro/client"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/render"
	"github.com/kivutar/goro/res"
)

func (m *WorldMode) applySpecialPopup(ctx client.Context, popup network.SpecialPopup, now time.Time) {
	if popup.ID == 0 {
		m.ui.specialPopup.Clear()
		return
	}
	var texture *render.Image
	if !ctx.Config.Headless {
		texture = loadSpecialPopupTexture(ctx.Resources, popup.ID)
	}
	m.ui.specialPopup.Show(popup.ID, texture, now)
}

func loadSpecialPopupTexture(manager *res.Manager, id int32) *render.Image {
	if manager == nil || id <= 0 {
		return nil
	}
	candidates := res.SpecialPopupTextureCandidates(id)
	if len(candidates) == 0 {
		return nil
	}
	img, _, err := res.LoadTexture(manager, candidates)
	if err != nil || img == nil || res.IsMissingCheckerboard(img) {
		return nil
	}
	return render.NewImageFromImage(img)
}
