package rendering

import (
	"context"
	"encoding/json"
)

// evaluateJSONText runs an awaited expression that returns a JSON string and
// returns that string. An empty page value stays empty rather than an error.
func evaluateJSONText(ctx context.Context, cdp *cdpClient, sessionID, expression string) (string, error) {
	value, err := cdp.evaluate(ctx, sessionID, expression, true)
	if err != nil {
		return "", err
	}
	if len(value) == 0 {
		return "", nil
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return string(value), nil
	}
	return text, nil
}

func evaluateFloat(ctx context.Context, cdp *cdpClient, sessionID, expression string) (float64, error) {
	value, err := cdp.evaluate(ctx, sessionID, expression, false)
	if err != nil || len(value) == 0 {
		return 0, err
	}
	var number float64
	if err := json.Unmarshal(value, &number); err != nil {
		return 0, err
	}
	return number, nil
}

func firstPositiveFloat(values ...float64) float64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func maxFloat(values ...float64) float64 {
	result := 0.0
	for _, value := range values {
		if value > result {
			result = value
		}
	}
	return result
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}
