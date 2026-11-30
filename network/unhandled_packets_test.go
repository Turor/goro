package network

import "testing"

func TestLogUnhandledPacketOnce(t *testing.T) {
	ResetUnhandledPacketLog()
	SetLogUnhandledPackets(true, false)
	t.Cleanup(func() {
		SetLogUnhandledPackets(false, false)
		ResetUnhandledPacketLog()
	})

	LogUnhandledPacket(0x0AE5, 82)
	LogUnhandledPacket(0x0AE5, 82)
	LogUnhandledPacket(0x0B7B, 40)

	if _, ok := unhandledPacketSeen.Load(uint16(0x0AE5)); !ok {
		t.Fatal("expected 0x0AE5 to be recorded")
	}
	if _, ok := unhandledPacketSeen.Load(uint16(0x0B7B)); !ok {
		t.Fatal("expected 0x0B7B to be recorded")
	}
}

func TestLogUnhandledPacketDisabled(t *testing.T) {
	ResetUnhandledPacketLog()
	SetLogUnhandledPackets(false, false)
	t.Cleanup(func() {
		ResetUnhandledPacketLog()
	})
	LogUnhandledPacket(0x0AE5, 10)
	if _, ok := unhandledPacketSeen.Load(uint16(0x0AE5)); ok {
		t.Fatal("disabled logger should not record ids")
	}
}
