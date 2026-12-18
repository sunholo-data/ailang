package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSafeToolNamePattern_Accepts pins the rules for valid tool names.
// Bedrock + Vertex AI accept [A-Za-z0-9_]{1,128}.
func TestSafeToolNamePattern_Accepts(t *testing.T) {
	good := []string{
		"ctx_execute",
		"CtxExecute",
		"CTXEXECUTE",
		"a",
		"X",
		"_underscore_start",
		"with9digits1",
		"snake_case_with_lots_of_underscores",
	}
	for _, name := range good {
		if !safeToolNamePattern.MatchString(name) {
			t.Errorf("safeToolNamePattern.MatchString(%q) = false; want true", name)
		}
	}
}

// TestSafeToolNamePattern_Rejects pins the bug-class arniwesth hit at v0.18.1.
func TestSafeToolNamePattern_Rejects(t *testing.T) {
	bad := []struct {
		name string
		why  string
	}{
		{"ctx.execute", "contains '.'"},
		{"ctx-exec", "contains '-'"},
		{"ctx:exec", "contains ':'"},
		{"ctx execute", "contains whitespace"},
		{"ctx@exec", "contains @"},
		{"", "empty string"},
		{"context_mode.execute", "contains '.'"},
	}
	for _, c := range bad {
		if safeToolNamePattern.MatchString(c.name) {
			t.Errorf("safeToolNamePattern.MatchString(%q) = true; want false (%s)", c.name, c.why)
		}
	}
}

// TestValidateToolNames_AcceptsCleanPackage exercises the regex-based extractor
// against a synthetic .ail file with the canonical provided_tools shape.
func TestValidateToolNames_AcceptsCleanPackage(t *testing.T) {
	dir := t.TempDir()
	src := `module sunholo/clean/register

export func make_hooks() -> ExtensionHooks {
  {
    id: "clean",
    provided_tools: ["CtxExecute", "ctx_execute", "CtxDoctor", "ctx_doctor"],
    on_describe_tools: \_ . [
      { name: "CtxExecute", description: "x", parameters: "{}" },
      { name: "ctx_execute", description: "x", parameters: "{}" }
    ]
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "register.ail"), []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	names, bad, reason := validateToolNames(dir)
	if bad != "" {
		t.Errorf("validateToolNames flagged %q (%s) on a clean package; names=%v", bad, reason, names)
	}
	if len(names) < 4 {
		t.Errorf("validateToolNames extracted only %d names; expected at least 4 (CtxExecute, ctx_execute, CtxDoctor, ctx_doctor)", len(names))
	}
}

// TestValidateToolNames_RejectsDottedAliases is the regression fixture for
// the v0.18.1 Bedrock incident. Pre-M3, dotted aliases shipped silently.
func TestValidateToolNames_RejectsDottedAliases(t *testing.T) {
	dir := t.TempDir()
	src := `module sunholo/dotted/register

export func make_hooks() -> ExtensionHooks {
  {
    id: "dotted",
    provided_tools: ["CtxExecute", "ctx.execute"],
    on_describe_tools: \_ . []
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "register.ail"), []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, bad, reason := validateToolNames(dir)
	if bad != "ctx.execute" {
		t.Errorf("validateToolNames did not flag 'ctx.execute'; got bad=%q reason=%q", bad, reason)
	}
}

// TestSuggestSafeName_Underscore covers the rewrite hint we surface in the
// rejection error message.
func TestSuggestSafeName_Underscore(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"ctx.execute", "ctx_execute"},
		{"context_mode.execute", "context_mode_execute"},
		{"a.b.c", "a_b_c"},
		{"already_safe", "already_safe"},
	}
	for _, c := range cases {
		got := suggestSafeName(c.in, "_")
		if got != c.want {
			t.Errorf("suggestSafeName(%q, \"_\") = %q; want %q", c.in, got, c.want)
		}
	}
}

// TestSuggestSafeName_PascalCase covers the PascalCase rewrite hint.
func TestSuggestSafeName_PascalCase(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"ctx.execute", "ctxExecute"},
		{"context_mode.execute", "context_modeExecute"},
		{"a.b.c", "aBC"},
	}
	for _, c := range cases {
		got := suggestSafeName(c.in, "")
		if got != c.want {
			t.Errorf("suggestSafeName(%q, \"\") = %q; want %q", c.in, got, c.want)
		}
	}
}

// TestDescribeBadName_NamesTheCharacter pins the human-readable reason in
// the rejection error, so the AI-correction loop has a precise signal.
func TestDescribeBadName_NamesTheCharacter(t *testing.T) {
	cases := map[string]string{
		"ctx.execute": "contains '.'",
		"ctx-execute": "contains '-'",
		"ctx:execute": "contains ':'",
		"ctx execute": "contains whitespace",
		"":            "empty string",
		"ctx@execute": "contains invalid character '@'",
	}
	for name, want := range cases {
		got := describeBadName(name)
		if got != want {
			t.Errorf("describeBadName(%q) = %q; want %q", name, got, want)
		}
	}
}

