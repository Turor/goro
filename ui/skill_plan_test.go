package ui

import (
	"context"
	"encoding/binary"
	"maps"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kivutar/goro/db"
	"github.com/kivutar/goro/network"
	"github.com/kivutar/goro/session"
)

// A small tree: B needs A 3, C needs B 2 and A 5, D needs Q (a quest skill) 1.
func testPlanner(points int, owned map[uint16]int) skillPlanner {
	const a, b, c, d, q = 1, 2, 3, 4, 5
	reqs := map[uint16][]db.SkillRequirement{
		b: {{SkillID: a, Level: 3}},
		c: {{SkillID: b, Level: 2}, {SkillID: a, Level: 5}},
		d: {{SkillID: q, Level: 1}},
	}
	return skillPlanner{
		job:          0,
		owned:        owned,
		points:       points,
		maxLevel:     func(id uint16) int { return map[uint16]int{a: 10, b: 5, c: 3, d: 1, q: 1}[id] },
		isQuest:      func(id uint16) bool { return id == q },
		requirements: func(_ int, id uint16) []db.SkillRequirement { return reqs[id] },
	}
}

func TestSkillPlannerStagesMissingPrerequisitesTogether(t *testing.T) {
	p := testPlanner(20, map[uint16]int{1: 1, 2: 0, 3: 0})
	plan, ok := p.stage(nil, 3)
	if !ok {
		t.Fatal("stage refused a reachable skill")
	}
	// C +1, B up to 2 (+2), A up to 5 (+4).
	want := skillPlan{3: 1, 2: 2, 1: 5}
	if !maps.Equal(plan, want) {
		t.Fatalf("plan = %v, want %v", plan, want)
	}
	if got := p.cost(plan); got != 7 {
		t.Fatalf("cost = %d, want 7", got)
	}
}

func TestSkillPlannerRefusesWhatItCannotAfford(t *testing.T) {
	p := testPlanner(6, map[uint16]int{1: 1, 2: 0, 3: 0})
	if plan, ok := p.stage(nil, 3); ok {
		t.Fatalf("staged %v with 6 points, the chain needs 7", plan)
	}
	staged := skillPlan{1: 4}
	p = testPlanner(5, map[uint16]int{1: 1, 2: 0})
	if _, ok := p.stage(staged, 2); ok != true {
		t.Fatal("B should be affordable: A already staged to 4, needs 3")
	}
	if plan, _ := p.stage(staged, 2); !maps.Equal(plan, skillPlan{1: 4, 2: 1}) {
		t.Fatalf("plan = %v, want A 4 and B 1", plan)
	}
}

func TestSkillPlannerNeverMutatesItsInput(t *testing.T) {
	p := testPlanner(20, map[uint16]int{1: 1, 2: 0})
	in := skillPlan{1: 2}
	if _, ok := p.stage(in, 2); !ok {
		t.Fatal("stage failed")
	}
	if !maps.Equal(in, skillPlan{1: 2}) {
		t.Fatalf("input plan changed to %v", in)
	}
	if _, ok := p.unstage(in, 1); !ok || !maps.Equal(in, skillPlan{1: 2}) {
		t.Fatalf("unstage changed its input: %v", in)
	}
}

func TestSkillPlannerHonoursMaximumLevel(t *testing.T) {
	p := testPlanner(20, map[uint16]int{4: 1})
	if plan, ok := p.stage(nil, 4); ok {
		t.Fatalf("raised a level 1 skill past its maximum: %v", plan)
	}
	p = testPlanner(20, map[uint16]int{3: 2, 2: 5, 1: 10})
	if _, ok := p.stage(nil, 3); !ok {
		t.Fatal("C 2/3 should take a point")
	}
	p = testPlanner(20, map[uint16]int{3: 3, 2: 5, 1: 10})
	if _, ok := p.stage(nil, 3); ok {
		t.Fatal("C is at its maximum")
	}
	// A prerequisite whose maximum is below the needed level cannot be met.
	p = testPlanner(20, map[uint16]int{1: 1, 2: 0, 3: 0})
	p.maxLevel = func(id uint16) int {
		if id == 1 {
			return 4
		}
		return 10
	}
	if plan, ok := p.stage(nil, 3); ok {
		t.Fatalf("staged C although A cannot reach 5: %v", plan)
	}
}

func TestSkillPlannerQuestSkillsAreNotRaisedByPoints(t *testing.T) {
	// Q not learned: it cannot be staged and D, which needs it, is blocked.
	p := testPlanner(20, map[uint16]int{5: 0, 4: 0})
	if plan, ok := p.stage(nil, 5); ok {
		t.Fatalf("staged an unlearned quest skill: %v", plan)
	}
	if plan, ok := p.stage(nil, 4); ok {
		t.Fatalf("staged D without its quest prerequisite: %v", plan)
	}
	// Q learned: D can be staged and Q is not in the plan.
	p = testPlanner(20, map[uint16]int{5: 1, 4: 0})
	plan, ok := p.stage(nil, 4)
	if !ok || !maps.Equal(plan, skillPlan{4: 1}) {
		t.Fatalf("plan = %v, %v; want D only", plan, ok)
	}
	if _, ok := p.stage(nil, 5); ok {
		t.Fatal("a learned quest skill still cannot take points")
	}
}

