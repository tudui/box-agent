// Package defense models a session-scoped defense loop in simulated time.
package defense

import (
	"errors"
	"fmt"
	"regexp"
)

type Kind string

const (
	Read         Kind = "read"
	DecoyTouch   Kind = "decoy_touch"
	Export       Kind = "export"
	VerifyOK     Kind = "verify_ok"
	VerifyFailed Kind = "verify_failed"
)

// Event contains only observations. The arena keeps evaluation labels separate.
// At is elapsed seconds from the start of a scenario.
type Event struct {
	ID          string `json:"id"`
	At          int64  `json:"at"`
	Session     string `json:"session"`
	Kind        Kind   `json:"kind"`
	ChallengeID string `json:"challenge_id,omitempty"`
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)

func (e Event) Validate() error {
	if !identifier.MatchString(e.ID) || !identifier.MatchString(e.Session) {
		return errors.New("invalid id or session: use 1-64 ASCII letters, digits, dots, dashes or underscores, starting with a letter or digit")
	}
	// Bound the timeline so deadline arithmetic cannot overflow.
	if e.At < 0 || e.At > 1<<53-1 {
		return errors.New("at must be an integer in [0, 2^53-1]")
	}
	switch e.Kind {
	case Read, DecoyTouch, Export:
		if e.ChallengeID != "" {
			return errors.New("challenge_id is only valid for verification results")
		}
	case VerifyOK, VerifyFailed:
		if !identifier.MatchString(e.ChallengeID) {
			return errors.New("verification requires a valid challenge_id")
		}
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
	return nil
}
