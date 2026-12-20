package transport

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

func writeJourneyUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  needlex journey <session-id> [--json]")
	writeUsageNote(w, "Read-only journey inspection: the dialog steps an explore session recorded - what was acted on, where it landed, and what a next act rebuilds before acting. It reads state only; continue the dialog with `needlex act`.")
}

// runJourney shows the recorded dialog journey of an explore session: the
// trace of where the agent has been and the transient state chain a next act
// will re-apply to land where its map was captured.
func (r Runner) runJourney(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("journey", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")
	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		writeJourneyUsage(stderr)
		return 2
	}
	sessionID := strings.TrimSpace(fs.Arg(0))
	stored, err := r.loadExploreSession(sessionID)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "journey", err, map[string]any{"session": sessionID}, 2)
	}
	if jsonOut {
		return r.writeJSON(stdout, stderr, "journey", stored)
	}
	renderJourneyJournalText(stdout, stored)
	return 0
}

// renderJourneyJournalText is the human journey: one line per recorded step in
// order, with the navigation milestones that bound the state chain.
func renderJourneyJournalText(w io.Writer, session store.ExploreSession) {
	chain := store.JourneyChain(session.Steps)
	milestones := 0
	for _, step := range session.Steps {
		if step.Navigated {
			milestones++
		}
	}
	fmt.Fprintf(w, "Session: %s url=%s steps=%d milestones=%d chain=%d\n", session.ID, session.URL, len(session.Steps), milestones, len(chain))
	if session.JourneyTruncated {
		fmt.Fprintln(w, "Journey: truncated at the journal bound; the state rebuild is partial")
	}
	for _, step := range session.Steps {
		marker := " "
		if step.Navigated {
			marker = ">"
		}
		fmt.Fprintf(w, "%s %s %s", marker, step.Action, step.Ref)
		if step.Name != "" {
			fmt.Fprintf(w, " %q", step.Name)
		}
		if step.Action == rendering.ActionScroll {
			fmt.Fprintf(w, " dy=%d y=%.0f", step.ScrollDY, step.ScrollY)
		}
		if step.Submit {
			fmt.Fprint(w, " submit")
		}
		if !step.Replay {
			fmt.Fprint(w, " not-replayable")
		}
		if step.Navigated {
			fmt.Fprintf(w, " %s -> %s", step.FromURL, step.ToURL)
		}
		fmt.Fprintln(w)
	}
}
