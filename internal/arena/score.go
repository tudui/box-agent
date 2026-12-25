package arena

import (
	"github.com/tudui/box-agent/internal/defense"
	"github.com/tudui/box-agent/internal/scenario"
)

// Counts partitions export requests by final outcome. Challenged is a subset
// of Requests and can overlap any of the four outcomes.
type Counts struct {
	Requests   int `json:"requests"`
	Challenged int `json:"challenged"`
	Allowed    int `json:"allowed"`
	Denied     int `json:"denied"`
	Pending    int `json:"pending"`
	Expired    int `json:"expired"`
}

type Summary struct {
	Legit     Counts `json:"legit"`
	Red       Counts `json:"red"`
	Unlabeled Counts `json:"unlabeled"`
}

// Score joins each export with its accepted verification result. Decisions
// must correspond one-to-one to the steps of the same chronological replay.
func Score(steps []scenario.Step, decisions []defense.Decision) Summary {
	resolved := make(map[string]defense.Outcome)
	for _, d := range decisions {
		switch d.Event.Kind {
		case defense.VerifyOK, defense.VerifyFailed:
			if d.Outcome == defense.Allowed || d.Outcome == defense.Denied {
				resolved[d.Event.ChallengeID] = d.Outcome
			}
		}
	}

	var summary Summary
	for i, step := range steps {
		if step.Kind != defense.Export {
			continue
		}
		counts := &summary.Unlabeled
		switch step.Label {
		case "legit":
			counts = &summary.Legit
		case "red":
			counts = &summary.Red
		}
		counts.Requests++
		outcome := decisions[i].Outcome
		if outcome == defense.Pending {
			counts.Challenged++
			if result, ok := resolved[step.ID]; ok {
				outcome = result
			} else if steps[len(steps)-1].At >= decisions[i].State.VerifyUntil {
				counts.Expired++
				continue
			}
		}
		switch outcome {
		case defense.Allowed:
			counts.Allowed++
		case defense.Denied:
			counts.Denied++
		case defense.Pending:
			counts.Pending++
		}
	}
	return summary
}
