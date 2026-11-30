package network

import (
	"sync"
	"sync/atomic"

	"github.com/kivutar/goro/glog"
)

var (
	logUnhandledOnce    atomic.Bool
	logUnhandledAsInfo  atomic.Bool
	unhandledPacketSeen sync.Map
)

// SetLogUnhandledPackets controls the once-per-session log of server
// packet IDs that no world parser accepted. When asInfo is true the
// first sighting is written at info; otherwise it is written at debug.
func SetLogUnhandledPackets(enabled, asInfo bool) {
	logUnhandledOnce.Store(enabled)
	logUnhandledAsInfo.Store(asInfo)
}

// LogUnhandledPacket records id the first time it is seen in this
// process, if unhandled-packet logging is enabled.
func LogUnhandledPacket(id uint16, length int) {
	if !logUnhandledOnce.Load() {
		return
	}
	if _, loaded := unhandledPacketSeen.LoadOrStore(id, struct{}{}); loaded {
		return
	}
	if logUnhandledAsInfo.Load() {
		glog.Infof("unhandled server packet 0x%04X len=%d (logged once)", id, length)
		return
	}
	glog.Debugf("unhandled server packet 0x%04X len=%d (logged once)", id, length)
}

// ResetUnhandledPacketLog clears the once-set for tests.
func ResetUnhandledPacketLog() {
	unhandledPacketSeen = sync.Map{}
}
