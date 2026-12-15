package gemini

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

// #2586: Gemini requires all functionResponse parts answering one model turn
// in ONE user content. One content per tool message made Vertex refuse every
// turn after a parallel tool call ("the number of function response parts is
// equal to the number of function call parts").
func TestBuildStepRequest_ParallelToolResultsShareOneContent(t *testing.T) {
	req := &ai.Request{
		Model: "gemini-3-flash",
		Messages: []ai.Message{
			{Role: "user", Content: "compare"},
			{Role: "assistant", ToolCalls: []ai.ToolCall{
				{ID: "a", Name: "read_a", Arguments: `{}`},
				{ID: "b", Name: "read_b", Arguments: `{}`},
			}},
			{Role: "tool", ToolCallID: "a", Content: "A"},
			{Role: "user", ToolCallID: "b", Content: "B"}, // the user-role shape too
			{Role: "assistant", ToolCalls: []ai.ToolCall{{ID: "c", Name: "read_c", Arguments: `{}`}}},
			{Role: "tool", ToolCallID: "c", Content: "C"},
			{Role: "user", Content: "thanks"},
		},
	}
	out, err := buildStepRequest(req, ai.ReasoningDecision{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range out.Contents {
		shape := c.Role + ":"
		for _, p := range c.Parts {
			switch {
			case p.FunctionResponse != nil:
				shape += "fr(" + p.FunctionResponse.Name + ")"
			case p.FunctionCall != nil:
				shape += "fc(" + p.FunctionCall.Name + ")"
			default:
				shape += "text"
			}
		}
		got = append(got, shape)
	}
	want := []string{"user:text", "model:fc(read_a)fc(read_b)", "user:fr(read_a)fr(read_b)", "model:fc(read_c)", "user:fr(read_c)", "user:text"}
	if len(got) != len(want) {
		t.Fatalf("contents = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("contents = %v, want %v", got, want)
		}
	}
}
