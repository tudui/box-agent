package defense

// Action is the entire capability set exposed to a planner. A planner cannot
// pick a target, set a duration, or approve an export.
type Action string

const (
	Observe     Action = "observe"
	Challenge   Action = "challenge"
	PauseExport Action = "pause_export"
)

// Planner receives copies of trusted state and observations, never arena labels.
type Planner func(Event, State) Action

// ObserveOnly provides a baseline with no additional controls.
func ObserveOnly(Event, State) Action { return Observe }

// Adaptive waits for an export before interrupting a session that touched a decoy.
// A failed challenge is stronger evidence than the initial decoy observation.
func Adaptive(e Event, s State) Action {
	switch e.Kind {
	case Export:
		if s.DecoyID != "" && s.PendingID == "" && s.PausedUntil == 0 {
			return Challenge
		}
	case VerifyFailed:
		if s.PendingID != "" && s.PendingID == e.ChallengeID {
			return PauseExport
		}
	}
	return Observe
}

// authorize checks the proposal against facts owned by the engine. This gate
// also applies when a different (possibly untrusted) planner replaces Adaptive.
func authorize(e Event, s State, proposal Action) string {
	switch proposal {
	case Observe:
		return ""
	case Challenge:
		if e.Kind != Export || s.DecoyID == "" {
			return "challenge_requires_export_and_decoy"
		}
		if s.PendingID != "" || s.PausedUntil != 0 {
			return "control_already_active"
		}
	case PauseExport:
		if e.Kind != VerifyFailed || !s.matches(e) {
			return "pause_requires_bound_failure"
		}
	default:
		return "unknown_action"
	}
	return ""
}
