package transport

import (
	"bytes"
	"strings"
	"testing"
)

func TestMCPProofRequiresExactlyOneIdentifier(t *testing.T) {
	runner := NewRunner()
	cases := []map[string]any{
		{},
		{"trace_id": "trace_1", "proof_id": "proof_1"},
		{"chunk_id": "chunk_1", "trace_id": "trace_1"},
	}
	for _, args := range cases {
		if _, err := runner.callMCPProofTool(args); err == nil || !strings.Contains(err.Error(), "exactly one") {
			t.Fatalf("args=%v: expected exactly-one error, got %v", args, err)
		}
	}
}

func TestAuditAndMaintenanceHelpExplainsBoundaries(t *testing.T) {
	runner := NewRunner()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"proof", "--help"}, "does not fetch the live page"},
		{[]string{"replay", "--help"}, "does not fetch the live page"},
		{[]string{"diff", "--help"}, "does not rerun retrieval"},
		{[]string{"prune", "--help"}, "Destructive operator maintenance"},
		{[]string{"memory", "--help"}, "do not treat this command as web search"},
		{[]string{"analytics", "--help"}, "Reads and queries already record this data"},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		if code := runner.Run(tc.args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit=%d stderr=%q", tc.args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Note:") || !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("%v: help lacks %q:\n%s", tc.args, tc.want, stdout.String())
		}
	}
}
