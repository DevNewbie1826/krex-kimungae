package ws

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestGlobalClockAdvancesForRemainingClientAfterExtraStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		StopGlobalClock()
		first := NewBaseWsClient("ws://example.invalid")
		second := NewBaseWsClient("ws://example.invalid")
		t.Cleanup(func() {
			if err := first.Disconnect(); err != nil {
				t.Errorf("first Disconnect: %v", err)
			}
			if err := second.Disconnect(); err != nil {
				t.Errorf("second Disconnect: %v", err)
			}
		})
		synctest.Wait()

		if err := first.Disconnect(); err != nil {
			t.Fatalf("first Disconnect: %v", err)
		}
		synctest.Wait()
		before := GetNow()
		timer := time.NewTimer(150 * time.Millisecond)
		defer timer.Stop()
		<-timer.C
		synctest.Wait()
		if after := GetNow(); after <= before {
			t.Fatalf("clock stopped with a live client: before=%d, after=%d", before, after)
		}
	})
}

func TestGlobalClockRefCount(t *testing.T) {
	clockMu.Lock()
	refs, running := clockRefs, globalCancel != nil
	clockMu.Unlock()
	if refs != 0 || running {
		t.Fatalf("previous clients leaked clock ownership: refs=%d, running=%v", refs, running)
	}

	owned := 0
	t.Cleanup(func() {
		for owned > 0 {
			StopGlobalClock()
			owned--
		}
	})
	StartGlobalClock()
	owned++
	clockMu.Lock()
	refs = clockRefs
	clockMu.Unlock()
	if refs != 1 {
		t.Fatalf("refs after first Start = %d, want 1", refs)
	}
	StartGlobalClock()
	owned++
	clockMu.Lock()
	refs = clockRefs
	clockMu.Unlock()
	if refs != 2 {
		t.Fatalf("refs after second Start = %d, want 2", refs)
	}

	StopGlobalClock()
	owned--
	clockMu.Lock()
	refs, running = clockRefs, globalCancel != nil
	clockMu.Unlock()
	if refs != 1 || !running {
		t.Fatalf("clock must keep running for one owner: refs=%d, running=%v", refs, running)
	}
	StopGlobalClock()
	owned--
	clockMu.Lock()
	refs, running = clockRefs, globalCancel != nil
	clockMu.Unlock()
	if refs != 0 || running {
		t.Fatalf("last owner must stop the clock: refs=%d, running=%v", refs, running)
	}
	if GetNow() <= 0 {
		t.Fatal("GetNow must return a positive reading")
	}
}

func TestHeartbeatTimeoutUsesMonotonicElapsed(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	first := GetNow()
	if second := GetNow(); second < first {
		t.Fatalf("clock moved backward: %d -> %d", first, second)
	}

	client.updateHeartbeat()
	last := client.lastHeartbeat.Load()
	if last <= 0 {
		t.Fatal("lastHeartbeat must be set after updateHeartbeat")
	}

	if client.isHeartbeatTimedOut(last, 90*time.Second) {
		t.Fatal("no elapsed time must not time out")
	}
	if !client.isHeartbeatTimedOut(last+int64(91*time.Second), 90*time.Second) {
		t.Fatal("elapsed time beyond the timeout must time out")
	}
	if client.isHeartbeatTimedOut(last-int64(time.Hour), 90*time.Second) {
		t.Fatal("negative elapsed time must not time out")
	}
}
