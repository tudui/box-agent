package scenario

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tudui/box-agent/internal/defense"
)

func TestLoad(t *testing.T) {
	input := `
	{"id":"a","at":0,"session":"user","kind":"read"}

	{"session":"user","id":"b","kind":"export","label":"legit","at":0}
	{"id":"c","at":2,"session":"other","kind":"export","label":"red"}
	{"id":"d","at":3,"session":"other","kind":"verify_failed","challenge_id":"c"}`
	steps, err := Load(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 4 || steps[0].Label != "" || steps[1].Label != "legit" || steps[2].Label != "red" {
		t.Fatalf("unexpected steps: %+v", steps)
	}
	want := defense.Event{ID: "d", At: 3, Session: "other", Kind: defense.VerifyFailed, ChallengeID: "c"}
	if steps[3].Event != want {
		t.Fatalf("got %+v, want %+v", steps[3].Event, want)
	}
}

func TestLoadRejectsInvalidLineWithoutPartialResults(t *testing.T) {
	const before = `{"id":"a","at":1,"session":"s","kind":"read"}` + "\n\n"
	const valid = `{"id":"b","at":1,"session":"other","kind":"export"}`
	for name, bad := range map[string]string{
		"non-object":                   "[]",
		"bad key":                      "{1:2}",
		"missing value":                `{"at":}`,
		"truncated":                    valid[:len(valid)-1],
		"trailing garbage":             valid + " x",
		"second object":                valid + "{}",
		"missing at":                   strings.Replace(valid, `"at":1,`, "", 1),
		"null at":                      strings.Replace(valid, `"at":1`, `"at":null`, 1),
		"time as string":               strings.Replace(valid, `"at":1`, `"at":"1"`, 1),
		"nested value":                 strings.Replace(valid, `"at":1`, `"at":{}`, 1),
		"unknown key":                  strings.Replace(valid, "{", `{"extra":1,`, 1),
		"case variant":                 strings.Replace(valid, "id", "ID", 1),
		"escaped duplicate":            `{"id":"b","at":1,"\u0061t":2,"session":"s","kind":"read"}`,
		"duplicate key":                strings.Replace(valid, "{", `{"at":2,`, 1),
		"duplicate id across sessions": strings.Replace(valid, `"b"`, `"a"`, 1),
		"time regression":              strings.Replace(valid, `"at":1`, `"at":0`, 1),
		"missing challenge":            strings.Replace(valid, "export", "verify_ok", 1),
		"bad label":                    strings.Replace(valid, "{", `{"label":"other",`, 1),
		"null label":                   strings.Replace(valid, "{", `{"label":null,`, 1),
		"label on read":                `{"id":"b","at":1,"session":"s","kind":"read","label":"legit"}`,
		"long line":                    valid + strings.Repeat(" ", maxLineBytes+1-len(valid)),
		"scanner overflow":             strings.Repeat(" ", maxLineBytes+2),
	} {
		t.Run(name, func(t *testing.T) {
			steps, err := Load(strings.NewReader(before + bad))
			if steps != nil || err == nil || !strings.Contains(err.Error(), "line 3:") {
				t.Fatalf("expected only a line 3 error, got %v, %v", steps, err)
			}
		})
	}
}

func TestLoadSizeLimits(t *testing.T) {
	if _, err := Load(strings.NewReader(" \r\n\n")); err == nil {
		t.Fatal("accepted empty scenario")
	}
	var input strings.Builder
	for i := 0; i <= maxSteps; i++ {
		fmt.Fprintf(&input, `{"id":"%d","at":0,"session":"s","kind":"read"}`+"\n", i)
	}
	_, err := Load(strings.NewReader(input.String()))
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("line %d:", maxSteps+1)) {
		t.Fatalf("expected event count error, got %v", err)
	}
}
