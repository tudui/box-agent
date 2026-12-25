package arena

import (
	"github.com/tudui/box-agent/internal/defense"
	"github.com/tudui/box-agent/internal/scenario"
)

type Report struct {
	Decisions []defense.Decision `json:"decisions"`
	Summary   Summary            `json:"summary"`
}

// Replay uses a fresh engine for each run. Only the scorer sees ground truth.
func Replay(steps []scenario.Step, plan defense.Planner) Report {
	engine := defense.New(plan)
	decisions := make([]defense.Decision, 0, len(steps))
	for _, step := range steps {
		decisions = append(decisions, engine.Handle(step.Event))
	}
	return Report{Decisions: decisions, Summary: Score(steps, decisions)}
}
