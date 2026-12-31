package responses

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// ClassifyRefusal returns a typed, non-retryable error when the response
// was blocked in-band (Case B): refusal text and/or finish_reason
// "content_filter" (or "refusal") with no error envelope. Returns nil when
// neither signal is present so ordinary stop/length/tool_calls pass through
// untouched.
func ClassifyRefusal(provider, finishReason, refusalText string) *ai.AIError {
	hasRefusal := strings.TrimSpace(refusalText) != ""
	isFilterFinish := finishReason == "content_filter" || finishReason == "refusal"
	if !hasRefusal && !isFilterFinish {
		return nil
	}
	var msg string
	switch {
	case finishReason != "" && hasRefusal:
		msg = fmt.Sprintf("%s: model refused (finish_reason=%s, refusal=%q)", provider, finishReason, refusalText)
	case finishReason != "":
		msg = fmt.Sprintf("%s: model refused (finish_reason=%s)", provider, finishReason)
	default:
		msg = fmt.Sprintf("%s: model refused (refusal=%q)", provider, refusalText)
	}
	return ai.NewAIError(ai.CodeContentFilter, msg, false)
}

// RefusalCollector keeps incremental text separate from the complete snapshots
// that may repeat it. Defer classification until after stream errors and usage.
type RefusalCollector struct {
	deltas   strings.Builder
	final    []string
	messages []string
}

func (r *RefusalCollector) Delta(text string) { r.deltas.WriteString(text) }

func (r *RefusalCollector) Done(text string) { r.final = append(r.final, text) }

func (r *RefusalCollector) ObserveItem(item OutputItem) {
	if item.Type != "message" || item.Role != "assistant" {
		return
	}
	for _, part := range item.Content {
		if part.Type == "refusal" {
			text := part.Refusal
			if text == "" {
				text = part.Text
			}
			r.messages = append(r.messages, text)
		}
	}
}

// ObserveOutput reads a terminal snapshot without replaying text or tool calls.
func (r *RefusalCollector) ObserveOutput(provider string, output []json.RawMessage) *ai.AIError {
	var snapshot RefusalCollector
	for _, raw := range output {
		item, err := DecodeItem(provider, raw)
		if err != nil {
			return err
		}
		snapshot.ObserveItem(item)
	}
	if len(snapshot.messages) > 0 {
		r.messages = snapshot.messages
	}
	return nil
}

func (r *RefusalCollector) Classify(provider, finish string) *ai.AIError {
	for _, parts := range [][]string{r.messages, r.final} {
		if len(parts) > 0 {
			return ClassifyRefusal(provider, "refusal", strings.Join(parts, "\n"))
		}
	}
	if r.deltas.Len() > 0 {
		return ClassifyRefusal(provider, "refusal", r.deltas.String())
	}
	return ClassifyRefusal(provider, finish, "")
}
