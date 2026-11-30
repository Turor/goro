package session

import (
	"testing"
	"time"
)

func TestSkillCooldownLifecycle(t *testing.T) {
	now := time.Unix(1000, 0)
	var s Skills
	s.SetCooldown(28, 10*time.Second, 4*time.Second, now)
	rem, total, ok := s.Cooldown(28, now.Add(time.Second))
	if !ok || rem != 3*time.Second || total != 10*time.Second {
		t.Fatalf("cooldown = %v %v %v", rem, total, ok)
	}
	if !s.ActiveCooldowns(now) {
		t.Fatal("expected active cooldown")
	}
	if _, _, ok := s.Cooldown(28, now.Add(4*time.Second)); ok {
		t.Fatal("cooldown should have expired")
	}
	s.PruneCooldowns(now.Add(5 * time.Second))
	if len(s.Cooldowns) != 0 {
		t.Fatalf("prune left %v", s.Cooldowns)
	}
	s.SetCooldown(28, 0, 2*time.Second, now)
	if _, total, _ := s.Cooldown(28, now); total != 2*time.Second {
		t.Fatalf("total should grow to remaining, got %v", total)
	}
	s.SetCooldown(28, 0, 0, now)
	if _, _, ok := s.Cooldown(28, now); ok {
		t.Fatal("zero delay should clear")
	}
}