func TestSkillPlannerSkipsSkillsTheServerNeverOffered(t *testing.T) {
	// 99 has no prerequisites and is not in the server's list: it is not in
	// this character's tree.
	p := testPlanner(20, map[uint16]int{})
	p.maxLevel = func(uint16) int { return 10 }
	if plan, ok := p.stage(nil, 99); ok {
		t.Fatalf("staged an unlisted root skill: %v", plan)
	}
	// B needs A: A is a root and must be offered.
	if plan, ok := p.stage(nil, 2); ok {
		t.Fatalf("staged B although its root A is unlisted: %v", plan)
	}
	p.owned[1] = 0
	if _, ok := p.stage(nil, 2); !ok {
		t.Fatal("B should stage once A is listed")
	}
}

func TestSkillPlannerSurvivesRequirementCycles(t *testing.T) {
	p := skillPlanner{
		points: 10,
		owned:  map[uint16]int{1: 0, 2: 0},
		requirements: func(_ int, id uint16) []db.SkillRequirement {
			return []db.SkillRequirement{{SkillID: 3 - id, Level: 1}}
		},
	}
	if plan, ok := p.stage(nil, 1); ok {
		t.Fatalf("staged through a cycle: %v", plan)
	}
}

func TestSkillPlannerUnstage(t *testing.T) {
	p := testPlanner(20, map[uint16]int{1: 1, 2: 0, 3: 0})
	plan, _ := p.stage(nil, 3) // C 1, B 2, A 5
	// A is needed at 5 by C: it cannot drop below 5 while C is staged.
	if _, ok := p.unstage(plan, 1); ok {
		t.Fatal("took a point off A although staged C needs 5")
	}
	// Taking C off first frees B and A by steps.
	plan, ok := p.unstage(plan, 3)
	if !ok || !maps.Equal(plan, skillPlan{2: 2, 1: 5}) {
		t.Fatalf("after removing C: %v, %v", plan, ok)
	}
	plan, ok = p.unstage(plan, 1)
	if !ok || plan[1] != 4 {
		t.Fatalf("A 5 -> 4 = %v, %v (B only needs A 3)", plan, ok)
	}
	// Removing the last staged level drops the entry.
	one := skillPlan{2: 1}
	if got, ok := p.unstage(one, 2); !ok || len(got) != 0 {
		t.Fatalf("unstage to owned = %v, %v; want empty plan", got, ok)
	}
	if _, ok := p.unstage(nil, 2); ok {
		t.Fatal("unstage with nothing staged succeeded")
	}
}

func TestSkillPlannerOrderPutsPrerequisitesFirst(t *testing.T) {
	p := testPlanner(20, map[uint16]int{1: 1, 2: 0, 3: 0})
	plan, _ := p.stage(nil, 3)
	order, ok := p.order(plan)
	if !ok {
		t.Fatal("order refused a valid plan")
	}
	want := []uint16{1, 1, 1, 1, 2, 2, 3} // A 1->5, B 0->2, C 0->1
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestSkillPlannerOrderRejectsStalePlans(t *testing.T) {
	p := testPlanner(20, map[uint16]int{1: 1, 2: 0, 3: 0})
	plan, _ := p.stage(nil, 3)
	short := testPlanner(3, map[uint16]int{1: 1, 2: 0, 3: 0})
	if _, ok := short.order(plan); ok {
		t.Fatal("ordered a plan that costs more than the points left")
	}
	if _, ok := p.order(skillPlan{3: 1}); ok {
		t.Fatal("ordered C without its prerequisites")
	}
	if _, ok := p.order(skillPlan{1: 11}); ok {
		t.Fatal("ordered a level past the maximum")
	}
}

// Fire Wall needs Sight 1 and Fire Ball 5, and Fire Ball needs Fire Bolt 4:
// one click on Fire Wall must stage the lot.
func TestSkillWindowStagesFireWallChainFromTheRealTree(t *testing.T) {
	ctx := Context{Session: &session.Session{
		Selected: session.Character{Job: db.JobMagician},
		Skills: session.Skills{Points: 10, List: []session.Skill{
			{ID: db.SkillMGFirebolt, Level: 1, Upgradable: true},
			{ID: db.SkillMGSight, Level: 0, Upgradable: true},
			{ID: db.SkillMGNapalmbeat, Level: 1, Upgradable: true},
		}},
	}}
	w := &SkillWindow{}
	if !w.stageSkillWithPrerequisites(ctx, db.SkillMGFirewall) {
		t.Fatal("Fire Wall was not staged with 10 points")
	}
	want := map[uint16]int{db.SkillMGFirebolt: 3, db.SkillMGFireball: 5, db.SkillMGSight: 1, db.SkillMGFirewall: 1}
	if !maps.Equal(w.pending, want) {
		t.Fatalf("pending = %v, want %v", w.pending, want)
	}
	if got := w.pendingCount(); got != 10 {
		t.Fatalf("pending count = %d, want 10", got)
	}
	if w.stageSkillWithPrerequisites(ctx, db.SkillMGFirewall) {
		t.Fatal("a second Fire Wall point fit although no points are left")
	}
	if !w.unstageSkill(ctx, db.SkillMGFirewall) {
		t.Fatal("could not take Fire Wall back")
	}
	if _, staged := w.pending[db.SkillMGFirewall]; staged {
		t.Fatal("Fire Wall is still staged")
	}
	if w.unstageSkill(ctx, db.SkillMGFireball) == false {
		t.Fatal("could not take a Fire Ball point back after Fire Wall left")
	}
}

type skillPacketSink struct {
	mu   sync.Mutex
	data []byte
}

func (s *skillPacketSink) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data...)
}

