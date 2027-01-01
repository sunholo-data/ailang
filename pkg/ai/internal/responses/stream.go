package responses

import (
	"encoding/json"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// ObserveStreamItem collects the parts of a completed output item needed for
// the next turn. Text and thinking deltas are delivered separately.
func ObserveStreamItem(provider string, raw json.RawMessage, out *ai.Response, refusal *RefusalCollector) *ai.AIError {
	item, err := DecodeItem(provider, raw)
	if err != nil {
		return err
	}
	collectItem(provider, raw, item, out, refusal)
	return nil
}

func collectItem(provider string, raw json.RawMessage, item OutputItem, out *ai.Response, refusal *RefusalCollector) {
	switch item.Type {
	case "message":
		refusal.ObserveItem(item)
	case "function_call":
		args := item.Arguments
		if provider == "openai" && args == "" {
			args = "{}"
		}
		out.ToolCalls = append(out.ToolCalls, ai.ToolCall{ID: item.CallID, Name: item.Name, Arguments: args})
	case "reasoning":
		// Preserve encrypted content and any fields unknown to this client.
		out.ReasoningItems = append(out.ReasoningItems, raw)
	}
}

// ObserveSnapshot uses the completed response's ordered lists in place of
// repeated item events. Some providers omit one or both lists, so keep the
// corresponding events in that case. Incomplete snapshots can contain partial
// arguments and must still be checked for refusals.
func ObserveSnapshot(provider string, output []json.RawMessage, complete bool, out *ai.Response, refusal *RefusalCollector) *ai.AIError {
	var snapshot ai.Response
	var blocked RefusalCollector
	for _, raw := range output {
		item, err := DecodeItem(provider, raw)
		if err != nil {
			return err
		}
		if !complete {
			blocked.ObserveItem(item)
			continue
		}
		if item.Type == "function_call" && item.Status != "" && item.Status != "completed" {
			return ai.NewAIError(ai.CodeProtocolError, provider+": unfinished function call in completed output", false)
		}
		collectItem(provider, raw, item, &snapshot, &blocked)
	}
	if len(blocked.messages) > 0 {
		refusal.messages = blocked.messages
	}
	if len(snapshot.ToolCalls) > 0 {
		out.ToolCalls = snapshot.ToolCalls
	}
	if len(snapshot.ReasoningItems) > 0 {
		out.ReasoningItems = snapshot.ReasoningItems
	}
	return nil
}
