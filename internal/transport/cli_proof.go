package transport

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/josepavese/needlex/internal/proof"
)

type proofLookupResult struct {
	Lookup  string              `json:"lookup"`
	TraceID string              `json:"trace_id"`
	Records []proof.ProofRecord `json:"proof_records"`
}

func writeProofUsage(w io.Writer) {
	writeUsage(w, "needlex proof <trace-id|proof-id|chunk-id> [--json]")
	writeUsageNote(w, "Read a saved proof and its recorded source span. This is an audit path; it does not fetch the live page or create evidence that was not recorded.")
}

func (r Runner) runProof(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		writeProofUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("proof", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		writeProofUsage(stderr)
		return 2
	}

	lookup := strings.TrimSpace(fs.Arg(0))
	result, err := r.loadProof(lookup)
	if err != nil {
		return r.reportCLIError(stderr, "proof", err, map[string]any{"lookup": lookup})
	}

	if jsonOut {
		return r.writeJSON(stdout, stderr, "proof", result)
	}

	renderProofText(stdout, result)
	return 0
}

func renderProofText(w io.Writer, result proofLookupResult) {
	fmt.Fprintf(w, "Lookup: %s\n", result.Lookup)
	fmt.Fprintf(w, "Trace ID: %s\n", result.TraceID)
	fmt.Fprintf(w, "Proof Records: %d\n", len(result.Records))
	for i, record := range result.Records {
		fmt.Fprintf(w, "\n[%d] %s\n", i+1, record.ID)
		fmt.Fprintf(w, "Chunk ID: %s\n", record.Proof.ChunkID)
		fmt.Fprintf(w, "Selector: %s\n", record.Proof.SourceSpan.Selector)
		fmt.Fprintf(w, "Lane: %d\n", record.Proof.Lane)
		if len(record.Proof.TransformChain) > 0 {
			fmt.Fprintf(w, "Transform Chain: %s\n", strings.Join(record.Proof.TransformChain, " -> "))
		}
		if len(record.Proof.RiskFlags) > 0 {
			fmt.Fprintf(w, "Risk Flags: %s\n", strings.Join(record.Proof.RiskFlags, ", "))
		}
		if len(record.Proof.ModelInvocations) > 0 {
			fmt.Fprintf(w, "Model Invocations: %d\n", len(record.Proof.ModelInvocations))
		}
	}
}
