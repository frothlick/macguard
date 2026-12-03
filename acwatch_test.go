package main

import (
	"testing"
	"time"
)

func TestACWatcher(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }

	var w acWatcher
	plugged := true
	reads := 0
	read := func() bool { reads++; return plugged }

	type want struct{ checked, ac, unplugged bool }
	step := func(name string, armed bool, now time.Time, exp want) {
		t.Helper()
		c, ac, u := w.step(armed, now, read)
		if (want{c, ac, u}) != exp {
			t.Fatalf("%s: got checked=%v ac=%v unplugged=%v, want %+v", name, c, ac, u, exp)
		}
	}

	step("disarmed reads nothing", false, at(0), want{})
	step("disarmed later reads nothing", false, at(time.Minute), want{})
	if reads != 0 {
		t.Fatalf("disarmed: %d reads, want 0", reads)
	}

	step("first reading after arming", true, at(61*time.Second), want{true, true, false})
	step("within interval", true, at(63*time.Second), want{})
	plugged = false
	step("unplugged while armed", true, at(66*time.Second), want{true, false, true})
	step("stays unplugged", true, at(71*time.Second), want{true, false, false})

	plugged = true
	step("plugged back in", true, at(76*time.Second), want{true, true, false})
	step("disarm", false, at(77*time.Second), want{})

	// Charger pulled while disarmed: the stored state is stale, arming must
	// not report it as an unplug.
	plugged = false
	step("arm after unplugging disarmed", true, at(78*time.Second), want{true, false, false})

	// Arming reads at once, even right after a reading of the previous arming.
	step("disarm again", false, at(79*time.Second), want{})
	step("rearm reads immediately", true, at(80*time.Second), want{true, false, false})

	if reads != 6 {
		t.Fatalf("reads = %d, want 6", reads)
	}
}

func TestBatteryStepUpdatesACDisplay(t *testing.T) {
	guard := &GuardState{}
	var w batteryWarner

	batteryStep(guard, &w, batteryState{Percent: 50, OnAC: true})
	if !guard.LastACState {
		t.Fatal("on AC: display not updated")
	}
	batteryStep(guard, &w, batteryState{Percent: -1})
	if !guard.LastACState {
		t.Fatal("unknown reading must not change the display")
	}
	batteryStep(guard, &w, batteryState{Percent: 50, OnAC: false})
	if guard.LastACState {
		t.Fatal("on battery: display not updated")
	}
}
