package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

func unlearnSession(features uint32) *session.Session {
	return &session.Session{
		TuroranFeatures: features,
		Selected:        session.Character{Job: db.JobSwordman},
		Skills: session.Skills{Points: 1, List: []session.Skill{
			{ID: db.SkillSMBash, Level: 3, Upgradable: true},
		}},
	}
}

func TestSkillUnlearnNeedsTheServerAnnouncement(t *testing.T) {
	bash := session.Skill{ID: db.SkillSMBash, Level: 3}
	for _, features := range []uint32{0, network.TuroranFeatureItemMarks} {
		w := &SkillWindow{}
		w.confirmUnlearn(Context{Session: unlearnSession(features)}, bash)
		if w.Confirm.IsOpen() {
			t.Fatalf("features %#x: unlearn offered without the server announcing it", features)
		}
	}
	if !skillUnlearnSupported(unlearnSession(network.TuroranFeatureItemMarks | network.TuroranFeatureSkillUnlearn)) {
		t.Fatal("the skill unlearn bit is not recognised next to item marks")
	}
}

func TestSkillUnlearnConfirmSendsOnePacket(t *testing.T) {
	client, sink := connectedSkillClient(t)
	ctx := Context{Network: client, Session: unlearnSession(network.TuroranFeatureSkillUnlearn)}
	w := &SkillWindow{}
	bash := session.Skill{ID: db.SkillSMBash, Level: 3}

	w.pending = map[uint16]int{db.SkillSMBash: 1}
	w.confirmUnlearn(ctx, bash)
	if w.Confirm.IsOpen() {
		t.Fatal("unlearn offered on a skill with staged points")
	}
	w.pending = nil

	w.confirmUnlearn(ctx, bash)
	if !w.Confirm.IsOpen() {
		t.Fatal("no confirmation before unlearning")
	}
	if !strings.Contains(w.Confirm.message, "Lv 3 to Lv 2") {
		t.Fatalf("confirmation = %q, want the level change", w.Confirm.message)
	}
	w.Confirm.Confirm(ctx)
	want := network.BuildSkillUnlearnPacket(db.SkillSMBash)
	deadline := time.Now().Add(2 * time.Second)
	for len(sink.bytes()) < len(want) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := sink.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("sent % x, want % x", got, want)
	}
}

func TestSkillUnlearnCancelSendsNothing(t *testing.T) {
	client, sink := connectedSkillClient(t)
	ctx := Context{Network: client, Session: unlearnSession(network.TuroranFeatureSkillUnlearn)}
	w := &SkillWindow{}
	w.confirmUnlearn(ctx, session.Skill{ID: db.SkillSMBash, Level: 3})
	w.Confirm.Cancel(ctx)
	time.Sleep(50 * time.Millisecond)
	if got := sink.bytes(); len(got) != 0 {
		t.Fatalf("cancel sent % x", got)
	}
}

func TestSkillUnlearnResultMessages(t *testing.T) {
	w := &SkillWindow{}
	ctx := Context{Session: unlearnSession(network.TuroranFeatureSkillUnlearn)}
	for _, tc := range []struct {
		result network.SkillUnlearnResult
		want   string
	}{
		{network.SkillUnlearnResult{SkillID: db.SkillSMBash, Result: network.SkillUnlearnOK, Level: 2}, "now Lv 2. 1 skill point refunded"},
		{network.SkillUnlearnResult{SkillID: db.SkillSMBash, Result: network.SkillUnlearnRequired, Level: 5, Blocker: db.SkillSMMagnum}, "needs it at Lv 5"},
		{network.SkillUnlearnResult{SkillID: db.SkillNVBasic, Result: network.SkillUnlearnNotAllowed}, "cannot be unlearned"},
		{network.SkillUnlearnResult{Result: network.SkillUnlearnDisabled}, "turned off"},
		{network.SkillUnlearnResult{Result: network.SkillUnlearnBusy}, "right now"},
	} {
		if got := w.UnlearnResultMessage(ctx, tc.result); !strings.Contains(got, tc.want) {
			t.Errorf("result %d = %q, want it to contain %q", tc.result.Result, got, tc.want)
		}
	}
}
