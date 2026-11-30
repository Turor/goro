package ui

import "testing"

func TestVNPortraitWorldDirectionsProduceCameraFacingACTSlots(t *testing.T) {
	player, npc := VNPortraitFacing()
	if player != 5 || npc != 3 {
		t.Fatalf("VN facing world directions = %d and %d, want 5 (player) and 3 (NPC)", player, npc)
	}
	if player != vnFacingRight || npc != vnFacingLeft {
		t.Fatalf("VNPortraitFacing() = %d, %d, want the theme tokens %d, %d", player, npc, vnFacingRight, vnFacingLeft)
	}
}
