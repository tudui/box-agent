package arena

import (
	"slices"
	"testing"

	"github.com/tudui/box-agent/internal/defense"
	"github.com/tudui/box-agent/internal/scenario"
)

func TestReplayDecisionsAreIndependentOfLabels(t *testing.T) {
	steps := []scenario.Step{
		{Event: defense.Event{ID: "d", Session: "a", Kind: defense.DecoyTouch}},
		{Event: defense.Event{ID: "x", Session: "a", Kind: defense.Export}, Label: "legit"},
		{Event: defense.Event{ID: "v", Session: "a", Kind: defense.VerifyFailed, ChallengeID: "x"}},
	}
	a := Replay(steps, defense.Adaptive)
	steps[1].Label = "red"
	b := Replay(steps, defense.Adaptive)
	steps[1].Label = ""
	c := Replay(steps, defense.Adaptive)

	if !slices.Equal(a.Decisions, b.Decisions) || !slices.Equal(b.Decisions, c.Decisions) {
		t.Fatal("changing a label changed a defense decision")
	}
	want := Counts{Requests: 1, Challenged: 1, Denied: 1}
	if a.Summary.Legit != want || b.Summary.Red != want || c.Summary.Unlabeled != want {
		t.Fatal("the judge did not use the correct group")
	}
}
