// Package responses shares Responses API wire decoding between AI clients.
package responses

import (
	"encoding/json"
	"fmt"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// OutputItem represents a polymorphic output item.
// Type can be: "message", "reasoning", "function_call"
type OutputItem struct {
	ID               string    `json:"id,omitempty"`
	Type             string    `json:"type"`
	Status           string    `json:"status,omitempty"`
	Role             string    `json:"role,omitempty"`    // for message type
	Content          []Content `json:"content,omitempty"` // for message type
	Summary          []Summary `json:"summary,omitempty"` // for reasoning type
	EncryptedContent string    `json:"encrypted_content,omitempty"`
	// Function call fields
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	CallID    string `json:"call_id,omitempty"`
}

// Content represents content within an output item.
type Content struct {
	Type    string `json:"type"` // "output_text", "refusal", etc.
	Text    string `json:"text"`
	Refusal string `json:"refusal,omitempty"`
}

// Summary represents a reasoning summary.
type Summary struct {
	Type string `json:"type"` // "summary_text"
	Text string `json:"text"`
}

// DecodeItem reads the discriminator first so new item kinds can have their own wire
// shapes. Dropping a malformed known item can lose a tool call or the
// encrypted reasoning needed to continue the next turn.
func DecodeItem(provider string, raw json.RawMessage) (OutputItem, *ai.AIError) {
	var header struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return OutputItem{}, ai.NewAIError(ai.CodeProtocolError,
			fmt.Sprintf("%s: invalid responses output item: %v", provider, err), false)
	}

	var item OutputItem
	switch header.Type {
	case "":
		return item, ai.NewAIError(ai.CodeProtocolError, provider+": missing responses output item type", false)
	case "message", "reasoning", "function_call":
		if err := json.Unmarshal(raw, &item); err != nil {
			return OutputItem{}, ai.NewAIError(ai.CodeProtocolError,
				fmt.Sprintf("%s: invalid %s output item: %v", provider, header.Type, err), false)
		}
	default:
		item.Type = header.Type
	}
	return item, nil
}
