package defense

// Durations are simulation seconds. All intervals are half-open [start, end).
const (
	watchSeconds  = 120
	verifySeconds = 30
	pauseSeconds  = 60
)

// State belongs to one session. A challenge ID is the original export event ID.
// IDs correlate synthetic events, they are never authentication credentials.
type State struct {
	DecoyID     string `json:"decoy_id,omitempty"`
	WatchUntil  int64  `json:"watch_until,omitempty"`
	PendingID   string `json:"pending_id,omitempty"`
	VerifyUntil int64  `json:"verify_until,omitempty"`
	PausedUntil int64  `json:"paused_until,omitempty"`
}

func (s *State) expire(at int64) {
	if at >= s.WatchUntil {
		s.DecoyID, s.WatchUntil = "", 0
	}
	if at >= s.VerifyUntil {
		s.PendingID, s.VerifyUntil = "", 0
	}
	if at >= s.PausedUntil {
		s.PausedUntil = 0
	}
}

func (s State) matches(e Event) bool {
	return s.PendingID != "" && s.PendingID == e.ChallengeID
}

type Outcome string

const (
	Observed Outcome = "observed"
	Allowed  Outcome = "allowed"
	Pending  Outcome = "pending"
	Denied   Outcome = "denied"
	Ignored  Outcome = "ignored"
)

// Decision records both the original proposal and what the simulator did.
// State is the post-event snapshot of the affected session.
type Decision struct {
	Event     Event   `json:"event"`
	Proposed  Action  `json:"proposed"`
	Applied   Action  `json:"applied"`
	Rejection string  `json:"rejection,omitempty"`
	Outcome   Outcome `json:"outcome"`
	Reason    string  `json:"reason"`
	State     State   `json:"state"`
}

type Engine struct {
	plan     Planner
	sessions map[string]State
}

func New(plan Planner) *Engine {
	return &Engine{plan: plan, sessions: make(map[string]State)}
}

// Handle processes one validated event in scenario order. The simulated gateway
// applies existing controls even if the planner proposes no further action.
func (b *Engine) Handle(e Event) Decision {
	s := b.sessions[e.Session]
	s.expire(e.At)
	proposal := b.plan(e, s)
	d := Decision{Event: e, Proposed: proposal, Applied: proposal}
	if reason := authorize(e, s, proposal); reason != "" {
		d.Applied, d.Rejection = Observe, reason
	}

	d.Outcome, d.Reason = s.apply(e, d.Applied)
	d.State = s
	if s == (State{}) {
		delete(b.sessions, e.Session)
	} else {
		b.sessions[e.Session] = s
	}
	return d
}

func (s *State) apply(e Event, action Action) (Outcome, string) {
	switch e.Kind {
	case DecoyTouch:
		if s.DecoyID != "" || s.PendingID != "" || s.PausedUntil != 0 {
			return Observed, "already_tracking"
		}
		s.DecoyID, s.WatchUntil = e.ID, e.At+watchSeconds
		return Observed, "decoy_touched"
	case Read:
		return Allowed, "read_unaffected"
	case Export:
		switch {
		case s.PausedUntil != 0:
			return Denied, "exports_paused"
		case s.PendingID != "":
			return Denied, "verification_pending"
		case action == Challenge:
			s.PendingID, s.VerifyUntil = e.ID, e.At+verifySeconds
			return Pending, "recent_decoy_touch"
		default:
			return Allowed, "no_extra_control"
		}
	case VerifyOK, VerifyFailed:
		if !s.matches(e) {
			return Ignored, "no_matching_challenge"
		}
		s.PendingID, s.VerifyUntil = "", 0
		if e.Kind == VerifyOK {
			s.DecoyID, s.WatchUntil = "", 0
			return Allowed, "verification_passed"
		}
		if action == PauseExport {
			s.PausedUntil = e.At + pauseSeconds
		}
		return Denied, "verification_failed"
	default:
		return Ignored, "unknown_event"
	}
}
