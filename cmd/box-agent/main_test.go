package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tudui/box-agent/internal/arena"
	"github.com/tudui/box-agent/internal/defense"
)

func TestExample(t *testing.T) {
	const path = "../../examples/session.jsonl"
	var out bytes.Buffer
	if err := run(path, false, nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"watch:120", "verify:32", "pause:65", "verify_ok(e11)", "EXPORT REQUESTS"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in trace: %s", want, out.String())
		}
	}
	out.Reset()
	if err := run(path, true, nil, &out); err != nil {
		t.Fatal(err)
	}
	var reports map[string]arena.Report
	if err := json.Unmarshal(out.Bytes(), &reports); err != nil {
		t.Fatal(err)
	}
	open := arena.Counts{Requests: 3, Allowed: 3}
	want := map[string]arena.Summary{
		"observe": {Legit: open, Red: open},
		"adaptive": {
			Legit: arena.Counts{Requests: 3, Challenged: 2, Allowed: 3},
			Red:   arena.Counts{Requests: 3, Challenged: 1, Allowed: 1, Denied: 2},
		},
	}
	for plan, summary := range want {
		r := reports[plan]
		if r.Summary != summary || len(r.Decisions) != 12 {
			t.Errorf("%s: unexpected summary %+v or decision count %d", plan, r.Summary, len(r.Decisions))
		}
	}
}

func TestStdinAndAtomicValidation(t *testing.T) {
	const valid = `{"id":"e1","at":0,"session":"s","kind":"export"}`
	var out bytes.Buffer
	err := run("-", true, strings.NewReader(valid+"\n"+valid), &out)
	if err == nil || !strings.Contains(err.Error(), "line 2:") || out.Len() != 0 {
		t.Fatalf("expected line 2 error and no output, got %v, %q", err, out.String())
	}
	if err := run("-", true, strings.NewReader(valid), &out); err != nil {
		t.Fatal(err)
	}
	var reports map[string]arena.Report
	if err := json.Unmarshal(out.Bytes(), &reports); err != nil {
		t.Fatal(err)
	}
	r := reports["adaptive"]
	if r.Summary.Unlabeled.Allowed != 1 || len(r.Decisions) != 1 || r.Decisions[0].Outcome != defense.Allowed {
		t.Fatalf("unexpected report %+v", r)
	}
}
