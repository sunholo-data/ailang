package protocol

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestToolCalls(t *testing.T) {
	const gated = `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"gated","arguments":{}}}`
	const ping = `{"jsonrpc":"2.0","id":2,"method":"ping"}`
	for name, c := range map[string]struct {
		body string
		want []string
	}{
		"call":                     {gated, []string{"gated"}},
		"batch":                    {"[" + ping + "," + gated + "," + gated + "]", []string{"gated", "gated"}},
		"escaped key":              {`{"method":"tools/call","params":{"n\u0061me":"gated"}}`, []string{"gated"}},
		"other method":             {ping, nil},
		"other method's own name":  {`{"method":"prompts/get","params":{"name":5}}`, nil},
		"response":                 {`{"jsonrpc":"2.0","id":1,"result":{}}`, nil},
		"case-variant in argument": {`{"method":"tools/call","params":{"name":"gated","arguments":{"Name":"a","name":"b"}}}`, []string{"gated"}},
		"_meta is ignored":         {`{"method":"tools/call","params":{"name":"gated","_meta":{"Method":1}}}`, []string{"gated"}},
	} {
		body := []byte(c.body)
		calls, err := ToolCalls(body)
		if string(body) != c.body {
			t.Errorf("%s: the body was changed to %s", name, body)
		}
		if err != nil || len(calls) != len(c.want) {
			t.Errorf("%s: %v, %v", name, calls, err)
			continue
		}
		for i := range calls {
			if calls[i].Name != c.want[i] {
				t.Errorf("%s: call %d = %q, want %q", name, i, calls[i].Name, c.want[i])
			}
		}
	}
	if calls, _ := ToolCalls([]byte(gated)); string(calls[0].ID) != "7" {
		t.Errorf("id = %s", calls[0].ID)
	}
	if calls, _ := ToolCalls([]byte(`{"id":"a","method":"tools/call","params":{"name":"x"}}`)); string(calls[0].ID) != `"a"` {
		t.Errorf("string id = %s", calls[0].ID)
	}
}

// The gate reads the body before it checks a token, so the work is bounded.
func TestToolCallsLimits(t *testing.T) {
	batch := func(n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(`{"method":"ping"},`, n), ",") + "]"
	}
	fields := func(n int) string {
		var b strings.Builder
		for i := 1; i < n; i++ {
			fmt.Fprintf(&b, `"k%d":0,`, i)
		}
		return "{" + b.String() + `"method":"ping"}`
	}
	args := `{"method":"tools/call","params":{"name":"x","arguments":` + fields(5*maxObjectFields) + `}}`
	for name, c := range map[string]struct {
		body string
		ok   bool
	}{
		"largest batch":     {batch(maxBatchMessages), true},
		"batch too large":   {batch(maxBatchMessages + 1), false},
		"most fields":       {fields(maxObjectFields), true},
		"too many fields":   {fields(maxObjectFields + 1), false},
		"arguments are not": {args, true},
	} {
		if _, err := ToolCalls([]byte(c.body)); (err == nil) != c.ok {
			t.Errorf("%s: error %v, want ok=%v", name, err, c.ok)
		}
	}
}

func TestToolCallsRefusesAmbiguousBodies(t *testing.T) {
	for name, c := range map[string]struct {
		body    string
		notJSON bool
	}{
		"empty":                     {"", true},
		"truncated":                 {`{"method":"tools/call"`, true},
		"trailing value":            {`{"method":"ping"}{"method":"tools/call"}`, true},
		"scalar":                    {`5`, false},
		"scalar in a batch":         {`[5]`, false},
		"null in a batch":           {`[null]`, false},
		"second method, other case": {`{"method":"tools/call","Method":"ping","params":{"name":"gated"}}`, false},
		"first method, other case":  {`{"Method":"ping","method":"tools/call","params":{"name":"gated"}}`, false},
		"repeated method":           {`{"method":"tools/call","method":"ping","params":{"name":"gated"}}`, false},
		"method is not a string":    {`{"method":5}`, false},
		"method is null":            {`{"method":null}`, false},
		"second params":             {`{"method":"tools/call","params":{"name":"gated"},"Params":{"name":"open"}}`, false},
		"repeated params":           {`{"method":"tools/call","params":{"name":"gated"},"params":{"name":"open"}}`, false},
		"no params":                 {`{"method":"tools/call"}`, false},
		"params is a list":          {`{"method":"tools/call","params":["gated"]}`, false},
		"second name, other case":   {`{"method":"tools/call","params":{"name":"gated","Name":"open"}}`, false},
		"second name, wrong type":   {`{"method":"tools/call","params":{"name":"gated","NAME":5}}`, false},
		"second name, folded s":     {`{"method":"tools/call","param` + "\u017f" + `":{"name":"open"},"params":{"name":"gated"}}`, false},
		"repeated name":             {`{"method":"tools/call","params":{"name":"gated","name":"open"}}`, false},
		"escaped repeated name":     {`{"method":"tools/call","params":{"name":"gated","n\u0061me":"open"}}`, false},
		"name is not a string":      {`{"method":"tools/call","params":{"name":5}}`, false},
		"bad message beside a call": {`[{"method":"tools/call","params":{"name":"gated"}},{"method":"tools/call","params":{"name":5}}]`, false},
	} {
		calls, err := ToolCalls([]byte(c.body))
		if err == nil || calls != nil {
			t.Errorf("%s: %v, %v; want an error and no calls", name, calls, err)
		}
		if errors.Is(err, ErrNotJSON) != c.notJSON {
			t.Errorf("%s: error %v, ErrNotJSON want %v", name, err, c.notJSON)
		}
	}
}
