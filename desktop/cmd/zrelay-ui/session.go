package main

import "time"

// The engine names most phases. The window adds the rest.
const (
	phaseIdle       = "idle"
	phasePairing    = "pairing"
	phaseInvalid    = "invalid"
	phaseSearching  = "searching"
	phaseApproval   = "approval"
	phaseConnecting = "connecting"
	phaseTunnel     = "tunnel"
	phaseBrowser    = "browser"
	phaseLost       = "disconnected"
	phaseError      = "error"
	phaseFatal      = "fatal"
	phaseStopping   = "stopping"
	phaseMissing    = "missing"
	phaseFailed     = "failed"
	phaseExited     = "exited"
)

const (
	// The engine sends no event for a phone that it cannot find, and it says
	// a reason once.
	searchPatience = 15 * time.Second
	retryPatience  = 20 * time.Second
	// Statistics come every 3 seconds. Three of them fit into this time.
	statsPatience = 9 * time.Second
	// Traffic from open connections tells about the Internet for this long.
	trafficPatience = 30 * time.Second
	promptPatience  = 10 * time.Second
	// The engine needs up to 20 seconds to end a tunnel and as many for its
	// helper.
	quitPatience = 45 * time.Second
	slowReply    = 200 * time.Millisecond
	// Bytes per second. Bare acknowledgements stay far below it.
	trafficRate = 1000
)

// prompt says whether Windows asks for permission on the way to a connection.
type prompt int

const (
	promptMaybe prompt = iota // The phone may share with a browser only.
	promptAhead
	promptNone // The engine has the permission until it names a reason that ends it.
)

// session turns engine events into the facts that the window shows. It has no
// clock, process or window of its own.
type session struct {
	phase, detail string
	since         time.Time // start of the phase

	running, quitting bool
	malformed         bool // the code was rejected here, not by the engine
	entered           bool // looking for the phone of a code just entered
	browser           bool // the last connection was browser-only
	prompt            prompt

	connected time.Time // a connection works since then
	lost      time.Time // one that worked ended then, and none has since
	failing   time.Time // the engine tries in vain since then

	stats    linkStats
	statsAt  time.Time
	replied  time.Time
	misses   int
	measured bool // down and up are known
	down, up float64
	traffic  time.Time
}

func (s *session) enter(phase, detail string, now time.Time) {
	if phase != s.phase {
		s.since = now
	}
	s.phase, s.detail = phase, detail
}

func (s *session) begin(now time.Time) {
	*s = session{running: true}
	s.enter(phaseSearching, "", now)
}

// ending is true when the engine takes no more commands.
func (s *session) ending() bool { return s.phase == phaseStopping || s.phase == phaseFatal }

func (s *session) event(e status, now time.Time) {
	if s.ending() && e.state != phaseFatal {
		return
	}
	if e.state == "linkstats" {
		s.record(e.detail, now)
		return
	}
	if s.phase == phaseTunnel || s.phase == phaseBrowser {
		s.lost = now
	}
	why := explain(e.detail)
	if e.state == phaseLost && why.retried {
		e.state = phaseError // It does not pass before somebody acts.
	}
	failing := time.Time{}
	switch e.state {
	case phaseTunnel:
		*s = session{running: s.running, phase: s.phase, since: s.since, prompt: promptNone, connected: now}
	case phaseBrowser:
		ahead := promptMaybe
		if s.prompt == promptNone {
			ahead = promptNone // The permission outlives a browser session.
		}
		*s = session{running: s.running, phase: s.phase, since: s.since, prompt: ahead, browser: true, connected: now}
	case phasePairing, phaseInvalid:
		s.lost, s.malformed, s.entered, s.prompt = time.Time{}, false, false, promptMaybe
	case phaseApproval:
		s.entered = false
		if s.prompt == promptMaybe {
			s.prompt = promptAhead // Only All apps asks the phone first.
		}
	case phaseConnecting:
		s.entered, failing = false, s.failing
	case phaseLost:
		s.entered, failing = false, s.failing
		if why.helper {
			s.prompt = promptNone
		}
	case phaseError:
		s.entered = false
		switch {
		case why.retried:
			failing = s.failing
			if why.helper {
				s.prompt = promptNone
			}
		case why.helper || why.again != (words{}):
			s.prompt = promptAhead // The engine has given up what it does by itself with the permission.
		}
	}
	if (e.state == phaseLost || why.retried) && failing.IsZero() {
		failing = now
	}
	s.failing = failing
	s.enter(e.state, e.detail, now)
}

// code notes what was typed. An empty one never reaches the engine.
func (s *session) code(code string, now time.Time) {
	if code == "" {
		s.enter(phaseInvalid, "", now)
		s.malformed = true
		return
	}
	s.enter(phaseSearching, "", now)
	s.entered = true
}

// keepsCode is true while a typed code may still need a correction.
func (s *session) keepsCode() bool {
	return s.phase == phasePairing || s.phase == phaseInvalid || s.phase == phaseSearching && s.entered
}

func (s *session) retry(now time.Time) {
	s.event(status{phaseSearching, ""}, now)
	s.since = now
}

func (s *session) stop(now time.Time) { s.enter(phaseStopping, "", now) }

// overdue is true when the engine should have ended long ago. The window need
// not wait for it then.
func (s *session) overdue(now time.Time) bool {
	return s.phase == phaseStopping && now.Sub(s.since) >= quitPatience
}

// end takes the last event of the engine. It reports whether the window
// should close too. A failure stays visible, also when the app was told to
// quit.
func (s *session) end(how string, now time.Time) (quit bool) {
	quit = s.quitting && s.phase == phaseStopping && how != phaseFailed
	s.running, s.quitting = false, false
	switch {
	case s.phase == phaseFatal:
	case s.phase == phaseStopping && how != phaseFailed:
		*s = session{}
		s.enter(phaseIdle, "", now)
	case how == phaseMissing:
		s.enter(phaseMissing, "", now)
	default:
		s.enter(phaseFailed, "", now)
	}
	return quit
}

func (s *session) record(detail string, now time.Time) {
	v, ok := parseStats(detail)
	if !ok || s.phase != phaseTunnel {
		return
	}
	passed := now.Sub(s.statsAt)
	s.measured = !s.statsAt.IsZero() && passed > 0 && passed <= statsPatience && v.Up >= s.stats.Up && v.Down >= s.stats.Down
	if s.measured {
		s.down = float64(v.Down-s.stats.Down) / passed.Seconds()
		s.up = float64(v.Up-s.stats.Up) / passed.Seconds()
		if v.TCP > v.Pending && s.down >= trafficRate {
			s.traffic = now
		}
	}
	if v.PhoneUs == 0 {
		s.misses++
	} else {
		s.misses, s.replied = 0, now
	}
	s.stats, s.statsAt = v, now
}

// silence is the time without statistics from a tunnel.
func (s *session) silence(now time.Time) time.Duration {
	if s.statsAt.IsZero() {
		return now.Sub(s.connected)
	}
	return now.Sub(s.statsAt)
}

// late is true when the engine has tried by itself for a while.
func (s *session) late(now time.Time) bool {
	if s.failing.IsZero() {
		return now.Sub(s.since) >= retryPatience
	}
	return now.Sub(s.failing) >= retryPatience
}
