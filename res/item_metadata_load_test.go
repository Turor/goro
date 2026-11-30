package res

import (
	"sync"
	"testing"
	"time"
)

func TestStartItemMetadataLoadIsSafeAndOnce(t *testing.T) {
	manager := &Manager{Root: t.TempDir()}
	manager.StartItemMetadataLoad()
	// Lookups may run while the background parse is in flight.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = manager.ItemDisplayName(501, true)
			_, _ = manager.ItemResourceName(512, true)
		}()
	}
	wg.Wait()
	if !manager.itemMetadataLoaded {
		t.Fatal("expected item metadata to be loaded after lookups")
	}
	// A second start must not clear already-published data.
	name, _ := manager.ItemDisplayName(909, true)
	manager.StartItemMetadataLoad()
	time.Sleep(20 * time.Millisecond)
	if got, _ := manager.ItemDisplayName(909, true); got != name {
		t.Fatalf("second start changed display name %q -> %q", name, got)
	}
}
