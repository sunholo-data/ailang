package gatelint

type allowReason struct {
	text string
}

func mustReason(text string) allowReason {
	if text == "" {
		panic("gatelint allowlist reasons must not be empty")
	}
	return allowReason{text: text}
}

var ruleAllowlist = map[Rule]map[string]allowReason{
	RuleR3: {
		"internal/parser/cli_integration_test.go":   mustReason("httpbin.org appears only in expected CLI diagnostic fixture text; this test performs no live network call"),
		"internal/parser/suggestion_errors_test.go": mustReason("httpbin.org appears only in parser suggestion/error fixtures; this test performs no live network call"),
		"internal/pkg/manifest_test.go":             mustReason("ailang-packages appears only in manifest parsing fixture URLs; this test performs no live network call"),
		"internal/pkg/repository_url_test.go":       mustReason("ailang-packages appears only in metadata.repository URL parsing fixtures (M-PKG-QUALITY-LADDER M6); this test performs no live network call"),
	},
}

func isAllowlisted(rule Rule, path string) bool {
	_, ok := ruleAllowlist[rule][path]
	return ok
}
