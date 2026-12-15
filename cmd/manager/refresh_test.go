package main

import "testing"

func TestSilentRefreshSchedule(t *testing.T) {
	var p refreshState
	for i := 0; i < pollIntervalTicks*3; i++ {
		if p.tick(false, false, false) || p.tick(true, true, false) || p.tick(true, false, true) {
			t.Fatal("poll should be suppressed")
		}
	}
	for i := 0; i < pollIntervalTicks-1; i++ {
		if p.tick(true, false, false) {
			t.Fatal("early poll")
		}
	}
	if !p.tick(true, false, false) || !p.inFlight {
		t.Fatal("poll not scheduled")
	}
	for i := 0; i < pollIntervalTicks*3; i++ {
		if p.tick(true, false, false) {
			t.Fatal("overlapping poll")
		}
	}
	if !p.finish(false) || p.inFlight || p.ticks != 0 {
		t.Fatal("poll completion not applied")
	}
	if p.tick(true, false, false) {
		t.Fatal("interval not reset")
	}
}

func TestManualActionQueuedBehindRefresh(t *testing.T) {
	p := refreshState{ticks: pollIntervalTicks - 1}
	if !p.tick(true, false, false) {
		t.Fatal("poll not scheduled")
	}
	if p.finish(true) {
		t.Fatal("stale poll overwrote pending manual operation")
	}
	if p.inFlight {
		t.Fatal("poll not cleared")
	}
	if p.tick(true, true, false) {
		t.Fatal("poll while manual task pending")
	}
	if !p.finish(true) {
		t.Fatal("manual result discarded")
	}
}
