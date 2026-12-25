package arena

import (
	"testing"

	"github.com/tudui/box-agent/internal/defense"
	"github.com/tudui/box-agent/internal/scenario"
)

func TestScoreCountsEachExportOnce(t *testing.T) {
	var steps []scenario.Step
	var decisions []defense.Decision
	add := func(e defense.Event, label string, outcome defense.Outcome, until int64) {
		steps = append(steps, scenario.Step{Event: e, Label: label})
		decisions = append(decisions, defense.Decision{
			Event: e, Outcome: outcome, State: defense.State{VerifyUntil: until},
		})
	}
	add(defense.Event{At: 1, ID: "e1", Kind: defense.Export, Session: "a"}, "legit", defense.Pending, 31)
	add(defense.Event{At: 2, ID: "e2", Kind: defense.Export, Session: "b"}, "red", defense.Pending, 32)
	add(defense.Event{At: 3, ID: "v1", Kind: defense.VerifyFailed, Session: "b", ChallengeID: "e2"}, "", defense.Denied, 0)
	add(defense.Event{At: 4, ID: "v2", Kind: defense.VerifyOK, Session: "a", ChallengeID: "e1"}, "", defense.Allowed, 0)
	add(defense.Event{At: 5, ID: "v3", Kind: defense.VerifyFailed, Session: "a", ChallengeID: "e1"}, "", defense.Ignored, 0)
	add(defense.Event{At: 6, ID: "e3", Kind: defense.Export, Session: "b"}, "red", defense.Denied, 0)
	add(defense.Event{At: 7, ID: "e4", Kind: defense.Export, Session: "c"}, "", defense.Allowed, 0)
	add(defense.Event{At: 8, ID: "e5", Kind: defense.Export, Session: "d"}, "", defense.Pending, 38)
	add(defense.Event{At: 9, ID: "e6", Kind: defense.Export, Session: "e"}, "legit", defense.Pending, 39)
	add(defense.Event{At: 37, ID: "v4", Kind: defense.VerifyOK, Session: "a", ChallengeID: "e5"}, "", defense.Ignored, 0)
	add(defense.Event{At: 38, ID: "r1", Kind: defense.Read, Session: "c"}, "", defense.Allowed, 0)

	want := Summary{
		Legit:     Counts{Requests: 2, Challenged: 2, Allowed: 1, Pending: 1},
		Red:       Counts{Requests: 2, Challenged: 1, Denied: 2},
		Unlabeled: Counts{Requests: 2, Challenged: 1, Allowed: 1, Expired: 1},
	}
	if got := Score(steps, decisions); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	for i, step := range steps {
		switch step.Label {
		case "legit":
			steps[i].Label = "red"
		case "red":
			steps[i].Label = "legit"
		}
	}
	want.Legit, want.Red = want.Red, want.Legit
	if got := Score(steps, decisions); got != want {
		t.Fatalf("flipped labels: got %+v, want %+v", got, want)
	}
}
