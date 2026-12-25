// Command box-agent replays a local JSONL scenario against two defense plans.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/tudui/box-agent/internal/arena"
	"github.com/tudui/box-agent/internal/defense"
	"github.com/tudui/box-agent/internal/scenario"
)

func main() {
	jsonOutput := flag.Bool("json", false, "emit complete decision logs and scores as JSON")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: box-agent [-json] SCENARIO.jsonl  (use - for stdin)")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *jsonOutput, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "box-agent:", err)
		os.Exit(1)
	}
}

func run(path string, jsonOutput bool, in io.Reader, out io.Writer) error {
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	steps, err := scenario.Load(in)
	if err != nil {
		return err
	}
	baseline := arena.Replay(steps, defense.ObserveOnly)
	adaptive := arena.Replay(steps, defense.Adaptive)
	if jsonOutput {
		return json.NewEncoder(out).Encode(map[string]arena.Report{
			"observe": baseline, "adaptive": adaptive,
		})
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ADAPTIVE  /  simulated session decisions")
	fmt.Fprintln(w, "SEC\tID\tSESSION\tEVENT\tACTION\tRESULT\tREASON\tACTIVE UNTIL (s)")
	for _, d := range adaptive.Decisions {
		e := d.Event
		event := string(e.Kind)
		if e.ChallengeID != "" {
			event += "(" + e.ChallengeID + ")"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			e.At, e.ID, e.Session, event, d.Applied, d.Outcome, d.Reason, deadlines(d.State))
	}
	fmt.Fprintln(w, "\nEXPORT REQUESTS  /  final outcomes")
	fmt.Fprintln(w, "PLAN\tLABEL\tREQUESTS\tCHALLENGED\tALLOWED\tDENIED\tPENDING\tEXPIRED")
	printCounts := func(plan, label string, c arena.Counts) {
		if c.Requests > 0 {
			fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\n",
				plan, label, c.Requests, c.Challenged, c.Allowed, c.Denied, c.Pending, c.Expired)
		}
	}
	for _, row := range []struct {
		name string
		arena.Summary
	}{{"observe", baseline.Summary}, {"adaptive", adaptive.Summary}} {
		printCounts(row.name, "legit", row.Legit)
		printCounts(row.name, "red", row.Red)
		printCounts(row.name, "unlabeled", row.Unlabeled)
	}
	return w.Flush()
}

func deadlines(s defense.State) string {
	var fields []string
	if s.DecoyID != "" {
		fields = append(fields, fmt.Sprintf("watch:%d", s.WatchUntil))
	}
	if s.PendingID != "" {
		fields = append(fields, fmt.Sprintf("verify:%d", s.VerifyUntil))
	}
	if s.PausedUntil > 0 {
		fields = append(fields, fmt.Sprintf("pause:%d", s.PausedUntil))
	}
	return strings.Join(fields, " ")
}
