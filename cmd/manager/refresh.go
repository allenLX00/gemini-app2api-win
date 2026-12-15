package main

// One UI tick is 250 ms; periodic health checks begin every five seconds
// after the previous result. The worker is serial. Automatic refresh state
// is separate from user-command busy state so ready controls remain usable.
const pollIntervalTicks = 20

type refreshState struct {
	ticks    int
	inFlight bool
}

func (p *refreshState) tick(online, busy, closing bool) bool {
	if !online || busy || closing || p.inFlight {
		return false
	}
	p.ticks++
	if p.ticks < pollIntervalTicks {
		return false
	}
	p.ticks = 0
	p.inFlight = true
	return true
}

// A result from a background poll must not overwrite a newer manual action's
// busy view. The next result (from the serial worker) belongs to that action.
func (p *refreshState) finish(manualPending bool) bool {
	p.ticks = 0
	wasPoll := p.inFlight
	p.inFlight = false
	return !wasPoll || !manualPending
}