// #1133: HTTP header key/value records — { name: "Content-Type", value: "..." }
// passed to std/net.httpRequest — are wire data, not advertised tools. They
// cannot be renamed (Content-Type is the wire format) and must not block a
// publish. Before the fix, Pattern 2's `name: "X"` scan read them as tool
// names and rejected sunholo/gmail behind the deprecated
// --allow-dotted-tool-names flag.
func TestValidateToolNames_HeaderPairsExempt(t *testing.T) {
	dir := t.TempDir()
	src := `module gmail_tools

export func fetchMail(url: string) -> string ! {NET} {
  let headers = [
    { name: "Authorization", value: "Bearer tok" },
    { name: "Content-Type", value: "application/json" }
  ] in
  httpRequest(url, headers)
}

let tools = [
  {
    name: "gmail_fetch",
    description: "Fetch mail",
    provided_tools: ["gmail_fetch"]
  }
]
`
	if err := os.WriteFile(filepath.Join(dir, "gmail.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	allNames, badName, reason := validateToolNames(dir)
	if badName != "" {
		t.Fatalf("header names must not block publish: bad=%q reason=%q", badName, reason)
	}
	for _, want := range []string{"gmail_fetch"} {
		found := false
		for _, n := range allNames {
			if n == want {
				found = true
			}
		}
		if !found {
			t.Errorf("expected %q in scanned names, got %v", want, allNames)
		}
	}
	for _, banned := range []string{"Authorization", "Content-Type"} {
		for _, n := range allNames {
			if n == banned {
				t.Errorf("header name %q must not be scanned as a tool name, got %v", banned, allNames)
			}
		}
	}
}

// The exemption must not open the gate: a genuinely bad TOOL name is still
// rejected even when a header pair appears elsewhere in the file.
func TestValidateToolNames_HeaderExemptionDoesNotMaskBadTools(t *testing.T) {
	dir := t.TempDir()
	src := `module mixed

let headers = [
  { name: "Authorization", value: "Bearer tok" }
]
let tools = [
  {
    name: "bad-name",
    description: "still a tool",
    parameters: "{}"
  }
]
`
	if err := os.WriteFile(filepath.Join(dir, "mixed.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, badName, reason := validateToolNames(dir)
	if badName != "bad-name" {
		t.Fatalf("bad tool name must still be rejected, got bad=%q reason=%q", badName, reason)
	}
}

// Regression test for ailang_parse publish failure (inbox_1796475846555_88):
// arbitrary record literals with a `name:` field (zip entries, ODF styles,
// spreadsheet sheets, test fixtures, Authority titles) are NOT advertised AI
// tool names and must not block publish.
func TestValidateToolNames_IgnoresNonToolNameRecords(t *testing.T) {
	dir := t.TempDir()
	src := `module sunholo/ailang_parse/docx_writer

-- Comment mentioning { name: "not a tool", description: "x", parameters: "{}" }

export pure func buildParts(idx: int) -> [{ name: string, content: string }] {
  [
    { name: "[Content_Types].xml", content: "<Types/>" },
    { name: "_rels/.rels", content: "<Relationships/>" },
    { name: "word/document.xml", content: "<w:document/>" },
    { name: "xl/worksheets/sheet${show(idx)}.xml", content: "<worksheet/>" }
  ]
}

export pure func sampleFixtures() -> ({ name: string, slides: int }, { name: string, description: string }) {
  (
    { name: "Slide N", slides: 3 },
    { name: "Holosun ApS", description: "Organization fixture" }
  )
}
`
	if err := os.WriteFile(filepath.Join(dir, "docx_writer.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	allNames, badName, reason := validateToolNames(dir)
	if badName != "" {
		t.Fatalf("non-tool records must not block publish: bad=%q reason=%q allNames=%v", badName, reason, allNames)
	}
	if len(allNames) != 0 {
		t.Fatalf("expected 0 scanned tool names for non-tool package, got %v", allNames)
	}
}

// Bad tool names inside real ToolSchema records (including nested JSON schema
// strings with braces) and inside on_describe_tools must still be rejected.
func TestValidateToolNames_RejectsBadToolSchemaWithNestedBraces(t *testing.T) {
	dir := t.TempDir()
	src := `module sunholo/ext/tools

func describe_tools() -> [ToolSchema] {
  [
    {
      name: "ctx.execute",
      description: "Run code",
      parameters: "{\"type\":\"object\",\"required\":[],\"properties\":{}}"
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, "tools.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	_, badName, reason := validateToolNames(dir)
	if badName != "ctx.execute" {
		t.Fatalf("expected bad ToolSchema name 'ctx.execute' to be rejected, got bad=%q reason=%q", badName, reason)
	}
}

// Bad tool names inside on_describe_tools must be rejected even if the record
// omits parameters.
func TestValidateToolNames_RejectsBadNameInOnDescribeTools(t *testing.T) {
	dir := t.TempDir()
	src := `module sunholo/ext/register

export func make_hooks() -> ExtensionHooks {
  {
    id: "ext",
    provided_tools: ["good_tool"],
    on_describe_tools: \_ . [
      { name: "bad.tool", description: "oops" }
    ]
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "register.ail"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	_, badName, reason := validateToolNames(dir)
	if badName != "bad.tool" {
		t.Fatalf("expected bad name in on_describe_tools to be rejected, got bad=%q reason=%q", badName, reason)
	}
}