func connectedSkillClient(t *testing.T) (*network.Client, *skillPacketSink) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	sink := &skillPacketSink{}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 256)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			n, err := conn.Read(buf)
			if n > 0 {
				sink.mu.Lock()
				sink.data = append(sink.data, buf[:n]...)
				sink.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	client := network.NewClient(20250716, false)
	if err := client.Connect(context.Background(), "127.0.0.1", ln.Addr().(*net.TCPAddr).Port); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client, sink
}

// Apply sends CZ_UPGRADE_SKILLLEVEL (0x0112) once per staged level, the
// prerequisites first, and the window forgets the plan afterwards.
func TestSkillWindowApplySendsOneUpgradePacketPerLevelInOrder(t *testing.T) {
	client, sink := connectedSkillClient(t)
	ctx := Context{Network: client, Session: &session.Session{
		Selected: session.Character{Job: db.JobMagician},
		Skills: session.Skills{Points: 10, List: []session.Skill{
			{ID: db.SkillMGFirebolt, Level: 1, Upgradable: true},
			{ID: db.SkillMGSight, Level: 0, Upgradable: true},
		}},
	}}
	w := &SkillWindow{}
	if !w.stageSkillWithPrerequisites(ctx, db.SkillMGFirewall) {
		t.Fatal("Fire Wall was not staged")
	}
	w.confirmPending(ctx)
	var want []byte
	for _, id := range []uint16{
		db.SkillMGSight,
		db.SkillMGFirebolt, db.SkillMGFirebolt, db.SkillMGFirebolt,
		db.SkillMGFireball, db.SkillMGFireball, db.SkillMGFireball, db.SkillMGFireball, db.SkillMGFireball,
		db.SkillMGFirewall,
	} {
		want = append(want, network.BuildSkillLevelUpPacket(id)...)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(sink.bytes()) < len(want) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := sink.bytes()
	if len(got)%4 != 0 || len(got) != len(want) {
		t.Fatalf("sent %d bytes, want %d", len(got), len(want))
	}
	// The order is by prerequisite, not by click: compare each packet.
	for i := 0; i < len(want); i += 4 {
		if binary.LittleEndian.Uint16(got[i:]) != 0x0112 {
			t.Fatalf("packet %d opcode = %#x, want 0x0112", i/4, binary.LittleEndian.Uint16(got[i:]))
		}
	}
	level := map[uint16]int{db.SkillMGFirebolt: 1}
	need := map[uint16]map[uint16]int{
		db.SkillMGFireball: {db.SkillMGFirebolt: 4},
		db.SkillMGFirewall: {db.SkillMGSight: 1, db.SkillMGFireball: 5},
	}
	for i := 0; i < len(got); i += 4 {
		id := binary.LittleEndian.Uint16(got[i+2:])
		for required, minimum := range need[id] {
			if level[required] < minimum {
				t.Fatalf("packet %d raises %d before its prerequisite %d reached %d (is %d)", i/4, id, required, minimum, level[required])
			}
		}
		level[id]++
	}
	if len(w.pending) != 0 || len(w.pendingOrder) != 0 {
		t.Fatalf("plan survived Apply: %v", w.pending)
	}
}

func TestSkillWindowApplyDropsAPlanTheServerStateNoLongerAllows(t *testing.T) {
	client, sink := connectedSkillClient(t)
	ctx := Context{Network: client, Session: &session.Session{
		Selected: session.Character{Job: db.JobMagician},
		Skills: session.Skills{Points: 10, List: []session.Skill{
			{ID: db.SkillMGFirebolt, Level: 1, Upgradable: true},
			{ID: db.SkillMGSight, Level: 0, Upgradable: true},
		}},
	}}
	w := &SkillWindow{}
	w.stageSkillWithPrerequisites(ctx, db.SkillMGFirewall)
	ctx.Session.Skills.Points = 2 // points were spent elsewhere meanwhile
	w.confirmPending(ctx)
	time.Sleep(100 * time.Millisecond)
	if got := sink.bytes(); len(got) != 0 {
		t.Fatalf("sent %d bytes for a plan that no longer fits", len(got))
	}
	if len(w.pending) != 0 {
		t.Fatal("stale plan was kept")
	}
}
