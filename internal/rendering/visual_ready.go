package rendering

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	// visualReadyDefaultTimeout bounds an opted-in readiness wait when neither
	// the caller nor the configuration names one. It is a fallback, not the
	// budget: the remaining render deadline always caps the wait.
	visualReadyDefaultTimeout = 10 * time.Second
	// visualReadyGrace covers the CDP round trip after the page-side wait
	// ends, so a satisfied condition is never cut by the transport margin.
	visualReadyGrace = 2 * time.Second
)

// VisualReadiness reports the bounded paint-readiness wait that preceded a
// capture. It is present only when the caller opted in with a condition, and
// it answers the question `complete` cannot: whether the frame shows the page
// the site finally painted, or the state it was still in when the deadline
// expired. An expired wait still returns the frame, explicitly unready.
type VisualReadiness struct {
	Condition  string `json:"condition"`
	Satisfied  bool   `json:"satisfied"`
	Reason     string `json:"reason"`
	DeadlineMS int64  `json:"deadline_ms"`
	WaitedMS   int64  `json:"waited_ms"`
	Matches    int    `json:"matches,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Stable readiness reasons. The frame is captured in every case; the reason
// says whether it shows what the caller waited for.
const (
	VisualReadySatisfied        = "satisfied"
	VisualReadyDeadlineExpired  = "deadline_expired"
	VisualReadyOperationExpired = "operation_deadline"
	VisualReadyEvaluationError  = "evaluation_error"
)

// applyVisualReadiness runs the opted-in wait before the frame is taken and
// reports it in the manifest. An unsatisfied wait degrades the capture
// explicitly instead of letting a loading state masquerade as the page.
func (c *VisualCapture) applyVisualReadiness(ctx context.Context, cdp *cdpClient, sessionID string, visual VisualRequest) {
	condition := strings.TrimSpace(visual.ReadyCondition)
	if condition == "" {
		return
	}
	readiness := waitVisualReady(ctx, cdp, sessionID, condition, visual.ReadyTimeout)
	c.Readiness = &readiness
	if !readiness.Satisfied {
		c.Degraded = true
		c.DegradeReason = firstNonEmptyRenderString(c.DegradeReason, "readiness: "+readiness.Reason)
	}
}

// waitVisualReady runs the opt-in paint-readiness condition on the rendered
// page. It returns as soon as the selector matches a painted element, or when
// the bounded deadline expires — never later. The outcome is always explicit:
// an expired wait is a reported state, not a silent capture that pretends to
// show the page the site finally painted.
func waitVisualReady(ctx context.Context, cdp *cdpClient, sessionID, condition string, timeout time.Duration) VisualReadiness {
	condition = strings.TrimSpace(condition)
	result := VisualReadiness{Condition: condition, Reason: VisualReadyEvaluationError}
	if condition == "" {
		result.Error = "readiness condition is empty"
		return result
	}
	budget := firstPositiveDuration(timeout, visualReadyDefaultTimeout)
	operationBound := false
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < budget {
			budget = remaining
			operationBound = true
		}
	}
	if budget <= 0 {
		result.Reason = VisualReadyOperationExpired
		result.Error = "no render budget remained for the readiness wait"
		return result
	}
	result.DeadlineMS = budget.Milliseconds()
	expression, err := visualReadyExpression(condition, budget)
	if err != nil {
		result.Error = boundedRenderReason(err.Error())
		return result
	}
	waitCtx, cancel := context.WithTimeout(ctx, budget+visualReadyGrace)
	defer cancel()
	value, err := evaluateJSONText(waitCtx, cdp, sessionID, expression)
	if err != nil {
		if ctx.Err() != nil {
			result.Reason = VisualReadyOperationExpired
		}
		result.Error = boundedRenderReason(err.Error())
		return result
	}
	var state struct {
		Kind     string `json:"kind"`
		Matches  int    `json:"matches"`
		WaitedMS int64  `json:"waited_ms"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal([]byte(value), &state); err != nil {
		result.Error = boundedRenderReason("parse readiness state: " + err.Error())
		return result
	}
	result.Matches = state.Matches
	result.WaitedMS = state.WaitedMS
	switch state.Kind {
	case "ready":
		result.Satisfied = true
		result.Reason = VisualReadySatisfied
	case "expired":
		result.Reason = VisualReadyDeadlineExpired
		if operationBound {
			result.Reason = VisualReadyOperationExpired
		}
	default:
		result.Error = boundedRenderReason(state.Error)
	}
	return result
}

// visualReadyExpression polls the page in one awaited evaluation. A painted
// element has a non-empty box and a visible computed style; a loading layer
// that only hides content by covering it does not fool the condition, because
// the condition names the element that represents the painted state.
func visualReadyExpression(condition string, budget time.Duration) (string, error) {
	quoted, err := json.Marshal(condition)
	if err != nil {
		return "", err
	}
	milliseconds := budget.Milliseconds()
	if milliseconds < 1 {
		milliseconds = 1
	}
	return fmt.Sprintf(`(async () => {
	const selector = %s;
	const budget = %d;
	const poll = 150;
	const started = Date.now();
	const painted = () => {
		let nodes;
		try {
			nodes = document.querySelectorAll(selector);
		} catch (err) {
			return {kind: "error", error: String(err)};
		}
		let visible = 0;
		for (const el of nodes) {
			const rect = el.getBoundingClientRect();
			if (rect.width <= 0 || rect.height <= 0) continue;
			const style = getComputedStyle(el);
			if (style.display === "none" || style.visibility === "hidden" || style.visibility === "collapse") continue;
			if (parseFloat(style.opacity || "1") <= 0) continue;
			visible++;
		}
		return {kind: "state", matches: nodes.length, visible};
	};
	for (;;) {
		const now = painted();
		if (now.kind === "error") return JSON.stringify({kind: "error", error: now.error, waited_ms: Date.now() - started});
		if (now.visible > 0) return JSON.stringify({kind: "ready", matches: now.matches, waited_ms: Date.now() - started});
		if (Date.now() - started >= budget) return JSON.stringify({kind: "expired", matches: now.matches, waited_ms: Date.now() - started});
		await new Promise((resolve) => setTimeout(resolve, poll));
	}
})()`, quoted, milliseconds), nil
}
