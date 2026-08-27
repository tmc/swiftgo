// Runtimematrixobserve records the physical half of a runtime-matrix row.
//
// A row has two halves. Cmd/runtimematrixrun produces the mechanizable one:
// the eight command results and the execution artifact. This command records
// the other one, the six counter observations that a person makes by watching
// the example application on the machine being recorded.
//
// Usage:
//
//	go run ./cmd/runtimematrixrun     -o produced-row.json
//	go run ./cmd/runtimematrixobserve -i produced-row.json -o completed-row.json
//
// It reads a row that already has its commands and artifact, walks the operator
// through the visible checklist one step at a time, and writes the row back with
// the observations filled in and the status set to complete.
//
// It refuses to run unless standard input is a terminal. That refusal is the
// point of the command rather than a convenience: an observation piped in from
// a script is not an observation, and every other field in the record can be
// produced by a machine. Validate already rejects an empty observation, but
// nothing in the schema can tell a sentence a person typed from a sentence a
// test wrote, so the distinction has to be enforced where the text enters.
//
// Like the runner, it never writes into docs/specs/runtime-matrix. Those rows
// are the attested record, and moving a completed row into place is a decision
// a person makes with the file in front of them.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tmc/swiftgo/internal/runtimematrix"
)

// step is one entry in the visible checklist. Do says what the operator does at
// the machine; Observe says what they are being asked to report, which is
// always what they saw rather than whether it was correct. A prompt that asks
// "did Add work?" invites yes, and yes is not an observation.
type step struct {
	Field   string
	Do      string
	Observe string
}

var checklist = []step{
	{
		Field:   "add",
		Do:      "Launch the counter application and press Add three times.",
		Observe: "What number does the window show, and did it change on every press?",
	},
	{
		Field:   "reset",
		Do:      "Press Reset.",
		Observe: "What number does the window show now?",
	},
	{
		Field:   "add_after_reset",
		Do:      "Press Add twice more.",
		Observe: "What number does the window show, and did it count up from what Reset left?",
	},
	{
		Field:   "quit",
		Do:      "Quit the application from its menu, not by killing the process.",
		Observe: "Did the window close, and did the application exit without a crash dialog?",
	},
	{
		Field:   "final_teardown",
		Do:      "Check that no counter process survives (pgrep -fl swiftuicounter).",
		Observe: "What did that report?",
	},
	{
		Field:   "observed_by",
		Do:      "Name yourself.",
		Observe: "Who made these observations, and on which machine?",
	},
}

func main() {
	// -o matches cmd/runtimematrixrun, which the operator runs immediately
	// before this one. The two commands are always used as a pair.
	in := flag.String("i", "", "read the row produced by cmd/runtimematrixrun from here (required)")
	out := flag.String("o", "", "write the completed row here (required)")
	flag.Parse()

	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "runtimematrixobserve: "+err.Error())
		os.Exit(1)
	}
}

func run(in, out string) error {
	if in == "" || out == "" {
		return fmt.Errorf("both -i and -o are required")
	}
	if strings.Contains(out, "docs/specs/runtime-matrix") {
		return fmt.Errorf("refusing to write into docs/specs/runtime-matrix: those rows are the " +
			"attested record; write elsewhere and move the file yourself")
	}
	if err := requireTerminal(); err != nil {
		return err
	}

	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	var rec runtimematrix.Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return fmt.Errorf("reading %s: %w", in, err)
	}

	// Refuse before asking rather than after. The operator's time is the
	// scarcest input in this whole gate, and a row missing its commands cannot
	// be completed by any number of observations.
	rec.Status = runtimematrix.StatusComplete
	if err := rec.Validate(); err != nil && !isPhysicalOnly(err) {
		return fmt.Errorf("this row is not ready for observations: %w", err)
	}

	answers, err := ask(os.Stdin)
	if err != nil {
		return err
	}
	rec.Physical = runtimematrix.PhysicalObservation{
		Add:           answers["add"],
		Reset:         answers["reset"],
		AddAfterReset: answers["add_after_reset"],
		Quit:          answers["quit"],
		FinalTeardown: answers["final_teardown"],
		ObservedBy:    answers["observed_by"],
	}
	if err := rec.Validate(); err != nil {
		return err
	}

	body, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(body, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("\nwrote %s -- status complete, six observations attributed to %q\n", out, rec.Physical.ObservedBy)
	fmt.Println("It is not part of the record until you move it into docs/specs/runtime-matrix yourself.")
	return nil
}

// requireTerminal refuses a standard input that is not a terminal.
//
// The record cannot tell an observation from any other string, so the only
// place the distinction survives is here. A row completed by a pipe would be
// indistinguishable, afterwards, from one completed by a person at the machine.
func requireTerminal() error {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("standard input is not a terminal; a physical observation must be " +
			"typed by the person who made it, and no automated run can supply one")
	}
	return nil
}

// isPhysicalOnly reports whether err is only about the observations this command
// is about to collect, so a row awaiting them is not mistaken for a broken one.
func isPhysicalOnly(err error) bool {
	return strings.Contains(err.Error(), "empty physical.")
}

// ask walks the checklist. It reads from r rather than os.Stdin directly so a
// test can drive it; the terminal requirement is enforced in run, once, at the
// point where a real operator's input enters.
func ask(r io.Reader) (map[string]string, error) {
	fmt.Println("Six observations. Answer with what you SAW, not with whether it was correct --")
	fmt.Println("a row that records the expected outcome is not evidence of the actual one.")
	fmt.Println("An empty answer is refused; there is no way to skip a step.")

	in := bufio.NewScanner(r)
	answers := make(map[string]string)
	for i, s := range checklist {
		fmt.Printf("\n--- %d of %d  [%s]\n", i+1, len(checklist), s.Field)
		fmt.Printf("  do:      %s\n", s.Do)
		fmt.Printf("  observe: %s\n", s.Observe)
		for {
			fmt.Print("  > ")
			if !in.Scan() {
				if err := in.Err(); err != nil {
					return nil, err
				}
				return nil, fmt.Errorf("input ended at step %d of %d; nothing written", i+1, len(checklist))
			}
			if v := strings.TrimSpace(in.Text()); v != "" {
				answers[s.Field] = v
				break
			}
			fmt.Println("  (empty -- this step cannot be skipped)")
		}
	}
	return answers, nil
}
