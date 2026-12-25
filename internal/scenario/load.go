// Package scenario reads scripted, time-ordered inputs for the local arena.
package scenario

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/tudui/box-agent/internal/defense"
)

const (
	maxLineBytes = 4096
	maxSteps     = 10000
)

// Step keeps the optional scoring label outside the defender's observation.
type Step struct {
	defense.Event
	Label string `json:"label,omitempty"`
}

// Load validates the whole scenario before any event is processed.
func Load(r io.Reader) ([]Step, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxLineBytes+2) // allow CRLF
	var steps []Step
	ids := make(map[string]bool)
	line := 0
	for scanner.Scan() {
		line++
		data := scanner.Bytes()
		if len(data) > maxLineBytes {
			return nil, fmt.Errorf("line %d: exceeds %d bytes", line, maxLineBytes)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		if len(steps) >= maxSteps {
			return nil, fmt.Errorf("line %d: exceeds %d events", line, maxSteps)
		}
		step, err := parseStep(data)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if ids[step.ID] {
			return nil, fmt.Errorf("line %d: duplicate id %q", line, step.ID)
		}
		if len(steps) > 0 && step.At < steps[len(steps)-1].At {
			return nil, fmt.Errorf("line %d: at must be nondecreasing", line)
		}
		ids[step.ID] = true
		steps = append(steps, step)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("line %d: %w", line+1, err)
	}
	if len(steps) == 0 {
		return nil, errors.New("scenario contains no events")
	}
	return steps, nil
}

// Read keys explicitly because struct decoding accepts duplicates and case variants.
func parseStep(data []byte) (Step, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return Step{}, errors.New("expected a JSON object")
	}
	var s Step
	fields := map[string]any{
		"id": &s.ID, "at": &s.At, "session": &s.Session,
		"kind": &s.Kind, "challenge_id": &s.ChallengeID, "label": &s.Label,
	}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return Step{}, err
		}
		key := token.(string) // JSON object keys are always strings.
		dst, ok := fields[key]
		if !ok {
			return Step{}, fmt.Errorf("unknown or duplicate field %q", key)
		}
		delete(fields, key)
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return Step{}, err
		}
		if bytes.Equal(raw, []byte("null")) || bytes.Equal(raw, []byte(`""`)) {
			return Step{}, fmt.Errorf("empty field %q", key)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return Step{}, fmt.Errorf("field %q: %w", key, err)
		}
	}
	if _, err := d.Token(); err != nil {
		return Step{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Step{}, errors.New("trailing data after object")
	}
	if _, missing := fields["at"]; missing {
		return Step{}, errors.New("missing field \"at\"")
	}
	if err := s.Event.Validate(); err != nil {
		return Step{}, err
	}
	if s.Label != "" && (s.Kind != defense.Export || (s.Label != "legit" && s.Label != "red")) {
		return Step{}, errors.New("label must be legit or red and is only valid on export")
	}
	return s, nil
}
