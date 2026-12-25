package defense

import (
	"strings"
	"testing"
)

func TestEventValidation(t *testing.T) {
	for _, bad := range []Event{
		{ID: "", Session: "a", Kind: Read},
		{ID: "x", Session: "a\nb", Kind: Read},
		{ID: strings.Repeat("x", 65), Session: "a", Kind: Read},
		{ID: "x", Session: "a", Kind: Read, At: -1},
		{ID: "x", Session: "a", Kind: Read, At: 1 << 53},
		{ID: "x", Session: "a", Kind: "other"},
		{ID: "x", Session: "a", Kind: Export, ChallengeID: "p"},
		{ID: "x", Session: "a", Kind: VerifyFailed},
		{ID: "x", Session: "a", Kind: VerifyOK, ChallengeID: "a b"},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("unexpectedly accepted %+v", bad)
		}
	}
}

func TestChallengeScopeAndDeadlines(t *testing.T) {
	// One session tests the lifetime of a challenge. The other tries to answer it.
	engine := New(Adaptive)
	for _, tc := range []struct {
		event     Event
		result    Outcome
		pendingID string
		deadline  int64
	}{
		{Event{"d1", 0, "a", DecoyTouch, ""}, Observed, "", 0},
		{Event{"x1", 1, "a", Export, ""}, Pending, "x1", 31},
		{Event{"x2", 2, "a", Export, ""}, Denied, "x1", 31},
		{Event{"v1", 3, "b", VerifyOK, "x1"}, Ignored, "", 0},
		{Event{"v2", 4, "a", VerifyFailed, "other"}, Ignored, "x1", 31},
		{Event{"v3", 31, "a", VerifyOK, "x1"}, Ignored, "", 0},
		{Event{"x3", 31, "a", Export, ""}, Pending, "x3", 61},
		{Event{"v4", 32, "a", VerifyOK, "x1"}, Ignored, "x3", 61},
		{Event{"v5", 60, "a", VerifyOK, "x3"}, Allowed, "", 0},
		{Event{"v6", 60, "a", VerifyFailed, "x3"}, Ignored, "", 0},
		{Event{"x4", 61, "a", Export, ""}, Allowed, "", 0},
		{Event{"d2", 62, "a", DecoyTouch, ""}, Observed, "", 0},
		{Event{"x5", 63, "a", Export, ""}, Pending, "x5", 93},
	} {
		got := engine.Handle(tc.event)
		if got.Outcome != tc.result || got.State.PendingID != tc.pendingID ||
			got.State.VerifyUntil != tc.deadline || got.State.PausedUntil != 0 || got.Rejection != "" {
			t.Fatalf("event %s: unexpected decision %+v", tc.event.ID, got)
		}
	}
}

func TestPauseIsLocalTemporaryAndDoesNotRenew(t *testing.T) {
	engine := New(Adaptive)
	engine.Handle(Event{"d1", 0, "a", DecoyTouch, ""})
	engine.Handle(Event{"x1", 1, "a", Export, ""})
	for _, tc := range []struct {
		event      Event
		result     Outcome
		pauseUntil int64
	}{
		{Event{"v1", 2, "a", VerifyFailed, "x1"}, Denied, 62},
		{Event{"v2", 3, "a", VerifyFailed, "x1"}, Ignored, 62},
		{Event{"v3", 4, "a", VerifyOK, "x1"}, Ignored, 62},
		{Event{"d2", 5, "a", DecoyTouch, ""}, Observed, 62},
		{Event{"r1", 6, "a", Read, ""}, Allowed, 62},
		{Event{"x2", 6, "b", Export, ""}, Allowed, 0},
		{Event{"x3", 61, "a", Export, ""}, Denied, 62},
		{Event{"x4", 62, "a", Export, ""}, Pending, 0},
		{Event{"x5", 120, "a", Export, ""}, Allowed, 0},
	} {
		got := engine.Handle(tc.event)
		if got.Outcome != tc.result || got.State.PausedUntil != tc.pauseUntil || got.Rejection != "" {
			t.Fatalf("event %s: unexpected decision %+v", tc.event.ID, got)
		}
	}
}

func TestPolicyLimitsPlanner(t *testing.T) {
	// Simulate a planner trying to extend, clear or escalate controls.
	proposals := []Action{PauseExport, Challenge, Observe, Challenge, Challenge, "allow_all", PauseExport, Observe}
	engine := New(func(e Event, s State) Action {
		s.PendingID = "fake"
		return proposals[e.At]
	})
	for _, tc := range []struct {
		event    Event
		result   Outcome
		rejected bool
	}{
		{Event{"r", 0, "a", Read, ""}, Allowed, true},
		{Event{"x1", 1, "a", Export, ""}, Allowed, true},
		{Event{"d", 2, "a", DecoyTouch, ""}, Observed, false},
		{Event{"x2", 3, "a", Export, ""}, Pending, false},
		{Event{"x3", 4, "a", Export, ""}, Denied, true},
		{Event{"x4", 5, "a", Export, ""}, Denied, true},
		{Event{"v1", 6, "a", VerifyFailed, "fake"}, Ignored, true},
		{Event{"v2", 7, "a", VerifyFailed, "x2"}, Denied, false},
	} {
		got := engine.Handle(tc.event)
		if got.Outcome != tc.result || got.State.PausedUntil != 0 || got.Proposed != proposals[tc.event.At] ||
			(got.Rejection != "") != tc.rejected || (tc.rejected && got.Applied != Observe) {
			t.Fatalf("event %s: unexpected decision %+v", tc.event.ID, got)
		}
	}
}
